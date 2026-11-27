package http

import (
	"context"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"

	"company-brain/api/internal/infrastructure/database/postgres"
	appTrust "company-brain/api/internal/trust"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

func TestTrustHandler_ReadPaths(t *testing.T) {
	dsn := os.Getenv("TEST_PG_DSN")
	if dsn == "" {
		t.Skip("TEST_PG_DSN not set; skipping integration test")
	}
	ctx := context.Background()
	client, err := postgres.NewClientWithDSN(ctx, dsn, slog.Default())
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()

	h := NewTrustHandler(appTrust.NewTrustEngine(client, nil, slog.Default()))
	r := chi.NewRouter()
	r.Get("/entity/{id}", h.GetEntityScore)
	r.Get("/conflicts", h.GetConflicts)
	r.Get("/provenance/{id}", h.GetProvenance)
	r.Get("/reasoning/{id}", h.GetReasoning)
	r.Get("/explain/{id}", h.GetExplain)
	r.Get("/alerts", h.GetAlerts)
	r.Get("/comments", h.ListComments)
	r.Get("/metrics", h.GetMetrics)

	do := func(path string) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
		return rec
	}

	if rec := do("/entity/" + uuid.NewString()); rec.Code != http.StatusNotFound {
		t.Fatalf("entity score status = %d: %s", rec.Code, rec.Body)
	}
	for _, path := range []string{"/conflicts", "/alerts", "/metrics"} {
		if rec := do(path); rec.Code != http.StatusOK {
			t.Fatalf("%s status = %d: %s", path, rec.Code, rec.Body)
		}
	}
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, withIdentity(httptest.NewRequest(http.MethodGet, "/comments?entity_id="+uuid.NewString(), nil), uuid.New()))
	if rec.Code != http.StatusOK {
		t.Fatalf("comments status = %d: %s", rec.Code, rec.Body)
	}
	for _, path := range []string{"/provenance/" + uuid.NewString(), "/reasoning/" + uuid.NewString(), "/explain/" + uuid.NewString()} {
		if rec := do(path); rec.Code >= 500 {
			t.Fatalf("%s status = %d: %s", path, rec.Code, rec.Body)
		}
	}
}
