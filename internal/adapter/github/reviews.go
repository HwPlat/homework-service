package github

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"

	"github.com/HwPlat/homework-service/internal/dto"
)

func (c *Client) ListPullRequestReviews(ctx context.Context, repositoryFullName string, pullRequestNumber string) ([]dto.PullRequestReview, error) {
	endpoint := baseURL + "/repos/" + repositoryFullName + "/pulls/" + pullRequestNumber + "/reviews"

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return []dto.PullRequestReview{}, fmt.Errorf("не удалось создать запрос списка ревью: %w", err)
	}

	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("X-GitHub-Api-Version", apiVersion)
	req.Header.Set("User-Agent", "homework-platform")

	if c.token != "" {
		req.Header.Set("Authorization", "Bearer "+c.token)
	}

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return []dto.PullRequestReview{}, fmt.Errorf("не удалось получить список ревью PR: %w", err)
	}
	defer func() {
		_ = resp.Body.Close()
	}()

	if resp.StatusCode != http.StatusOK {
		return []dto.PullRequestReview{}, fmt.Errorf("GitHub вернул неожиданный статус %s при получении списка ревью PR репозитория %q", resp.Status, repositoryFullName)
	}

	var pullRequestReviews []dto.PullRequestReview
	if err := json.NewDecoder(resp.Body).Decode(&pullRequestReviews); err != nil {
		return []dto.PullRequestReview{}, fmt.Errorf("не удалось прочитать ответ GitHub со списком ревью PR: %w", err)
	}

	return pullRequestReviews, nil
}
