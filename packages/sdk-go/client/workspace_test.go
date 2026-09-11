package client

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	sdkerrors "company-brain/sdk-go/errors"
)

func TestWorkspaceHeaderPersonalVsOrg(t *testing.T) {
	personalID := "00000000-0000-0000-0000-000000000001"
	orgID := "00000000-0000-0000-0000-000000000002"
	cases := []struct {
		name string
		wid  string
	}{
		{"personal", personalID},
		{"org", orgID},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			var got string
			ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				got = r.Header.Get("X-Workspace-ID")
				w.WriteHeader(http.StatusOK)
				_, _ = w.Write([]byte(`{"success":true}`))
			}))
			defer ts.Close()
			cl := NewClient(Config{BaseURL: ts.URL, WorkspaceID: c.wid})
			_, err := cl.Memory.Consolidate(context.Background())
			if err != nil {
				t.Fatalf("consolidate err: %v", err)
			}
			if got != c.wid {
				t.Fatalf("expected X-Workspace-ID %q, got %q", c.wid, got)
			}
		})
	}
}

func TestWorkspaceExplicitParamOverridesClient(t *testing.T) {
	clientWid := "11111111-1111-1111-1111-111111111111"
	explicitWid := "22222222-2222-2222-2222-222222222222"
	var got string
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = r.Header.Get("X-Workspace-ID")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`[]`))
	}))
	defer ts.Close()
	cl := NewClient(Config{BaseURL: ts.URL, WorkspaceID: clientWid})
	_, err := cl.Memory.Recall(context.Background(), explicitWid, "q")
	if err != nil {
		t.Fatalf("recall err: %v", err)
	}
	if got != explicitWid {
		t.Fatalf("expected explicit %q, got %q", explicitWid, got)
	}
}

func TestWithWorkspaceSetter(t *testing.T) {
	var got string
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = r.Header.Get("X-Workspace-ID")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"success":true}`))
	}))
	defer ts.Close()
	cl := NewClient(Config{BaseURL: ts.URL})
	cl.WithWorkspace("abc-workspace")
	_, err := cl.Memory.Consolidate(context.Background())
	if err != nil {
		t.Fatalf("err: %v", err)
	}
	if got != "abc-workspace" {
		t.Fatalf("expected abc-workspace, got %q", got)
	}
	if cl.WorkspaceID() != "abc-workspace" {
		t.Fatalf("WorkspaceID mismatch")
	}
}

func TestNoWorkspaceFallsBackNoHeader(t *testing.T) {
	var got string
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = r.Header.Get("X-Workspace-ID")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"success":true}`))
	}))
	defer ts.Close()
	cl := NewClient(Config{BaseURL: ts.URL})
	_, err := cl.Memory.Consolidate(context.Background())
	if err != nil {
		t.Fatalf("err: %v", err)
	}
	if got != "" {
		t.Fatalf("expected no header, got %q", got)
	}
}

func TestSDKErrorForbiddenMapping(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusForbidden)
		_, _ = w.Write([]byte(`forbidden: sensitivity "confidential" not granted`))
	}))
	defer ts.Close()
	cl := NewClient(Config{BaseURL: ts.URL})
	_, err := cl.Memory.Recall(context.Background(), "wid", "q")
	if err == nil {
		t.Fatal("expected forbidden error")
	}
	var apiErr *sdkerrors.APIError
	if !sdkerrors.AsAPIError(err, &apiErr) {
		t.Fatalf("expected APIError, got %T %v", err, err)
	}
	if apiErr.Code != sdkerrors.CodeSensitivityDenied {
		t.Fatalf("expected SENSITIVITY_DENIED, got %q", apiErr.Code)
	}
	if !sdkerrors.IsForbidden(err) {
		t.Fatalf("IsForbidden should be true")
	}

	// Workspace boundary variant
	ts2 := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusForbidden)
		_, _ = w.Write([]byte(`workspace boundary`))
	}))
	defer ts2.Close()
	cl2 := NewClient(Config{BaseURL: ts2.URL})
	_, err = cl2.Memory.Recall(context.Background(), "wid", "q")
	var apiErr2 *sdkerrors.APIError
	_ = sdkerrors.AsAPIError(err, &apiErr2)
	if apiErr2.Code != sdkerrors.CodeWorkspaceBoundary {
		t.Fatalf("expected WORKSPACE_BOUNDARY, got %q", apiErr2.Code)
	}
}
