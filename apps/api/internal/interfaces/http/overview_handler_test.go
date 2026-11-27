package http

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"company-brain/api/internal/application/knowledgeapi"
	"company-brain/api/internal/governance/access"
	"company-brain/api/internal/shared/types"

	"github.com/google/uuid"
)

type overviewReaderFunc func(context.Context, access.Caller) (*knowledgeapi.Overview, error)

func (f overviewReaderFunc) Overview(ctx context.Context, c access.Caller) (*knowledgeapi.Overview, error) {
	return f(ctx, c)
}

type roleResolverFunc func(context.Context, uuid.UUID, uuid.UUID) ([]uuid.UUID, error)

func (f roleResolverFunc) ResolveRoles(ctx context.Context, orgID, userID uuid.UUID) ([]uuid.UUID, error) {
	return f(ctx, orgID, userID)
}

func overviewRequest(t *testing.T, h *OverviewHandler, identity *types.Identity) *httptest.ResponseRecorder {
	t.Helper()
	r := httptest.NewRequest(http.MethodGet, "/knowledge/overview", nil)
	if identity != nil {
		r = r.WithContext(types.ToContext(r.Context(), &types.RequestContext{Identity: identity}))
	}
	rec := httptest.NewRecorder()
	h.Get(rec, r)
	return rec
}

func TestOverviewHandler(t *testing.T) {
	orgID, userID := uuid.New(), uuid.New()
	identity := &types.Identity{OrganizationID: orgID, UserID: userID}

	var got access.Caller
	h := NewOverviewHandler(
		overviewReaderFunc(func(_ context.Context, c access.Caller) (*knowledgeapi.Overview, error) {
			got = c
			return &knowledgeapi.Overview{}, nil
		}),
		roleResolverFunc(func(context.Context, uuid.UUID, uuid.UUID) ([]uuid.UUID, error) {
			return []uuid.UUID{uuid.New()}, nil
		}),
	)
	if rec := overviewRequest(t, h, identity); rec.Code != http.StatusOK {
		t.Fatalf("status = %d: %s", rec.Code, rec.Body)
	}
	if got.OrgID != orgID.String() || got.UserID != userID.String() || len(got.RoleIDs) != 1 {
		t.Fatalf("caller = %+v", got)
	}

	if rec := overviewRequest(t, h, nil); rec.Code != http.StatusUnauthorized {
		t.Fatalf("unauthenticated status = %d", rec.Code)
	}

	rolesErr := NewOverviewHandler(
		overviewReaderFunc(func(context.Context, access.Caller) (*knowledgeapi.Overview, error) {
			return &knowledgeapi.Overview{}, nil
		}),
		roleResolverFunc(func(context.Context, uuid.UUID, uuid.UUID) ([]uuid.UUID, error) {
			return nil, errors.New("db")
		}),
	)
	if rec := overviewRequest(t, rolesErr, identity); rec.Code != http.StatusInternalServerError {
		t.Fatalf("roles error status = %d", rec.Code)
	}

	readerErr := NewOverviewHandler(
		overviewReaderFunc(func(context.Context, access.Caller) (*knowledgeapi.Overview, error) {
			return nil, errors.New("db")
		}),
		nil,
	)
	if rec := overviewRequest(t, readerErr, identity); rec.Code != http.StatusInternalServerError {
		t.Fatalf("reader error status = %d", rec.Code)
	}
}
