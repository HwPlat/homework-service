package github

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
)

const requiredCheckName = "grade"

type checkRun struct {
	Name       string `json:"name"`
	Status     string `json:"status"`
	Conclusion string `json:"conclusion"`
}

type checkRunsResponse struct {
	CheckRuns []checkRun `json:"check_runs"`
}

func (c *Client) IsGradeCheckSuccessfulOrMissing(ctx context.Context, repositoryFullName string, headSHA string) (bool, error) {
	endpoint := baseURL + "/repos/" + repositoryFullName + "/commits/" + headSHA + "/check-runs"

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return false, fmt.Errorf("не удалось создать запрос GitHub Checks: %w", err)
	}

	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("X-GitHub-Api-Version", apiVersion)
	req.Header.Set("User-Agent", "homework-platform")

	if c.token != "" {
		req.Header.Set("Authorization", "Bearer "+c.token)
	}

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return false, fmt.Errorf("не удалось получить GitHub Checks: %w", err)
	}
	defer func() {
		_ = resp.Body.Close()
	}()

	if resp.StatusCode != http.StatusOK {
		return false, fmt.Errorf("GitHub вернул неожиданный статус %s при получении Checks", resp.Status)
	}

	var response checkRunsResponse
	if err := json.NewDecoder(resp.Body).Decode(&response); err != nil {
		return false, fmt.Errorf("не удалось прочитать ответ GitHub с Checks: %w", err)
	}

	if len(response.CheckRuns) == 0 {
		return true, nil
	}

	foundRequiredCheck := false
	for _, checkRun := range response.CheckRuns {
		if checkRun.Name != requiredCheckName && !strings.HasSuffix(checkRun.Name, " / "+requiredCheckName) {
			continue
		}

		foundRequiredCheck = true
		if checkRun.Status != "completed" || checkRun.Conclusion != "success" {
			return false, nil
		}
	}

	return foundRequiredCheck, nil
}
