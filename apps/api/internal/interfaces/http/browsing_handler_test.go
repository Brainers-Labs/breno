package http

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"company-brain/api/internal/featureflags"
)

type fakeBrowsingVerifier struct {
	identity BrowsingIdentity
	err      error
}

func (f fakeBrowsingVerifier) VerifyToken(ctx context.Context, raw string) (BrowsingIdentity, error) {
	return f.identity, f.err
}

func TestRequireExtensionToken_RejectsMissingBearer(t *testing.T) {
	mw := RequireExtensionToken(fakeBrowsingVerifier{})
	called := false
	h := mw(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { called = true }))

	req := httptest.NewRequest(http.MethodPost, "/browsing/match", nil)
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)

	if called {
		t.Error("handler should not run without a Bearer token")
	}
	if w.Code != http.StatusUnauthorized {
		t.Errorf("status = %d, want 401", w.Code)
	}
}

func TestRequireExtensionToken_RejectsInvalidToken(t *testing.T) {
	mw := RequireExtensionToken(fakeBrowsingVerifier{err: errors.New("revoked")})
	h := mw(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Error("handler should not run with an invalid token")
	}))

	req := httptest.NewRequest(http.MethodPost, "/browsing/match", nil)
	req.Header.Set("Authorization", "Bearer sirmx_mcp_bad")
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)

	if w.Code != http.StatusUnauthorized {
		t.Errorf("status = %d, want 401", w.Code)
	}
}

func TestRequireExtensionToken_AcceptsValidTokenAndSetsIdentity(t *testing.T) {
	want := BrowsingIdentity{OrgID: "org-1", UserID: "user-1"}
	mw := RequireExtensionToken(fakeBrowsingVerifier{identity: want})

	var got BrowsingIdentity
	var ok bool
	h := mw(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got, ok = browsingIdentityFromRequest(r)
	}))

	req := httptest.NewRequest(http.MethodPost, "/browsing/match", nil)
	req.Header.Set("Authorization", "Bearer sirmx_mcp_good")
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200 (default recorder status)", w.Code)
	}
	if !ok {
		t.Fatal("identity was not set in the request context")
	}
	if got != want {
		t.Errorf("identity = %+v, want %+v", got, want)
	}
}

func TestMatch_RejectsWhenFeatureFlagDisabled(t *testing.T) {
	// A nil-pool-backed featureflags.Service always resolves "not found",
	// which fails closed (disabled) — no live Postgres needed for this path.
	h := NewBrowsingHandler(featureflags.NewService(nil), nil, nil, nil)

	req := httptest.NewRequest(http.MethodPost, "/browsing/match", strings.NewReader(`{"url":"https://example.com","text_excerpt":"hello"}`))
	ctx := context.WithValue(req.Context(), browsingIdentityKey{}, BrowsingIdentity{OrgID: "org-1", UserID: "user-1"})
	req = req.WithContext(ctx)
	w := httptest.NewRecorder()
	h.Match(w, req)

	if w.Code != http.StatusForbidden {
		t.Errorf("status = %d, want 403 when the feature flag is off", w.Code)
	}
}

func TestMatch_RejectsWithoutIdentity(t *testing.T) {
	h := NewBrowsingHandler(featureflags.NewService(nil), nil, nil, nil)

	req := httptest.NewRequest(http.MethodPost, "/browsing/match", strings.NewReader(`{}`))
	w := httptest.NewRecorder()
	h.Match(w, req)

	if w.Code != http.StatusUnauthorized {
		t.Errorf("status = %d, want 401 without an identity in context", w.Code)
	}
}

func TestBrowsingHandler_Capture_WithoutIdentity(t *testing.T) {
	h := NewBrowsingHandler(featureflags.NewService(nil), nil, nil, nil)

	req := httptest.NewRequest(http.MethodPost, "/browsing/capture", strings.NewReader(`{"url":"https://example.com"}`))
	w := httptest.NewRecorder()
	h.Capture(w, req)

	if w.Code != http.StatusUnauthorized {
		t.Errorf("status = %d, want 401 without an identity in context", w.Code)
	}
}

func TestBrowsingHandler_Capture_MissingContent(t *testing.T) {
	h := NewBrowsingHandler(featureflags.NewService(nil), nil, nil, nil)

	req := httptest.NewRequest(http.MethodPost, "/browsing/capture", strings.NewReader(`{}`))
	ctx := context.WithValue(req.Context(), browsingIdentityKey{}, BrowsingIdentity{OrgID: "org-1", UserID: "user-1"})
	req = req.WithContext(ctx)
	w := httptest.NewRecorder()
	h.Capture(w, req)

	if w.Code != http.StatusBadRequest {
		t.Errorf("status = %d, want 400 when neither url nor snippet is provided", w.Code)
	}
}

func TestBrowsingHandler_Capture_UnconfiguredCaptureService(t *testing.T) {
	h := NewBrowsingHandler(featureflags.NewService(nil), nil, nil, nil)

	req := httptest.NewRequest(http.MethodPost, "/browsing/capture", strings.NewReader(`{"url":"https://example.com"}`))
	ctx := context.WithValue(req.Context(), browsingIdentityKey{}, BrowsingIdentity{OrgID: "org-1", UserID: "user-1"})
	req = req.WithContext(ctx)
	w := httptest.NewRecorder()
	h.Capture(w, req)

	if w.Code != http.StatusServiceUnavailable {
		t.Errorf("status = %d, want 503 when capture service is nil", w.Code)
	}
}

