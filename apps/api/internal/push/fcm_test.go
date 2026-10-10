package push

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestFCMSendRequestShape(t *testing.T) {
	var gotPath, gotBody string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		b, _ := io.ReadAll(r.Body)
		gotBody = string(b)
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	f := &fcmSender{client: server.Client(), projectID: "breno-proj", baseURL: server.URL}
	err := f.send(context.Background(), "device-token-456", Notification{Title: "Hi", Body: "there", Data: map[string]string{"type": "approval"}})
	if err != nil {
		t.Fatal(err)
	}

	if gotPath != "/v1/projects/breno-proj/messages:send" {
		t.Errorf("path = %q", gotPath)
	}
	for _, want := range []string{`"token":"device-token-456"`, `"title":"Hi"`, `"type":"approval"`} {
		if !strings.Contains(gotBody, want) {
			t.Errorf("body %q missing %q", gotBody, want)
		}
	}
}

// A notification with no Data must omit the "data" field entirely (FCM
// rejects a null data map on some client library versions), not send it as
// JSON null.
func TestFCMSendOmitsEmptyData(t *testing.T) {
	var gotBody string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		gotBody = string(b)
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	f := &fcmSender{client: server.Client(), projectID: "p", baseURL: server.URL}
	if err := f.send(context.Background(), "t1", Notification{Title: "Hi", Body: "there"}); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(gotBody, `"data"`) {
		t.Errorf("expected no data field, got %q", gotBody)
	}
}

func TestFCMSendSurfacesServerError(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte(`{"error":{"status":"NOT_FOUND"}}`))
	}))
	defer server.Close()

	f := &fcmSender{client: server.Client(), projectID: "p", baseURL: server.URL}
	err := f.send(context.Background(), "stale", Notification{Title: "Hi", Body: "there"})
	if err == nil {
		t.Fatal("expected an error for a 404 response")
	}
	if !strings.Contains(err.Error(), "404") || !strings.Contains(err.Error(), "NOT_FOUND") {
		t.Errorf("error = %q, want it to surface the status and body", err.Error())
	}
}

func TestNewFCMSenderRejectsBadServiceAccountJSON(t *testing.T) {
	if _, err := newFCMSender(context.Background(), Config{FCMProjectID: "p", FCMServiceAccountJSON: []byte("not json")}); err == nil {
		t.Fatal("expected an error for malformed service-account JSON")
	}
}
