package services

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"

	sdkerrors "company-brain/sdk-go/errors"
	"company-brain/sdk-go/models"
)

type MemoryService struct {
	baseURL     string
	token       string
	workspaceID string
	httpClient  *http.Client
}

func NewMemoryService(baseURL, token string, client *http.Client) *MemoryService {
	return &MemoryService{
		baseURL:    baseURL,
		token:      token,
		httpClient: client,
	}
}

func (s *MemoryService) SetWorkspace(workspaceID string) { s.workspaceID = workspaceID }

func (s *MemoryService) effectiveWorkspace(explicit string) string {
	if explicit != "" {
		return explicit
	}
	if s.workspaceID != "" {
		return s.workspaceID
	}
	slog.Warn("SDK workspace_id missing; falling back to server active workspace",
		slog.String("hint", "use WithWorkspace(workspaceID) or pass workspaceID param"))
	return ""
}

func (s *MemoryService) addHeaders(req *http.Request, workspaceID string) {
	req.Header.Set("Content-Type", "application/json")
	if s.token != "" {
		req.Header.Set("Authorization", "Bearer "+s.token)
	}
	if wid := s.effectiveWorkspace(workspaceID); wid != "" {
		req.Header.Set("X-Workspace-ID", wid)
	}
}

func mapError(resp *http.Response) error {
	body, _ := io.ReadAll(resp.Body)
	msg := string(body)
	if msg == "" {
		msg = fmt.Sprintf("unexpected status: %d", resp.StatusCode)
	}
	return sdkerrors.FromStatus(resp.StatusCode, msg)
}

func (s *MemoryService) Consolidate(ctx context.Context) (bool, error) {
	return s.ConsolidateWithWorkspace(ctx, "")
}

func (s *MemoryService) ConsolidateWithWorkspace(ctx context.Context, workspaceID string) (bool, error) {
	u := s.baseURL + "/intelligence/memory/consolidate"
	req, err := http.NewRequestWithContext(ctx, "POST", u, bytes.NewReader(nil))
	if err != nil {
		return false, err
	}
	s.addHeaders(req, workspaceID)
	resp, err := s.httpClient.Do(req)
	if err != nil {
		return false, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return false, mapError(resp)
	}
	var result struct {
		Success bool `json:"success"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return false, err
	}
	return result.Success, nil
}

func (s *MemoryService) Recall(ctx context.Context, workspaceID, query string) ([]models.MemoryRecord, error) {
	return s.RecallWithLayer(ctx, workspaceID, "long_term", query)
}

func (s *MemoryService) RecallWithLayer(ctx context.Context, workspaceID, layer, query string) ([]models.MemoryRecord, error) {
	u := s.baseURL + "/intelligence/memory/recall"
	payload, _ := json.Marshal(map[string]string{"layer": layer, "query": query})
	req, err := http.NewRequestWithContext(ctx, "POST", u, bytes.NewReader(payload))
	if err != nil {
		return nil, err
	}
	s.addHeaders(req, workspaceID)
	resp, err := s.httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, mapError(resp)
	}
	var records []models.MemoryRecord
	if err := json.NewDecoder(resp.Body).Decode(&records); err != nil {
		return nil, err
	}
	return records, nil
}
