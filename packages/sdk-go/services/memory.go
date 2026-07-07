package services

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
)

type MemoryService struct {
	baseURL    string
	token      string
	httpClient *http.Client
}

func NewMemoryService(baseURL, token string, client *http.Client) *MemoryService {
	return &MemoryService{
		baseURL:    baseURL,
		token:      token,
		httpClient: client,
	}
}

func (s *MemoryService) Consolidate(ctx context.Context) (bool, error) {
	u := s.baseURL + "/intelligence/memory/consolidate"
	req, err := http.NewRequestWithContext(ctx, "POST", u, bytes.NewReader(nil))
	if err != nil {
		return false, err
	}

	req.Header.Set("Content-Type", "application/json")
	if s.token != "" {
		req.Header.Set("Authorization", "Bearer "+s.token)
	}

	resp, err := s.httpClient.Do(req)
	if err != nil {
		return false, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return false, fmt.Errorf("unexpected status: %d", resp.StatusCode)
	}

	var result struct {
		Success bool `json:"success"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return false, err
	}

	return result.Success, nil
}
