package tools

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/google/uuid"

	"company-brain/api/internal/interfaces/mcp/protocol"
	"company-brain/api/internal/interfaces/mcp/registry"
	"company-brain/api/internal/interfaces/mcp/server"
)

// prompts_test.go covers the shipped prompts library: exactly the three
// proposals' prompts, real argument interpolation, and honest instruction
// content (no fabricated knowledge).

func registerPrompts() *registry.ToolRegistry {
	reg := registry.NewToolRegistry()
	RegisterPrompts(reg)
	return reg
}

func TestPromptsLibrary_ExactlyThreePrompts(t *testing.T) {
	prompts := registerPrompts().ListPrompts()
	if len(prompts) != 3 {
		t.Fatalf("expected 3 prompts, got %d: %+v", len(prompts), promptNames(prompts))
	}
	want := map[string]bool{"propose-capture": false, "work-briefing": false, "digest-review": false}
	for _, p := range prompts {
		if _, ok := want[p.Name]; !ok {
			t.Errorf("unexpected prompt %q", p.Name)
			continue
		}
		want[p.Name] = true
		if p.Description == "" {
			t.Errorf("prompt %q has an empty description", p.Name)
		}
		if p.Handler == nil {
			t.Errorf("prompt %q has no handler", p.Name)
		}
	}
	for name, seen := range want {
		if !seen {
			t.Errorf("missing prompt %q", name)
		}
	}
}

func promptNames(ps []registry.Prompt) []string {
	names := make([]string, 0, len(ps))
	for _, p := range ps {
		names = append(names, p.Name)
	}
	return names
}

func TestPromptsLibrary_ProposeCaptureEncodesTwoPhaseCadence(t *testing.T) {
	reg := registerPrompts()
	text, err := reg.ExecutePrompt(context.Background(), "propose-capture", nil)
	if err != nil {
		t.Fatalf("execute propose-capture: %v", err)
	}
	for _, must := range []string{"capture_note", "capture_confirm", "yes", "24 hours"} {
		if !strings.Contains(text, must) {
			t.Errorf("propose-capture text missing %q:\n%s", must, text)
		}
	}
}

func TestPromptsLibrary_WorkBriefingInterpolation(t *testing.T) {
	reg := registerPrompts()
	text, err := reg.ExecutePrompt(context.Background(), "work-briefing", map[string]string{
		"since": "yesterday morning",
		"focus": "pricing decision",
	})
	if err != nil {
		t.Fatalf("execute work-briefing: %v", err)
	}
	if !strings.Contains(text, "yesterday morning") || !strings.Contains(text, "pricing decision") {
		t.Errorf("arguments must be interpolated into the briefing, got:\n%s", text)
	}
	if !strings.Contains(text, "list_documents") || !strings.Contains(strings.ToLower(text), "search") {
		t.Errorf("briefing must name the real tools it rides on, got:\n%s", text)
	}
	// Without args, the default anchor must not claim anything specific.
	def, err := reg.ExecutePrompt(context.Background(), "work-briefing", nil)
	if err != nil {
		t.Fatalf("execute work-briefing empty: %v", err)
	}
	if strings.Contains(def, "yesterday") {
		t.Errorf("default anchor must not fabricate a reference point, got:\n%s", def)
	}
}

func TestPromptsLibrary_DigestReviewQuotesArgsAndFlagsDegraded(t *testing.T) {
	reg := registerPrompts()
	text, err := reg.ExecutePrompt(context.Background(), "digest-review", map[string]string{
		"digest":   "Weekly digest body",
		"findings": "F1: a finding",
	})
	if err != nil {
		t.Fatalf("execute digest-review: %v", err)
	}
	if !strings.Contains(text, "Weekly digest body") || !strings.Contains(text, "F1: a finding") {
		t.Errorf("digest-review must quote provided digest/findings verbatim, got:\n%s", text)
	}
	if !strings.Contains(strings.ToLower(text), "degraded") {
		t.Errorf("digest-review must tell the reviewer to flag degraded steps, got:\n%s", text)
	}
	empty, err := reg.ExecutePrompt(context.Background(), "digest-review", nil)
	if err != nil {
		t.Fatalf("execute digest-review empty: %v", err)
	}
	if !strings.Contains(empty, "approvals inbox") {
		t.Errorf("digest-review without args must point to the real source, got:\n%s", empty)
	}
}

// The library is registered in bootstrap, so it must also be usable through
// the live server surface: prompts/list advertises it, prompts/get renders it.
func TestPromptsLibrary_ThroughServerSurface(t *testing.T) {
	srv := server.NewServer(registerPrompts(), nil)
	ctx := server.ContextWithSession(context.Background(), server.NewSession(uuid.New(), uuid.New()))

	list := srv.HandleMessage(ctx, &protocol.JSONRPCMessage{JSONRPC: "2.0", Method: "prompts/list", ID: 1})
	if list.Error != nil {
		t.Fatalf("prompts/list errored: %v", list.Error)
	}
	if !strings.Contains(string(list.Result), "propose-capture") ||
		!strings.Contains(string(list.Result), "work-briefing") ||
		!strings.Contains(string(list.Result), "digest-review") {
		t.Errorf("prompts/list must advertise the three prompts, got %s", list.Result)
	}

	params, _ := json.Marshal(map[string]string{"name": "propose-capture"})
	get := srv.HandleMessage(ctx, &protocol.JSONRPCMessage{JSONRPC: "2.0", Method: "prompts/get", Params: params, ID: 2})
	if get.Error != nil {
		t.Fatalf("prompts/get errored: %v", get.Error)
	}
	if !strings.Contains(string(get.Result), "capture_note") || !strings.Contains(string(get.Result), "capture_confirm") {
		t.Errorf("propose-capture prompt must render the two-phase cadence, got %s", get.Result)
	}
}
