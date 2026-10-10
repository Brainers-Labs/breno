package middleware

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestTimeoutByPathGivesAnswersALongerBudget(t *testing.T) {
	var deadlines = map[string]time.Duration{}
	h := TimeoutByPath(30*time.Second, 90*time.Second, "/api/v1/search/ask")(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		d, _ := r.Context().Deadline()
		deadlines[r.URL.Path] = time.Until(d).Round(time.Second)
	}))
	for _, p := range []string{"/api/v1/search/ask", "/api/v1/documents"} {
		h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodPost, p, nil).WithContext(context.Background()))
	}
	if deadlines["/api/v1/search/ask"] != 90*time.Second || deadlines["/api/v1/documents"] != 30*time.Second {
		t.Fatalf("deadlines = %v", deadlines)
	}
}
