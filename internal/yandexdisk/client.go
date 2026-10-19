package yandexdisk

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"time"
)

const getDownloadURLendpoint = "https://cloud-api.yandex.net/v1/disk/resources/download"

const maxFileSize = 20 << 20

type Client struct {
	httpClient *http.Client
	token      string
}

type getDownloadURLresponse struct {
	Href string `json:"href"`
}

func NewClient(token string) *Client {
	return &Client{
		httpClient: &http.Client{
			Timeout: 30 * time.Second,
		},
		token: token,
	}
}

func (c *Client) Download(ctx context.Context, tablePath string) ([]byte, error) {
	downloadURL, err := c.getDownloadURL(ctx, tablePath)
	if err != nil {
		return nil, err
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, downloadURL, nil)
	if err != nil {
		return nil, fmt.Errorf("create download request: %w", err)
	}

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("download table: %w", err)
	}
	defer func() {
		_ = resp.Body.Close()
	}()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("download table: unexpected status %s", resp.Status)
	}

	data, err := io.ReadAll(io.LimitReader(resp.Body, maxFileSize+1))
	if err != nil {
		return nil, fmt.Errorf("read table: %w", err)
	}

	if len(data) == 0 {
		return nil, fmt.Errorf("download table: response body is empty")
	}

	if len(data) > maxFileSize {
		return nil, fmt.Errorf("table is larger than %d bytes", maxFileSize)
	}

	return data, nil
}

func (c *Client) getDownloadURL(ctx context.Context, tablePath string) (string, error) {
	apiURL, err := url.Parse(getDownloadURLendpoint)
	if err != nil {
		return "", fmt.Errorf("parse API URL: %w", err)
	}

	query := apiURL.Query()
	query.Set("path", tablePath)
	apiURL.RawQuery = query.Encode()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, apiURL.String(), nil)
	if err != nil {
		return "", fmt.Errorf("create link request: %w", err)
	}

	req.Header.Set("Authorization", "OAuth "+c.token)
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return "", fmt.Errorf("get download URL: %w", err)
	}
	defer func() {
		_ = resp.Body.Close()
	}()

	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("get download URL: unexpected status %s", resp.Status)
	}

	var response getDownloadURLresponse
	if err := json.NewDecoder(resp.Body).Decode(&response); err != nil {
		return "", fmt.Errorf("decode download URL response: %w", err)
	}

	if response.Href == "" {
		return "", fmt.Errorf("download URL is empty")
	}

	return response.Href, nil
}
