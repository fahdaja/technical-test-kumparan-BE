package search

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

type ElasticsearchClient struct {
	BaseURL    string
	Index      string
	HTTPClient *http.Client
}

func NewElasticsearch(baseURL, index string) (*ElasticsearchClient, error) {
	baseURL = strings.TrimRight(strings.TrimSpace(baseURL), "/")
	if baseURL == "" {
		return nil, fmt.Errorf("ELASTICSEARCH_URL tidak diatur")
	}
	if index == "" {
		index = "articles"
	}

	client := &ElasticsearchClient{
		BaseURL: baseURL,
		Index:   index,
		HTTPClient: &http.Client{
			Timeout: 10 * time.Second,
		},
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	if err := client.Ping(ctx); err != nil {
		return nil, fmt.Errorf("Elasticsearch tidak merespons: %w", err)
	}

	return client, nil
}

func (c *ElasticsearchClient) Ping(ctx context.Context) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.BaseURL+"/", nil)
	if err != nil {
		return err
	}
	resp, err := c.HTTPClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode >= 300 {
		return fmt.Errorf("status code %d", resp.StatusCode)
	}
	return nil
}

// EnsureIndex creates the articles index with mappings suited for mixed Indonesian & English content.
func (c *ElasticsearchClient) EnsureIndex(ctx context.Context) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodHead, c.BaseURL+"/"+c.Index, nil)
	if err != nil {
		return err
	}
	resp, err := c.HTTPClient.Do(req)
	if err != nil {
		return err
	}
	resp.Body.Close()
	if resp.StatusCode == http.StatusOK {
		return nil
	}

	mapping := map[string]any{
		"settings": map[string]any{
			"number_of_shards":   1,
			"number_of_replicas": 0,
		},
		"mappings": map[string]any{
			"properties": map[string]any{
				"id":          map[string]any{"type": "keyword"},
				"author_id":   map[string]any{"type": "keyword"},
				"author_name": map[string]any{"type": "keyword"},
				"title":       map[string]any{"type": "text", "analyzer": "standard"},
				"body":        map[string]any{"type": "text", "analyzer": "standard"},
				"created_at":  map[string]any{"type": "date"},
			},
		},
	}

	return c.DoJSON(ctx, http.MethodPut, "/"+c.Index, mapping, nil)
}

func (c *ElasticsearchClient) DoJSON(ctx context.Context, method, path string, payload any, out any) error {
	var bodyReader io.Reader
	if payload != nil {
		b, err := json.Marshal(payload)
		if err != nil {
			return err
		}
		bodyReader = bytes.NewReader(b)
	}

	req, err := http.NewRequestWithContext(ctx, method, c.BaseURL+path, bodyReader)
	if err != nil {
		return err
	}
	if payload != nil {
		req.Header.Set("Content-Type", "application/json")
	}

	resp, err := c.HTTPClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	respBytes, err := io.ReadAll(resp.Body)
	if err != nil {
		return err
	}

	if resp.StatusCode >= 300 {
		return fmt.Errorf("elasticsearch %s %s failed (%d): %s", method, path, resp.StatusCode, string(respBytes))
	}

	if out != nil && len(respBytes) > 0 {
		if err := json.Unmarshal(respBytes, out); err != nil {
			return err
		}
	}
	return nil
}
