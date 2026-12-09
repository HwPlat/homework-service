package yandexdisk

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"time"
)

const getDownloadURLEndpoint = "https://cloud-api.yandex.net/v1/disk/resources/download"
const getUploadURLEndpoint = "https://cloud-api.yandex.net/v1/disk/resources/upload"
const httpRequestTimeout = 30 * time.Second

// set limit to 20Mb
const maxFileSize = 20 << 20

type Client struct {
	httpClient *http.Client
	token      string
}

type linkResponse struct {
	Href string `json:"href"`
}

func NewClient(token string) *Client {
	return &Client{
		httpClient: &http.Client{Timeout: httpRequestTimeout},
		token:      token,
	}
}

func (c *Client) Download(ctx context.Context, tablePath string) ([]byte, error) {
	downloadURL, err := c.getDownloadURL(ctx, tablePath)
	if err != nil {
		return nil, err
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, downloadURL, nil)
	if err != nil {
		return nil, fmt.Errorf("не удалось создать запрос скачивания таблицы: %w", err)
	}

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("не удалось скачать таблицу: %w", err)
	}
	defer func() {
		_ = resp.Body.Close()
	}()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("сервис Яндекс Диск вернул неожиданный статус %s при скачивании таблицы", resp.Status)
	}

	data, err := io.ReadAll(io.LimitReader(resp.Body, maxFileSize+1))
	if err != nil {
		return nil, fmt.Errorf("не удалось прочитать скачанную таблицу: %w", err)
	}

	if len(data) == 0 {
		return nil, fmt.Errorf("сервис Яндекс Диск вернул пустой файл")
	}

	if len(data) > maxFileSize {
		return nil, fmt.Errorf("размер таблицы превышает %d байт", maxFileSize)
	}

	return data, nil
}

func (c *Client) getDownloadURL(ctx context.Context, tablePath string) (string, error) {
	apiURL, err := url.Parse(getDownloadURLEndpoint)
	if err != nil {
		return "", fmt.Errorf("не удалось сформировать адрес запроса ссылки на скачивание: %w", err)
	}

	query := apiURL.Query()
	query.Set("path", tablePath)
	apiURL.RawQuery = query.Encode()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, apiURL.String(), nil)
	if err != nil {
		return "", fmt.Errorf("не удалось создать запрос ссылки на скачивание: %w", err)
	}

	req.Header.Set("Authorization", "OAuth "+c.token)
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return "", fmt.Errorf("не удалось получить ссылку на скачивание: %w", err)
	}
	defer func() {
		_ = resp.Body.Close()
	}()

	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("сервис Яндекс Диск вернул неожиданный статус %s при получении ссылки на скачивание", resp.Status)
	}

	var response linkResponse
	if err := json.NewDecoder(resp.Body).Decode(&response); err != nil {
		return "", fmt.Errorf("не удалось прочитать ответ со ссылкой на скачивание: %w", err)
	}

	if response.Href == "" {
		return "", fmt.Errorf("сервис Яндекс Диск вернул пустую ссылку на скачивание")
	}

	return response.Href, nil
}

func (c *Client) Upload(ctx context.Context, path string, data []byte, overwrite bool) error {
	uploadURL, err := c.getUploadURL(ctx, path, overwrite)
	if err != nil {
		return err
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPut, uploadURL, bytes.NewReader(data))
	if err != nil {
		return fmt.Errorf("не удалось создать запрос загрузки таблицы: %w", err)
	}

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("не удалось загрузить таблицу: %w", err)
	}
	defer func() {
		_ = resp.Body.Close()
	}()

	if resp.StatusCode != http.StatusCreated {
		return fmt.Errorf("сервис Яндекс Диск вернул неожиданный статус %s при загрузке таблицы", resp.Status)
	}

	return nil
}

func (c *Client) getUploadURL(ctx context.Context, uploadPath string, overwrite bool) (string, error) {
	apiURL, err := url.Parse(getUploadURLEndpoint)
	if err != nil {
		return "", fmt.Errorf("не удалось сформировать адрес запроса ссылки на загрузку: %w", err)
	}

	query := apiURL.Query()
	query.Set("path", uploadPath)
	query.Set("overwrite", strconv.FormatBool(overwrite))
	apiURL.RawQuery = query.Encode()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, apiURL.String(), nil)
	if err != nil {
		return "", fmt.Errorf("не удалось создать запрос ссылки на загрузку: %w", err)
	}

	req.Header.Set("Authorization", "OAuth "+c.token)
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return "", fmt.Errorf("не удалось получить ссылку на загрузку: %w", err)
	}
	defer func() {
		_ = resp.Body.Close()
	}()

	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("сервис Яндекс Диск вернул неожиданный статус %s при получении ссылки на загрузку", resp.Status)
	}

	var response linkResponse
	if err := json.NewDecoder(resp.Body).Decode(&response); err != nil {
		return "", fmt.Errorf("не удалось прочитать ответ со ссылкой на загрузку: %w", err)
	}

	if response.Href == "" {
		return "", fmt.Errorf("сервис Яндекс Диск вернул пустую ссылку на загрузку")
	}

	return response.Href, nil
}
