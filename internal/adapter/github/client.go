package github

import (
	"net/http"
	"time"
)

const (
	baseURL            = "https://api.github.com"
	apiVersion         = "2026-03-10"
	httpRequestTimeout = 30 * time.Second
)

type Client struct {
	httpClient *http.Client
	token      string
}

func NewClient(token string) *Client {
	return &Client{
		httpClient: &http.Client{
			Timeout: httpRequestTimeout,
		},
		token: token,
	}
}
