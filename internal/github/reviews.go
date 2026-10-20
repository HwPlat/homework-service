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
		return []Review{}, fmt.Errorf("create GitHub request: %w", err)
	}

	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("X-GitHub-Api-Version", apiVersion)
	req.Header.Set("User-Agent", "homework-platform")

	if c.token != "" {
		req.Header.Set("Authorization", "Bearer "+c.token)
	}

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return []Review{}, fmt.Errorf("get pull request reviews: %w", err)
	}
	defer func() {
		_ = resp.Body.Close()
	}()

	if resp.StatusCode != http.StatusOK {
		return []Review{}, fmt.Errorf("get pull requests reviews for %q: unexpected status %s", repositoryFullName, resp.Status)
	}

	var pullRequestReviews []Review
	if err := json.NewDecoder(resp.Body).Decode(&pullRequestReviews); err != nil {
		return []Review{}, fmt.Errorf("decode GitHub pull request reviews: %w", err)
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
	for _, review := range slices.Backward(reviews) {
		if !isTeacher(review.Reviewer.Login, teacherLogins) ||
			(review.State != "APPROVED" && review.State != "CHANGES_REQUESTED") {
			continue
		}

		return review, true
	}

	return Review{}, false
}

var gradePattern = regexp.MustCompile(`([0-9]+)/([0-9]+)`)

func ExtractGrade(body string) (int, error) {
	matches := gradePattern.FindAllStringSubmatch(body, -1)

	if len(matches) == 0 {
		return 0, fmt.Errorf("review body %q does not contain grade", body)
	}

	if len(matches) > 1 {
		return 0, fmt.Errorf("review body %q contains multiple grades", body)
	}

	grade, err := strconv.Atoi(matches[0][1])
	if err != nil {
		return 0, fmt.Errorf("parse grade %q: %w", matches[0][1], err)
	}

	maxGrade, err := strconv.Atoi(matches[0][2])
	if err != nil {
		return 0, fmt.Errorf("parse maximum grade %q: %w", matches[0][2], err)
	}

	if maxGrade <= 0 {
		return 0, fmt.Errorf("maximum grade must be greater than zero")
	}

	if grade > maxGrade {
		return 0, fmt.Errorf("grade %d is greater than maximum grade %d", grade, maxGrade)
	}

	return grade, nil
}
