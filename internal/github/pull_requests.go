package github

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"regexp"
	"strconv"
	"time"
)

type PullRequest struct {
	Number    int       `json:"number"`
	Title     string    `json:"title"`
	HTMLURL   string    `json:"html_url"`
	CreatedAt time.Time `json:"created_at"`

	Head struct {
		SHA string `json:"sha"`
	} `json:"head"`
}

func (c *Client) ListPullRequests(ctx context.Context, repositoryFullName string) ([]PullRequest, error) {
	endpoint := baseURL + "/repos/" + repositoryFullName + "/pulls?state=all"

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return []PullRequest{}, fmt.Errorf("не удалось создать запрос списка PR: %w", err)
	}

	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("X-GitHub-Api-Version", apiVersion)
	req.Header.Set("User-Agent", "homework-platform")

	if c.token != "" {
		req.Header.Set("Authorization", "Bearer "+c.token)
	}

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return []PullRequest{}, fmt.Errorf("не удалось получить список PR: %w", err)
	}
	defer func() {
		_ = resp.Body.Close()
	}()

	if resp.StatusCode == http.StatusNotFound {
		return []PullRequest{}, fmt.Errorf("GitHub репозиторий не найден или недоступен")
	}

	if resp.StatusCode != http.StatusOK {
		return []PullRequest{}, fmt.Errorf("GitHub вернул неожиданный статус %s при получении списка PR", resp.Status)
	}

	var pullRequests []PullRequest
	if err := json.NewDecoder(resp.Body).Decode(&pullRequests); err != nil {
		return []PullRequest{}, fmt.Errorf("не удалось прочитать ответ GitHub со списком PR: %w", err)
	}

	return pullRequests, nil
}

var numberPattern = regexp.MustCompile(`[0-9]+`)

func ExtractHomeworkNumber(title string, homeworkCount int) (int, error) {
	numbers := numberPattern.FindAllString(title, -1)

	if len(numbers) == 0 {
		return 0, fmt.Errorf("заголовок PR %q не содержит номера ДЗ", title)
	}

	homeworkNumber, err := strconv.Atoi(numbers[0])
	if err != nil {
		return 0, fmt.Errorf("не удалось преобразовать номер ДЗ %q в число: %w", numbers[0], err)
	}

	// repeated equal numbers are allowed, but different numbers are ambiguous
	for _, number := range numbers[1:] {
		parsedNumber, err := strconv.Atoi(number)
		if err != nil {
			return 0, fmt.Errorf("не удалось преобразовать номер ДЗ %q в число: %w", number, err)
		}

		if parsedNumber != homeworkNumber {
			return 0, fmt.Errorf("заголовок PR %q содержит разные номера ДЗ", title)
		}
	}

	if homeworkNumber < 1 || homeworkNumber > homeworkCount {
		return 0, fmt.Errorf("номер ДЗ %d находится вне диапазона 1..%d", homeworkNumber, homeworkCount)
	}

	return homeworkNumber, nil
}
