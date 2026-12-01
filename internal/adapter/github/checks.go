package github

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"

	"github.com/HwPlat/homework-service/internal/dto"
)

type checkRunsResponse struct {
	CheckRuns []dto.CheckRun `json:"check_runs"`
}

func (c *Client) ListCheckRuns(ctx context.Context, repositoryFullName string, headSHA string) ([]dto.CheckRun, error) {
	endpoint := baseURL + "/repos/" + repositoryFullName + "/commits/" + headSHA + "/check-runs"

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return []dto.CheckRun{}, fmt.Errorf("не удалось создать запрос GitHub Checks: %w", err)
	}

	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("X-GitHub-Api-Version", apiVersion)
	req.Header.Set("User-Agent", "homework-platform")

	if c.token != "" {
		req.Header.Set("Authorization", "Bearer "+c.token)
	}

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return []dto.CheckRun{}, fmt.Errorf("не удалось получить GitHub Checks: %w", err)
	}
	defer func() {
		_ = resp.Body.Close()
	}()

	if resp.StatusCode != http.StatusOK {
		return []dto.CheckRun{}, fmt.Errorf("GitHub вернул неожиданный статус %s при получении Checks", resp.Status)
	}

	var response checkRunsResponse
	if err := json.NewDecoder(resp.Body).Decode(&response); err != nil {
		return []dto.CheckRun{}, fmt.Errorf("не удалось прочитать ответ GitHub с Checks: %w", err)
	}

	return response.CheckRuns, nil
}
