package github

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"

	"github.com/HwPlat/homework-service/internal/dto"
)

func (c *Client) ListPullRequests(ctx context.Context, repositoryFullName string) ([]dto.GitHubPullRequest, error) {
	endpoint := baseURL + "/repos/" + repositoryFullName + "/pulls?state=all"

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return []dto.GitHubPullRequest{}, fmt.Errorf("не удалось создать запрос списка PR: %w", err)
	}

	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("X-GitHub-Api-Version", apiVersion)
	req.Header.Set("User-Agent", "homework-platform")

	if c.token != "" {
		req.Header.Set("Authorization", "Bearer "+c.token)
	}

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return []dto.GitHubPullRequest{}, fmt.Errorf("не удалось получить список PR: %w", err)
	}
	defer func() {
		_ = resp.Body.Close()
	}()

	if resp.StatusCode == http.StatusNotFound {
		return []dto.GitHubPullRequest{}, fmt.Errorf("GitHub репозиторий не найден или недоступен")
	}

	if resp.StatusCode != http.StatusOK {
		return []dto.GitHubPullRequest{}, fmt.Errorf("GitHub вернул неожиданный статус %s при получении списка PR", resp.Status)
	}

	var pullRequests []dto.GitHubPullRequest
	if err := json.NewDecoder(resp.Body).Decode(&pullRequests); err != nil {
		return []dto.GitHubPullRequest{}, fmt.Errorf("не удалось прочитать ответ GitHub со списком PR: %w", err)
	}

	return pullRequests, nil
}
