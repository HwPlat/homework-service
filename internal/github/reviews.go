package github

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

type Review struct {
	Reviewer struct {
		Login string `json:"login"`
	} `json:"user"`

	Body     string `json:"body"`
	State    string `json:"state"`
	CommitID string `json:"commit_id"`
}

func (c *Client) ListPullRequestReviews(ctx context.Context, repositoryFullName string, pullRequestNumber string) ([]Review, error) {
	endpoint := baseURL + "/repos/" + repositoryFullName + "/pulls/" + pullRequestNumber + "/reviews"

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return []Review{}, fmt.Errorf("не удалось создать запрос списка ревью: %w", err)
	}

	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("X-GitHub-Api-Version", apiVersion)
	req.Header.Set("User-Agent", "homework-platform")

	if c.token != "" {
		req.Header.Set("Authorization", "Bearer "+c.token)
	}

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return []Review{}, fmt.Errorf("не удалось получить список ревью PR: %w", err)
	}
	defer func() {
		_ = resp.Body.Close()
	}()

	if resp.StatusCode != http.StatusOK {
		return []Review{}, fmt.Errorf("GitHub вернул неожиданный статус %s при получении списка ревью PR репозитория %q", resp.Status, repositoryFullName)
	}

	var pullRequestReviews []Review
	if err := json.NewDecoder(resp.Body).Decode(&pullRequestReviews); err != nil {
		return []Review{}, fmt.Errorf("не удалось прочитать ответ GitHub со списком ревью PR: %w", err)
	}

	return pullRequestReviews, nil
}

func isTeacher(login string, teacherLogins []string) bool {
	for _, teacherLogin := range teacherLogins {
		if strings.EqualFold(login, teacherLogin) {
			return true
		}
	}

	return false
}

func FindLatestTeacherReview(reviews []Review, teacherLogins []string) (Review, bool) {
	// scan backwards to use the latest teacher decision
	for _, review := range slices.Backward(reviews) {
		if !isTeacher(review.Reviewer.Login, teacherLogins) ||
			(review.State != "APPROVED" && review.State != "CHANGES_REQUESTED") {
			continue
		}

		return review, true
	}

	return Review{}, false
}

var gradePattern = regexp.MustCompile(`^\s*([0-9]+)\s*/\s*([0-9]+)`)

func ExtractGrade(body string) (int, error) {
	match := gradePattern.FindStringSubmatch(body)

	if match == nil {
		return 0, fmt.Errorf("текст ревью не начинается с оценки")
	}

	grade, err := strconv.Atoi(match[1])
	if err != nil {
		return 0, fmt.Errorf("не удалось преобразовать оценку %q в число: %w", match[1], err)
	}

	if grade < 1 {
		return 0, fmt.Errorf("оценка %d должна быть не меньше 1", grade)
	}

	maxGrade, err := strconv.Atoi(match[2])
	if err != nil {
		return 0, fmt.Errorf("не удалось преобразовать максимальную оценку %q в число: %w", match[2], err)
	}

	if maxGrade <= 0 {
		return 0, fmt.Errorf("максимальная оценка должна быть больше нуля")
	}

	if grade > maxGrade {
		return 0, fmt.Errorf("оценка %d превышает максимальную оценку %d", grade, maxGrade)
	}

	return grade, nil
}
