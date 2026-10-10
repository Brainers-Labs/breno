package http

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"company-brain/api/internal/intelligence/memory/application"
	"company-brain/api/internal/intelligence/memory/domain"
	"company-brain/api/internal/shared/types"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

// orgScopedRepo holds one record and answers GetRecordByID the way the
// Postgres repository does (org_id AND id). Every other Repository method is
// left unimplemented — the handlers under test must not reach them.
type orgScopedRepo struct {
	domain.Repository
	rec *domain.MemoryRecord
}

func (r *orgScopedRepo) GetRecordByID(_ context.Context, orgID, id uuid.UUID) (*domain.MemoryRecord, error) {
	if r.rec != nil && r.rec.OrgID == orgID && r.rec.ID == id {
		return r.rec, nil
	}
	return nil, errors.New("not found")
}

func newScopedHandler(rec *domain.MemoryRecord) http.Handler {
	h := NewMemoryHandler(application.NewMemoryEngine(&orgScopedRepo{rec: rec}, nil, application.NewEventBus(), 30))
	r := chi.NewRouter()
	h.RegisterRoutes(r)
	return r
}

func requestAs(orgID uuid.UUID, method, path, body string) *http.Request {
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	return req.WithContext(types.ToContext(req.Context(), &types.RequestContext{
		Identity: &types.Identity{OrganizationID: orgID, UserID: uuid.New()},
	}))
}

func TestExplainMemory_IsTenantScoped(t *testing.T) {
	rec := &domain.MemoryRecord{ID: uuid.New(), OrgID: uuid.New(), Key: "secret"}
	h := newScopedHandler(rec)

	w := httptest.NewRecorder()
	h.ServeHTTP(w, requestAs(uuid.New(), http.MethodGet, "/explain/"+rec.ID.String(), ""))
	if w.Code != http.StatusNotFound {
		t.Fatalf("cross-org explain: status = %d, want 404 (body %s)", w.Code, w.Body.String())
	}

	w = httptest.NewRecorder()
	h.ServeHTTP(w, requestAs(rec.OrgID, http.MethodGet, "/explain/"+rec.ID.String(), ""))
	if w.Code != http.StatusOK {
		t.Fatalf("same-org explain: status = %d, want 200 (body %s)", w.Code, w.Body.String())
	}
}

func TestFeedback_IsTenantScoped(t *testing.T) {
	rec := &domain.MemoryRecord{ID: uuid.New(), OrgID: uuid.New(), Confidence: 0.5}
	h := newScopedHandler(rec)

	body := `{"memory_id":"` + rec.ID.String() + `","rating":"thumbs_down","correction":"x"}`
	w := httptest.NewRecorder()
	h.ServeHTTP(w, requestAs(uuid.New(), http.MethodPost, "/feedback", body))
	if w.Code == http.StatusOK {
		t.Fatalf("cross-org feedback succeeded (body %s)", w.Body.String())
	}
	if rec.Confidence != 0.5 {
		t.Errorf("cross-org feedback changed confidence to %f", rec.Confidence)
	}
}
