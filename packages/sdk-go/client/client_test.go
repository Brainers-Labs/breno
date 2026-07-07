package client

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestGoSDKClientAndRetries(t *testing.T) {
	attempts := 0
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		attempts++
		if attempts < 2 {
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"success":true}`))
	}))
	defer ts.Close()

	client := NewClient(Config{
		BaseURL:    ts.URL,
		Token:      "test-token",
		MaxRetries: 3,
		Timeout:    2 * time.Second,
	})

	success, err := client.Memory.Consolidate(context.Background())
	if err != nil {
		t.Fatalf("expected call success, got err: %v", err)
	}

	if !success {
		t.Errorf("expected true, got false")
	}

	if attempts != 2 {
		t.Errorf("expected 2 attempts after retry trigger, got %d", attempts)
	}
}
