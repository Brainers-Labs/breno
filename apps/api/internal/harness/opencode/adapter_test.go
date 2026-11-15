package opencode

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"company-brain/api/internal/harness"

	"github.com/google/uuid"
)

func TestAdapterRunsPromptAndMapsParts(t *testing.T) {
	var promptBody map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/session":
			_ = json.NewEncoder(w).Encode(map[string]any{"id": "oc-1"})
		case "/session/oc-1/message":
			if err := json.NewDecoder(r.Body).Decode(&promptBody); err != nil {
				t.Errorf("prompt body: %v", err)
			}
			_ = json.NewEncoder(w).Encode(map[string]any{
				"parts": []map[string]any{
					{"type": "text", "text": "opened the change"},
					{"type": "tool", "tool": "bash", "state": map[string]any{
						"status": "completed", "output": "ok", "title": "go test ./...",
					}},
				},
			})
		case "/session/oc-1/abort":
			w.WriteHeader(http.StatusNoContent)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	store := harness.NewMemoryStore()
	adapter := NewAdapter(NewClient(srv.URL), store, nil)
	adapter.Provider, adapter.Model = "google", "gemini-2.5-pro"
	org, user := uuid.New(), uuid.New()
	s, err := adapter.Start(context.Background(), harness.StartRequest{
		OrgID: org, CreatedBy: &user, Harness: "opencode", Task: "Open a PR",
		ModelProvider: "google", Model: "gemini-2.5-pro",
	})
	if err != nil {
		t.Fatalf("start: %v", err)
	}
	if s.RuntimeSessionID != "oc-1" {
		t.Fatalf("runtime id = %q", s.RuntimeSessionID)
	}

	deadline := time.Now().Add(3 * time.Second)
	for {
		got, _ := store.GetSession(context.Background(), org, s.ID)
		if got.Status.Terminal() {
			if got.Status != harness.StatusCompleted {
				t.Fatalf("status = %s, want completed", got.Status)
			}
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("session did not complete; status %s", got.Status)
		}
		time.Sleep(10 * time.Millisecond)
	}

	if promptBody["agent"] != "coding-employee" {
		t.Fatalf("agent = %v", promptBody["agent"])
	}
	if model, ok := promptBody["model"].(map[string]any); !ok || model["providerID"] != "google" || model["modelID"] != "gemini-2.5-pro" {
		t.Fatalf("model = %#v", promptBody["model"])
	}

	events, _ := store.Events(context.Background(), org, s.ID, 0)
	var text, tool, completed bool
	for _, ev := range events {
		switch ev.Type {
		case harness.EventMessage:
			text = true
		case harness.EventToolCompleted:
			tool = true
		case harness.EventCompleted:
			completed = true
		}
	}
	if !text || !tool || !completed {
		t.Fatalf("events text=%v tool=%v completed=%v", text, tool, completed)
	}
}

func TestAdapterCancelAbortsRuntime(t *testing.T) {
	aborted := false
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/session":
			_ = json.NewEncoder(w).Encode(map[string]any{"id": "oc-2"})
		case "/session/oc-2/message":
			// Block long enough for the test to cancel.
			time.Sleep(2 * time.Second)
			_ = json.NewEncoder(w).Encode(map[string]any{"parts": []any{}})
		case "/session/oc-2/abort":
			aborted = true
			w.WriteHeader(http.StatusNoContent)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	store := harness.NewMemoryStore()
	adapter := NewAdapter(NewClient(srv.URL), store, nil)
	org, user := uuid.New(), uuid.New()
	s, err := adapter.Start(context.Background(), harness.StartRequest{
		OrgID: org, CreatedBy: &user, Harness: "opencode", Task: "Long task",
	})
	if err != nil {
		t.Fatalf("start: %v", err)
	}
	if err := adapter.Cancel(context.Background(), org, s.ID); err != nil {
		t.Fatalf("cancel: %v", err)
	}
	got, _ := store.GetSession(context.Background(), org, s.ID)
	if got.Status != harness.StatusCancelled {
		t.Fatalf("status = %s, want cancelled", got.Status)
	}
	if !aborted {
		t.Fatal("runtime abort was not called")
	}
}
