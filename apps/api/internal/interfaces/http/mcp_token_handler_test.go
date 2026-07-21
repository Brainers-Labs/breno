package http

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"testing"

	"company-brain/api/internal/application/platform"
	"github.com/google/uuid"
)

func TestMCPTokenHandler_CreateToken_RequiresIdentity(t *testing.T) {
	h := NewMCPTokenHandler(platform.NewMCPTokenService(nil))
	req := httptest.NewRequest(http.MethodPost, "/api/v1/mcp/tokens", bytes.NewBufferString(`{}`))
	rec := httptest.NewRecorder()

	h.CreateToken(rec, req)

	if rec.Code != http.StatusUnauthorized {
		t.Errorf("expected 401 without identity, got %d", rec.Code)
	}
}

func TestMCPTokenHandler_CreateToken_InvalidJSONBody(t *testing.T) {
	h := NewMCPTokenHandler(platform.NewMCPTokenService(nil))
	req := withIdentity(httptest.NewRequest(http.MethodPost, "/api/v1/mcp/tokens", bytes.NewBufferString("{not json")), uuid.New())
	rec := httptest.NewRecorder()

	h.CreateToken(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Errorf("expected 400 for malformed JSON, got %d", rec.Code)
	}
}

func TestMCPTokenHandler_ListTokens_RequiresIdentity(t *testing.T) {
	h := NewMCPTokenHandler(platform.NewMCPTokenService(nil))
	req := httptest.NewRequest(http.MethodGet, "/api/v1/mcp/tokens", nil)
	rec := httptest.NewRecorder()

	h.ListTokens(rec, req)

	if rec.Code != http.StatusUnauthorized {
		t.Errorf("expected 401 without identity, got %d", rec.Code)
	}
}

func TestMCPTokenHandler_RevokeToken_InvalidTokenID(t *testing.T) {
	h := NewMCPTokenHandler(platform.NewMCPTokenService(nil))
	req := withURLParam(withIdentity(httptest.NewRequest(http.MethodDelete, "/api/v1/mcp/tokens/x", nil), uuid.New()), "id", "not-a-uuid")
	rec := httptest.NewRecorder()

	h.RevokeToken(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Errorf("expected 400 for a malformed token id, got %d", rec.Code)
	}
}

func TestMCPTokenHandler_RevokeToken_RequiresIdentity(t *testing.T) {
	h := NewMCPTokenHandler(platform.NewMCPTokenService(nil))
	req := httptest.NewRequest(http.MethodDelete, "/api/v1/mcp/tokens/x", nil)
	rec := httptest.NewRecorder()

	h.RevokeToken(rec, req)

	if rec.Code != http.StatusUnauthorized {
		t.Errorf("expected 401 without identity, got %d", rec.Code)
	}
}
