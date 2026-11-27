package http

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"company-brain/api/internal/harness"
	"company-brain/api/internal/infrastructure/database/postgres/postgrestest"
	"company-brain/api/internal/shared/types"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

func TestHarnessHandler_ListGetEventsAndErrors(t *testing.T) {
	pool := postgrestest.Pool(t)
	ctx := context.Background()
	orgID := uuid.New()
	userID := uuid.New()
	if _, err := pool.Exec(ctx, `INSERT INTO organizations (id, name) VALUES ($1, 'Harness test')`, orgID); err != nil {
		t.Fatal(err)
	}

	store := harness.NewPGStore(pool)
	s := &harness.Session{
		ID:             uuid.New(),
		OrgID:          orgID,
		Harness:        "opencode",
		HarnessVersion: "2.3.0",
		Status:         harness.StatusQueued,
		Task:           "test task",
	}
	if err := store.CreateSession(ctx, s); err != nil {
		t.Fatal(err)
	}
	if _, err := store.AppendEvent(ctx, orgID, s.ID, harness.EventSessionStatus, json.RawMessage(`{"status":"queued"}`)); err != nil {
		t.Fatal(err)
	}

	h := NewHarnessHandler(store, nil, slog.Default())
	r := chi.NewRouter()
	r.Use(func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			rc := &types.RequestContext{Identity: &types.Identity{
				UserID: userID, OrganizationID: orgID,
				Roles: []types.Role{{Name: "member"}},
			}}
			next.ServeHTTP(w, r.WithContext(types.ToContext(r.Context(), rc)))
		})
	})
	r.Route("/harness", h.RegisterRoutes)

	do := func(method, path string) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, httptest.NewRequest(method, path, nil))
		return rec
	}

	if rec := do(http.MethodGet, "/harness/"); rec.Code != http.StatusOK {
		t.Fatalf("list status = %d: %s", rec.Code, rec.Body)
	}
	if rec := do(http.MethodGet, "/harness/"+s.ID.String()); rec.Code != http.StatusOK {
		t.Fatalf("get status = %d: %s", rec.Code, rec.Body)
	}
	if rec := do(http.MethodGet, "/harness/"+s.ID.String()+"/events"); rec.Code != http.StatusOK {
		t.Fatalf("events status = %d: %s", rec.Code, rec.Body)
	}
	if rec := do(http.MethodGet, "/harness/not-a-uuid"); rec.Code != http.StatusBadRequest {
		t.Fatalf("invalid id status = %d", rec.Code)
	}
	if rec := do(http.MethodGet, "/harness/"+uuid.NewString()); rec.Code != http.StatusNotFound {
		t.Fatalf("missing id status = %d", rec.Code)
	}

	// No launcher: Start/Cancel must fail honestly, not pretend.
	body := `{"task":"x"}`
	req := httptest.NewRequest(http.MethodPost, "/harness/", strings.NewReader(body))
	req = req.WithContext(types.ToContext(req.Context(), &types.RequestContext{Identity: &types.Identity{
		UserID: userID, OrganizationID: orgID, Roles: []types.Role{{Name: "member"}},
	}}))
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("start without runtime status = %d: %s", rec.Code, rec.Body)
	}

	if rec := do(http.MethodPost, "/harness/"+s.ID.String()+"/cancel"); rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("cancel without runtime status = %d: %s", rec.Code, rec.Body)
	}

	// A request without identity is unauthorized.
	noAuth := chi.NewRouter()
	noAuth.Route("/harness", h.RegisterRoutes)
	rec = httptest.NewRecorder()
	noAuth.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/harness/", nil))
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("unauthenticated status = %d", rec.Code)
	}
}

type fakeHarnessAdapter struct {
	started harness.StartRequest
}

func (f *fakeHarnessAdapter) Start(_ context.Context, req harness.StartRequest) (*harness.Session, error) {
	f.started = req
	return &harness.Session{ID: uuid.New(), OrgID: req.OrgID, Harness: req.Harness, Task: req.Task, Status: harness.StatusQueued}, nil
}

func (f *fakeHarnessAdapter) Stream(context.Context, uuid.UUID, uuid.UUID, harness.Sink) error {
	return nil
}

func (f *fakeHarnessAdapter) Decide(context.Context, uuid.UUID, uuid.UUID, uuid.UUID, bool, string) error {
	return nil
}

func (f *fakeHarnessAdapter) Cancel(context.Context, uuid.UUID, uuid.UUID) error { return nil }

func TestHarnessHandler_Start(t *testing.T) {
	fake := &fakeHarnessAdapter{}
	h := NewHarnessHandler(nil, fake, slog.Default())
	orgID, userID := uuid.New(), uuid.New()

	r := chi.NewRouter()
	r.Use(func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			next.ServeHTTP(w, r.WithContext(types.ToContext(r.Context(), &types.RequestContext{
				Identity: &types.Identity{UserID: userID, OrganizationID: orgID, Roles: []types.Role{{Name: "member"}}},
			})))
		})
	})
	r.Route("/harness", h.RegisterRoutes)

	post := func(body string) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/harness/", strings.NewReader(body)))
		return rec
	}

	if rec := post(`{"task":"fix the bug"}`); rec.Code != http.StatusCreated {
		t.Fatalf("valid start status = %d: %s", rec.Code, rec.Body)
	}
	if fake.started.Task != "fix the bug" || fake.started.OrgID != orgID {
		t.Fatalf("adapter received %+v", fake.started)
	}
	if rec := post(`{"task":"  "}`); rec.Code != http.StatusBadRequest {
		t.Fatalf("blank task status = %d", rec.Code)
	}
	if rec := post(`{"task":"x","harness":"other"}`); rec.Code != http.StatusBadRequest {
		t.Fatalf("unknown harness status = %d", rec.Code)
	}
	if rec := post(`{"task":"x","budget_coins":-1}`); rec.Code != http.StatusBadRequest {
		t.Fatalf("negative budget status = %d", rec.Code)
	}

	// Viewer is forbidden before any payload validation.
	viewer := chi.NewRouter()
	viewer.Use(func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			next.ServeHTTP(w, r.WithContext(types.ToContext(r.Context(), &types.RequestContext{
				Identity: &types.Identity{UserID: userID, OrganizationID: orgID, Roles: []types.Role{{Name: "viewer"}}},
			})))
		})
	})
	viewer.Route("/harness", h.RegisterRoutes)
	rec := httptest.NewRecorder()
	viewer.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/harness/", strings.NewReader(`{"task":"x"}`)))
	if rec.Code != http.StatusForbidden {
		t.Fatalf("viewer start status = %d", rec.Code)
	}
}
