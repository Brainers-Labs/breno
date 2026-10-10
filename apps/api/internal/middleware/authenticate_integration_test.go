package middleware

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"

	"company-brain/api/internal/infrastructure/database/postgres"
	"company-brain/api/internal/security"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

func TestAuthenticate_MembershipAndViewerRules(t *testing.T) {
	dsn := os.Getenv("TEST_PG_DSN")
	if dsn == "" {
		t.Skip("TEST_PG_DSN not set; skipping integration test")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	t.Cleanup(pool.Close)

	org, member, viewer, removed := uuid.New(), uuid.New(), uuid.New(), uuid.New()
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(ctx, sql, args...); err != nil {
			t.Fatalf("%s: %v", sql, err)
		}
	}
	exec(`INSERT INTO organizations (id, name) VALUES ($1, 'Auth test')`, org)
	for role, id := range map[string]uuid.UUID{"member": member, "viewer": viewer, "admin": removed} {
		exec(`INSERT INTO users (id, email, status) VALUES ($1, $2, 'active')`, id, id.String()+"@example.test")
		exec(`INSERT INTO organization_members (org_id, user_id, role) VALUES ($1, $2, $3)`, org, id, role)
	}
	exec(`UPDATE organization_members SET deleted_at = NOW() WHERE user_id = $1`, removed)
	t.Cleanup(func() {
		c := context.Background()
		_, _ = pool.Exec(c, `DELETE FROM organization_members WHERE org_id = $1`, org)
		_, _ = pool.Exec(c, `DELETE FROM organizations WHERE id = $1`, org)
		_, _ = pool.Exec(c, `DELETE FROM users WHERE id = ANY($1)`, []uuid.UUID{member, viewer, removed})
	})

	jwt, err := security.NewJWTProvider("integration-test-secret-that-is-long-enough")
	if err != nil {
		t.Fatal(err)
	}
	m := NewAuthMiddleware(jwt, &postgres.Client{Pool: pool}, nil)
	ok := m.Authenticate(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) }))

	call := func(user uuid.UUID, method, path string) int {
		// The token still claims the (stale) role it was minted with — the
		// middleware must use the live membership instead.
		tok, err := jwt.GenerateToken(security.JWTClaims{UserID: user, OrganizationID: org, SessionID: uuid.New(), Role: "admin"})
		if err != nil {
			t.Fatal(err)
		}
		req := httptest.NewRequest(method, path, nil)
		req.Header.Set("Authorization", "Bearer "+tok)
		rec := httptest.NewRecorder()
		ok.ServeHTTP(rec, req)
		return rec.Code
	}

	cases := []struct {
		name   string
		user   uuid.UUID
		method string
		path   string
		want   int
	}{
		{"removed member is rejected", removed, http.MethodGet, "/api/v1/documents", http.StatusUnauthorized},
		{"viewer can read", viewer, http.MethodGet, "/api/v1/documents", http.StatusOK},
		{"viewer can ask", viewer, http.MethodPost, "/api/v1/search/ask", http.StatusOK},
		{"viewer cannot upload", viewer, http.MethodPost, "/api/v1/documents/upload", http.StatusForbidden},
		{"viewer cannot write meetings", viewer, http.MethodPost, "/api/v1/meetings", http.StatusForbidden},
		{"member can upload", member, http.MethodPost, "/api/v1/documents/upload", http.StatusOK},
	}
	for _, c := range cases {
		if got := call(c.user, c.method, c.path); got != c.want {
			t.Errorf("%s: %s %s = %d, want %d", c.name, c.method, c.path, got, c.want)
		}
	}
}
