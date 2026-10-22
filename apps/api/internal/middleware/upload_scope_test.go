package middleware

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"company-brain/api/internal/security"
	"github.com/google/uuid"
)

func TestUploadTokenMayCall(t *testing.T) {
	allowed := map[string]bool{
		"POST /api/v1/documents/upload":       true,
		"POST /api/v1/documents/upload/bulk":  true,
		"GET /api/v1/documents/upload":        false,
		"POST /api/v1/documents/upload/token": false, // cannot mint more tokens
		"POST /api/v1/documents/capture":      false,
		"GET /api/v1/documents":               false,
		"DELETE /api/v1/documents/x":          false,
		"POST /api/v1/documents/upload/":      false,
		"GET /api/v1/me":                      false,
	}
	for k, want := range allowed {
		var method, path string
		for i := range k {
			if k[i] == ' ' {
				method, path = k[:i], k[i+1:]
				break
			}
		}
		if got := uploadTokenMayCall(method, path); got != want {
			t.Errorf("%s: got %v, want %v", k, got, want)
		}
	}
}

// An upload token used anywhere but the upload calls is refused before any
// database lookup, so the check cannot be skipped by a lookup failing open.
func TestAuthenticate_UploadTokenCannotCallOtherRoutes(t *testing.T) {
	jwt, err := security.NewJWTProvider("unit-test-secret-that-is-long-enough-for-hmac")
	if err != nil {
		t.Fatal(err)
	}
	tok, _ := jwt.GenerateToken(security.JWTClaims{
		UserID: uuid.New(), OrganizationID: uuid.New(), SessionID: uuid.New(),
		Scope: security.ScopeUpload, ExpiresAt: time.Now().Add(time.Minute).Unix(),
	})
	m := NewAuthMiddleware(jwt, nil, nil)
	h := m.Authenticate(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) }))
	for _, c := range []struct{ method, path string }{
		{"GET", "/api/v1/me"},
		{"GET", "/api/v1/documents"},
		{"POST", "/api/v1/documents/capture"},
		{"POST", "/api/v1/documents/upload/token"},
		{"DELETE", "/api/v1/documents/abc"},
	} {
		req := httptest.NewRequest(c.method, c.path, nil)
		req.Header.Set("Authorization", "Bearer "+tok)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusForbidden {
			t.Errorf("%s %s with an upload token = %d, want 403", c.method, c.path, rec.Code)
		}
	}
}
