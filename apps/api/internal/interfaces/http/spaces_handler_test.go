package http

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"testing"

	"company-brain/api/internal/application/spaces"
	"company-brain/api/internal/shared/types"
	"github.com/google/uuid"
)

func newTestSpacesHandler() *SpacesHandler {
	return NewSpacesHandler(spaces.NewService(nil, nil))
}

func TestIsOrgAdmin(t *testing.T) {
	cases := []struct {
		name string
		id   *types.Identity
		want bool
	}{
		{"no identity in context", nil, false},
		{"super admin flag", &types.Identity{IsSuperAdmin: true}, true},
		{"admin role", &types.Identity{Roles: []types.Role{{Name: "Admin"}}}, true},
		{"org admin role", &types.Identity{Roles: []types.Role{{Name: "org admin"}}}, true},
		{"owner role", &types.Identity{Roles: []types.Role{{Name: "Owner"}}}, true},
		{"plain member", &types.Identity{Roles: []types.Role{{Name: "member"}}}, false},
		{"no roles at all", &types.Identity{}, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, "/", nil)
			if c.id != nil {
				req = req.WithContext(types.ToContext(req.Context(), &types.RequestContext{Identity: c.id}))
			}
			if got := isOrgAdmin(req); got != c.want {
				t.Errorf("isOrgAdmin() = %v, want %v", got, c.want)
			}
		})
	}
}

func TestSpacesHandler_CreateSpace_RequiresIdentity(t *testing.T) {
	h := newTestSpacesHandler()
	req := httptest.NewRequest(http.MethodPost, "/api/v1/spaces", bytes.NewBufferString(`{}`))
	rec := httptest.NewRecorder()

	h.CreateSpace(rec, req)

	if rec.Code != http.StatusUnauthorized {
		t.Errorf("expected 401 without identity, got %d", rec.Code)
	}
}

func TestSpacesHandler_CreateSpace_InvalidJSONBody(t *testing.T) {
	h := newTestSpacesHandler()
	req := withIdentity(httptest.NewRequest(http.MethodPost, "/api/v1/spaces", bytes.NewBufferString("{not json")), uuid.New())
	rec := httptest.NewRecorder()

	h.CreateSpace(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Errorf("expected 400 for malformed JSON, got %d", rec.Code)
	}
}

func TestSpacesHandler_AddMember_MissingUserID(t *testing.T) {
	h := newTestSpacesHandler()
	req := withIdentity(withURLParam(httptest.NewRequest(http.MethodPost, "/api/v1/spaces/x/members", bytes.NewBufferString(`{}`)), "id", "space-1"), uuid.New())
	rec := httptest.NewRecorder()

	h.AddMember(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Errorf("expected 400 for a missing user_id, got %d", rec.Code)
	}
}

func TestSpacesHandler_ShareDocument_MissingUserID(t *testing.T) {
	h := newTestSpacesHandler()
	req := withIdentity(withURLParam(httptest.NewRequest(http.MethodPost, "/api/v1/documents/x/shares", bytes.NewBufferString(`{}`)), "id", "doc-1"), uuid.New())
	rec := httptest.NewRecorder()

	h.ShareDocument(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Errorf("expected 400 for a missing user_id, got %d", rec.Code)
	}
}

func TestSpacesHandler_AssignDocument_InvalidJSONBody(t *testing.T) {
	h := newTestSpacesHandler()
	req := withIdentity(withURLParam(httptest.NewRequest(http.MethodPut, "/api/v1/documents/x/space", bytes.NewBufferString("{not json")), "id", "doc-1"), uuid.New())
	rec := httptest.NewRecorder()

	h.AssignDocument(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Errorf("expected 400 for malformed JSON, got %d", rec.Code)
	}
}

func TestSpacesHandler_ListSpaces_RequiresIdentity(t *testing.T) {
	h := newTestSpacesHandler()
	req := httptest.NewRequest(http.MethodGet, "/api/v1/spaces", nil)
	rec := httptest.NewRecorder()

	h.ListSpaces(rec, req)

	if rec.Code != http.StatusUnauthorized {
		t.Errorf("expected 401 without identity, got %d", rec.Code)
	}
}

func TestSpacesHandler_ListMembers_RequiresIdentity(t *testing.T) {
	h := newTestSpacesHandler()
	req := httptest.NewRequest(http.MethodGet, "/api/v1/spaces/x/members", nil)
	rec := httptest.NewRecorder()

	h.ListMembers(rec, req)

	if rec.Code != http.StatusUnauthorized {
		t.Errorf("expected 401 without identity, got %d", rec.Code)
	}
}

func TestSpacesHandler_ListShares_RequiresIdentity(t *testing.T) {
	h := newTestSpacesHandler()
	req := httptest.NewRequest(http.MethodGet, "/api/v1/documents/x/shares", nil)
	rec := httptest.NewRecorder()

	h.ListShares(rec, req)

	if rec.Code != http.StatusUnauthorized {
		t.Errorf("expected 401 without identity, got %d", rec.Code)
	}
}

func TestSpacesHandler_RevokeShare_RequiresIdentity(t *testing.T) {
	h := newTestSpacesHandler()
	req := httptest.NewRequest(http.MethodDelete, "/api/v1/documents/x/shares/y", nil)
	rec := httptest.NewRecorder()

	h.RevokeShare(rec, req)

	if rec.Code != http.StatusUnauthorized {
		t.Errorf("expected 401 without identity, got %d", rec.Code)
	}
}

func TestSpacesHandler_RemoveMember_RequiresIdentity(t *testing.T) {
	h := newTestSpacesHandler()
	req := httptest.NewRequest(http.MethodDelete, "/api/v1/spaces/x/members/y", nil)
	rec := httptest.NewRecorder()

	h.RemoveMember(rec, req)

	if rec.Code != http.StatusUnauthorized {
		t.Errorf("expected 401 without identity, got %d", rec.Code)
	}
}
