package github

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"time"
)

const (
	baseURL    = "https://api.github.com"
	apiVersion = "2026-03-10"
)

type Client struct {
	httpClient *http.Client
	token      string
}

type Repository struct {
	FullName string `json:"full_name"`
}

func NewClient(token string) *Client {
	return &Client{
		httpClient: &http.Client{
			Timeout: 30 * time.Second,
		},
		token: token,
	}
}

func (c *Client) GetRepository(ctx context.Context, repositoryFullName string) (Repository, error) {
	endpoint := baseURL + "/repos/" + repositoryFullName

	req, err := http.NewRequestWithContext(
		ctx,
		http.MethodGet,
		endpoint,
		nil,
	)
	if err != nil {
		return Repository{}, fmt.Errorf("create GitHub request: %w", err)
	}

	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("X-GitHub-Api-Version", apiVersion)
	req.Header.Set("User-Agent", "homework-platform")

	if c.token != "" {
		req.Header.Set("Authorization", "Bearer "+c.token)
	}

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return Repository{}, fmt.Errorf("get GitHub repository: %w", err)
	}
	defer func() {
		_ = resp.Body.Close()
	}()

	if resp.StatusCode == http.StatusNotFound {
		return Repository{}, fmt.Errorf("GitHub repository %q not found", repositoryFullName)
	}

	if resp.StatusCode != http.StatusOK {
		return Repository{}, fmt.Errorf(
			"get GitHub repository %q: unexpected status %s", repositoryFullName, resp.Status)
	}

	var repository Repository
	if err := json.NewDecoder(resp.Body).Decode(&repository); err != nil {
		return Repository{}, fmt.Errorf("decode GitHub repository: %w", err)
	}

	return repository, nil
}
