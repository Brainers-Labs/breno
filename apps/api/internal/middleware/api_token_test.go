package middleware

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
)

type memCounter struct {
	mu sync.Mutex
	n  map[string]int64
}

func (m *memCounter) Incr(_ context.Context, key string, _ time.Duration) (int64, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.n == nil {
		m.n = map[string]int64{}
	}
	m.n[key]++
	return m.n[key], nil
}

func TestMatchPublicRoute(t *testing.T) {
	id := uuid.NewString()
	cases := []struct {
		method, path, scope string
		ok                  bool
	}{
		{"GET", "/api/v1/documents", ScopeRead, true},
		{"GET", "/api/v1/documents/", ScopeRead, true},
		{"GET", "/api/v1/documents/cards", ScopeRead, true},
		{"GET", "/api/v1/documents/" + id, ScopeRead, true},
		{"HEAD", "/api/v1/documents/" + id, ScopeRead, true},
		{"GET", "/api/v1/documents/" + id + "/text", ScopeRead, true},
		{"PATCH", "/api/v1/documents/" + id + "/content", ScopeWrite, true},
		{"POST", "/api/v1/search/ask", ScopeAsk, true},
		{"POST", "/api/v1/knowledge/export/zip", ScopeExport, true},
		// Static siblings of {id} and everything else are refused.
		{"GET", "/api/v1/documents/trash", "", false},
		{"GET", "/api/v1/documents/clearance", "", false},
		{"DELETE", "/api/v1/documents/" + id, "", false},
		{"PATCH", "/api/v1/documents/" + id, "", false},
		{"POST", "/api/v1/knowledge/import", "", false},
		{"GET", "/api/v1/users", "", false},
		{"GET", "/api/v1/settings", "", false},
		{"POST", "/api/v1/mcp/tokens", "", false},
		{"GET", "/api/v1/connectors/catalog", "", false},
	}
	for _, c := range cases {
		rt, ok := MatchPublicRoute(c.method, c.path)
		if ok != c.ok || (ok && rt.Scope != c.scope) {
			t.Errorf("%s %s: got (%v, %q), want (%v, %q)", c.method, c.path, ok, rt.Scope, c.ok, c.scope)
		}
	}
}

// The checks that run before any database access: route allowlist, token
// validity, scope and the per-token / per-IP windows.
func TestAPITokenAuth_PreDatabaseChecks(t *testing.T) {
	org, user := uuid.New(), uuid.New()
	verify := func(_ context.Context, raw string) (uuid.UUID, uuid.UUID, []string, error) {
		switch raw {
		case APITokenPrefix + "read":
			return org, user, []string{"read"}, nil
		case APITokenPrefix + "ask":
			return org, user, []string{"ask"}, nil
		}
		return uuid.Nil, uuid.Nil, nil, errors.New("invalid")
	}
	newMW := func(perToken, perIP int64) http.Handler {
		m := NewAuthMiddleware(nil, nil, nil)
		m.SetAPITokens(APITokenConfig{Verify: verify, Limiter: NewRateLimiterWithStore(&memCounter{}, nil), PerTokenLimit: perToken, PerIPLimit: perIP})
		return m.Authenticate(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			t.Error("handler must not run")
		}))
	}
	call := func(h http.Handler, method, path, token string) (int, string) {
		req := httptest.NewRequest(method, path, nil)
		req.Header.Set("Authorization", "Bearer "+token)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec.Code, rec.Body.String()
	}
	h := newMW(100, 100)
	if code, body := call(h, "DELETE", "/api/v1/documents/"+uuid.NewString(), APITokenPrefix+"read"); code != 403 || !strings.Contains(body, "this endpoint requires a signed-in session") {
		t.Errorf("non-subset route: %d %s", code, body)
	}
	if code, body := call(h, "GET", "/api/v1/users", APITokenPrefix+"read"); code != 403 || !strings.Contains(body, "SESSION_REQUIRED") {
		t.Errorf("/users: %d %s", code, body)
	}
	if code, body := call(h, "GET", "/api/v1/documents", APITokenPrefix+"bogus"); code != 401 || !strings.Contains(body, "INVALID_TOKEN") {
		t.Errorf("bad token: %d %s", code, body)
	}
	if code, body := call(h, "POST", "/api/v1/knowledge/export", APITokenPrefix+"read"); code != 403 || !strings.Contains(body, "INSUFFICIENT_SCOPE") {
		t.Errorf("wrong scope: %d %s", code, body)
	}

	// Per-token window: the 3rd call with a limit of 2 is refused before
	// the membership lookup (scope-refused calls don't count).
	h = newMW(2, 100)
	for i := 0; i < 2; i++ {
		_, _ = call(h, "POST", "/api/v1/search/ask", APITokenPrefix+"ask")
	}
	code, _ := call(h, "POST", "/api/v1/search/ask", APITokenPrefix+"ask")
	if code != http.StatusTooManyRequests {
		t.Errorf("per-token limit: got %d, want 429", code)
	}

	// Per-IP window applies to any token traffic, valid or not.
	h = newMW(100, 1)
	_, _ = call(h, "GET", "/api/v1/documents", APITokenPrefix+"bogus")
	if code, _ := call(h, "GET", "/api/v1/documents", APITokenPrefix+"bogus"); code != http.StatusTooManyRequests {
		t.Errorf("per-IP limit: got %d, want 429", code)
	}
}
