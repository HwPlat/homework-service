package github

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"regexp"
	"strconv"
)

type PullRequest struct {
	Number  int    `json:"number"`
	Title   string `json:"title"`
	HTMLURL string `json:"html_url"`

	Head struct {
		SHA string `json:"sha"`
	} `json:"head"`
}

func (c *Client) ListPullRequests(ctx context.Context, repositoryFullName string) ([]PullRequest, error) {
	endpoint := baseURL + "/repos/" + repositoryFullName + "/pulls?state=all"

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return []PullRequest{}, fmt.Errorf("create GitHub request: %w", err)
	}

	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("X-GitHub-Api-Version", apiVersion)
	req.Header.Set("User-Agent", "homework-platform")

	if c.token != "" {
		req.Header.Set("Authorization", "Bearer "+c.token)
	}

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return []PullRequest{}, fmt.Errorf("get pull requests: %w", err)
	}
	defer func() {
		_ = resp.Body.Close()
	}()

	if resp.StatusCode != http.StatusOK {
		return []PullRequest{}, fmt.Errorf("get pull requests for %q: unexpected status %s", repositoryFullName, resp.Status)
	}

	var pullRequests []PullRequest
	if err := json.NewDecoder(resp.Body).Decode(&pullRequests); err != nil {
		return []PullRequest{}, fmt.Errorf("decode GitHub pull requests: %w", err)
	}

	return pullRequests, nil
}

var numberPattern = regexp.MustCompile(`[0-9]+`)

func ExtractHomeworkNumber(title string, homeworkCount int) (int, error) {
	number := numberPattern.FindAllString(title, -1)

	if len(number) == 0 {
		return 0, fmt.Errorf("PR title %q does not contain number", title)
	}

	if len(number) > 1 {
		return 0, fmt.Errorf("PR title %q contains multiple numbers", title)
	}

	homeworkNumber, err := strconv.Atoi(number[0])
	if err != nil {
		return 0, fmt.Errorf("parse homework number %q: %w", number[0], err)
	}

	if homeworkNumber < 1 || homeworkNumber > homeworkCount {
		return 0, fmt.Errorf("homework number %d is out of range 1..%d", homeworkNumber, homeworkCount)
	}

	return homeworkNumber, nil
}
