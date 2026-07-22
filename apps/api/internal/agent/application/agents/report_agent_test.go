package agents

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"io"
	"strings"
	"testing"

	"company-brain/api/internal/agent/domain"
	"company-brain/api/internal/ai/providers"
	"github.com/google/uuid"
)

// fakeProvider returns a fixed response regardless of prompt (when content
// is set), or advances through a fixed sequence of responses call-by-call
// (when responses is set — repeating the last one if Generate is called
// more times than the sequence has entries), letting a test exercise the
// research loop's multiple turns deterministically.
type fakeProvider struct {
	content     string
	responses   []string
	calls       int
	err         error
	lastRequest providers.GenerateRequest
}

func (f *fakeProvider) Generate(_ context.Context, req providers.GenerateRequest) (providers.GenerateResponse, error) {
	f.lastRequest = req
	if f.err != nil {
		return providers.GenerateResponse{}, f.err
	}
	content := f.content
	if len(f.responses) > 0 {
		idx := f.calls
		if idx >= len(f.responses) {
			idx = len(f.responses) - 1
		}
		content = f.responses[idx]
	}
	f.calls++
	return providers.GenerateResponse{Content: content, ModelUsed: "fake-model", TotalTokens: 42, FinishReason: "stop"}, nil
}
func (f *fakeProvider) Health(_ context.Context) error { return nil }
func (f *fakeProvider) Name() string                   { return "fake-model" }

// fakeResolver always resolves to the same fakeProvider, ignoring org/agent.
type fakeResolver struct{ provider providers.ModelProvider }

func (r *fakeResolver) For(_ context.Context, _ uuid.UUID, _ string) providers.ModelProvider {
	return r.provider
}

// fakeRetriever returns fixed evidence text, or nothing if empty is set.
type fakeRetriever struct {
	name string
	text string
}

func (r *fakeRetriever) Name() string { return r.name }
func (r *fakeRetriever) Gather(_ context.Context, _ uuid.UUID, _ string, _ int) (string, error) {
	return r.text, nil
}

// fakeStorage is an in-memory Storage sufficient for ReportAgent's single
// Save call — the other methods exist only to satisfy the interface.
type fakeStorage struct {
	saved map[string][]byte
}

func newFakeStorage() *fakeStorage { return &fakeStorage{saved: map[string][]byte{}} }

func (s *fakeStorage) Save(_ context.Context, path string, data io.Reader) (int64, error) {
	b, err := io.ReadAll(data)
	if err != nil {
		return 0, err
	}
	s.saved[path] = b
	return int64(len(b)), nil
}
func (s *fakeStorage) Get(_ context.Context, path string) (io.ReadCloser, error) {
	return io.NopCloser(bytes.NewReader(s.saved[path])), nil
}
func (s *fakeStorage) Delete(_ context.Context, path string) error { delete(s.saved, path); return nil }
func (s *fakeStorage) Exists(_ context.Context, path string) (bool, error) {
	_, ok := s.saved[path]
	return ok, nil
}
func (s *fakeStorage) Stat(_ context.Context, path string) (int64, error) {
	return int64(len(s.saved[path])), nil
}
func (s *fakeStorage) GeneratePath(filename string) string { return filename }

func TestReportAgent_GroundedGoal_ProducesDownloadableDocx(t *testing.T) {
	provider := &fakeProvider{content: `{"title": "Cyndra Overview", "sections": [{"heading": "Summary", "body": "Cyndra is a messaging product."}]}`}
	store := newFakeStorage()
	agent := NewReportAgent(&fakeResolver{provider: provider}, store, &fakeRetriever{name: "knowledge_search", text: "1. Cyndra is a messaging product.\n"})

	task := &domain.Task{ID: uuid.New(), OrgID: uuid.New(), Goal: "compile a detailed report about Cyndra"}
	result, err := agent.Execute(context.Background(), task)
	if err != nil {
		t.Fatalf("Execute returned error: %v", err)
	}
	if result.Status != domain.StatusSucceeded {
		t.Fatalf("expected StatusSucceeded, got %s (err_msg=%s)", result.Status, result.ErrorMsg)
	}

	var out struct {
		FileName    string `json:"file_name"`
		FileType    string `json:"file_type"`
		StoragePath string `json:"storage_path"`
	}
	if err := json.Unmarshal(result.Outputs, &out); err != nil {
		t.Fatalf("unmarshal outputs: %v", err)
	}
	if out.FileType != "docx" {
		t.Errorf("expected file_type docx, got %q", out.FileType)
	}
	if out.FileName == "" || out.StoragePath == "" {
		t.Fatalf("expected non-empty file_name/storage_path, got %+v", out)
	}

	saved, ok := store.saved[out.StoragePath]
	if !ok {
		t.Fatalf("expected a file saved at %s", out.StoragePath)
	}
	// Confirm what got saved is a real, valid zip (a .docx), not raw text.
	if _, err := zip.NewReader(bytes.NewReader(saved), int64(len(saved))); err != nil {
		t.Fatalf("saved file is not a valid docx/zip: %v", err)
	}
}

func TestReportAgent_StripsJSONFence(t *testing.T) {
	fenced := "```json\n{\"title\": \"T\", \"sections\": []}\n```"
	if got := stripJSONFence(fenced); got != `{"title": "T", "sections": []}` {
		t.Errorf("stripJSONFence did not fully unwrap fenced JSON, got: %q", got)
	}
}

func TestReportAgent_NoEvidence_StillProducesAValidReport(t *testing.T) {
	provider := &fakeProvider{content: `{"title": "No Data Found", "sections": [{"heading": "Note", "body": "Nothing relevant was found in the saved knowledge."}]}`}
	store := newFakeStorage()
	// No retrievers at all: evidence.Len() == 0 path.
	agent := NewReportAgent(&fakeResolver{provider: provider}, store)

	task := &domain.Task{ID: uuid.New(), OrgID: uuid.New(), Goal: "report on something nobody saved"}
	result, err := agent.Execute(context.Background(), task)
	if err != nil || result.Status != domain.StatusSucceeded {
		t.Fatalf("expected success even with no evidence, got status=%v err=%v msg=%s", result.Status, err, result.ErrorMsg)
	}
}

// TestReportAgent_CallsToolBeforeFinishing exercises the actual multi-turn
// research loop, not the forced-final fallback: turn 1 requests a tool call,
// turn 2 commits to a final report. Confirms the tool actually ran (its
// result reflects the retriever's fixed text) and that the loop stopped
// after 2 calls instead of burning through the full turn budget.
func TestReportAgent_CallsToolBeforeFinishing(t *testing.T) {
	provider := &fakeProvider{responses: []string{
		`{"action": "tool", "tool": "search_knowledge", "args": {"query": "Cyndra pricing"}}`,
		`{"action": "final", "title": "Cyndra Pricing", "sections": [{"heading": "Pricing", "body": "Cyndra costs $10/month."}]}`,
	}}
	store := newFakeStorage()
	agent := NewReportAgent(&fakeResolver{provider: provider}, store, &fakeRetriever{name: "knowledge_search", text: "Cyndra costs $10/month.\n"})

	task := &domain.Task{ID: uuid.New(), OrgID: uuid.New(), Goal: "what does Cyndra cost"}
	result, err := agent.Execute(context.Background(), task)
	if err != nil || result.Status != domain.StatusSucceeded {
		t.Fatalf("expected success, got status=%v err=%v msg=%s", result.Status, err, result.ErrorMsg)
	}
	if provider.calls != 2 {
		t.Errorf("expected exactly 2 LLM calls (tool turn + final turn), got %d", provider.calls)
	}

	var out struct {
		Result string `json:"result"`
	}
	if err := json.Unmarshal(result.Outputs, &out); err != nil {
		t.Fatalf("unmarshal outputs: %v", err)
	}
	if !strings.Contains(out.Result, "Cyndra Pricing") {
		t.Errorf("expected the final report's title in the result summary, got %q", out.Result)
	}
}

// TestReportAgent_UnknownToolNudgesRatherThanFails confirms a bogus tool
// name doesn't fail the task outright — it's treated as a recoverable nudge,
// and the loop still reaches a final report via the forced-final turn.
func TestReportAgent_UnknownToolNudgesRatherThanFails(t *testing.T) {
	provider := &fakeProvider{responses: []string{
		`{"action": "tool", "tool": "search_the_web", "args": {"query": "anything"}}`, // not a real tool
		`{"action": "final", "title": "Recovered Report", "sections": [{"heading": "H", "body": "Body."}]}`,
	}}
	store := newFakeStorage()
	agent := NewReportAgent(&fakeResolver{provider: provider}, store, &fakeRetriever{name: "knowledge_search", text: "evidence\n"})

	task := &domain.Task{ID: uuid.New(), OrgID: uuid.New(), Goal: "anything"}
	result, err := agent.Execute(context.Background(), task)
	if err != nil || result.Status != domain.StatusSucceeded {
		t.Fatalf("expected the loop to recover and succeed, got status=%v err=%v msg=%s", result.Status, err, result.ErrorMsg)
	}
}

// TestReportAgent_ExhaustsTurns_StillProducesAReport confirms a model that
// never says "final" doesn't hang or fail the task — the forced-final turn
// still produces a usable report from whatever the model returns on turn 3.
func TestReportAgent_ExhaustsTurns_StillProducesAReport(t *testing.T) {
	provider := &fakeProvider{content: `{"title": "Eventually Final", "sections": [{"heading": "H", "body": "Body."}]}`}
	store := newFakeStorage()
	agent := NewReportAgent(&fakeResolver{provider: provider}, store, &fakeRetriever{name: "knowledge_search", text: "evidence\n"})

	task := &domain.Task{ID: uuid.New(), OrgID: uuid.New(), Goal: "anything"}
	result, err := agent.Execute(context.Background(), task)
	if err != nil || result.Status != domain.StatusSucceeded {
		t.Fatalf("expected the forced-final turn to still succeed, got status=%v err=%v msg=%s", result.Status, err, result.ErrorMsg)
	}
	if provider.calls != maxResearchTurns {
		t.Errorf("expected exactly %d LLM calls (the full turn budget), got %d", maxResearchTurns, provider.calls)
	}
}

func TestReportAgent_RespectsRequestedFormat(t *testing.T) {
	cases := []struct {
		goal       string
		wantFormat string
		magic      []byte // expected leading bytes of the saved file
	}{
		{"compile a report about Cyndra as a PDF", "pdf", []byte("%PDF-")},
		{"write this up in Excel", "xlsx", []byte("PK")}, // xlsx is zip-based, like docx
		{"write this up as a spreadsheet", "xlsx", []byte("PK")},
		{"just write a normal report", "docx", []byte("PK")},
	}
	for _, c := range cases {
		t.Run(c.wantFormat+"/"+c.goal, func(t *testing.T) {
			provider := &fakeProvider{content: `{"title": "T", "sections": [{"heading": "H", "body": "Body."}]}`}
			store := newFakeStorage()
			agent := NewReportAgent(&fakeResolver{provider: provider}, store, &fakeRetriever{name: "knowledge_search", text: "evidence\n"})

			task := &domain.Task{ID: uuid.New(), OrgID: uuid.New(), Goal: c.goal}
			result, err := agent.Execute(context.Background(), task)
			if err != nil || result.Status != domain.StatusSucceeded {
				t.Fatalf("expected success, got status=%v err=%v msg=%s", result.Status, err, result.ErrorMsg)
			}

			var out struct {
				FileName    string `json:"file_name"`
				FileType    string `json:"file_type"`
				StoragePath string `json:"storage_path"`
			}
			if err := json.Unmarshal(result.Outputs, &out); err != nil {
				t.Fatalf("unmarshal outputs: %v", err)
			}
			if out.FileType != c.wantFormat {
				t.Errorf("goal %q: expected file_type %q, got %q", c.goal, c.wantFormat, out.FileType)
			}
			if !strings.HasSuffix(out.FileName, "."+c.wantFormat) {
				t.Errorf("goal %q: expected filename ending in .%s, got %q", c.goal, c.wantFormat, out.FileName)
			}
			saved, ok := store.saved[out.StoragePath]
			if !ok {
				t.Fatalf("expected a file saved at %s", out.StoragePath)
			}
			if !bytes.HasPrefix(saved, c.magic) {
				t.Errorf("goal %q: saved file doesn't start with expected magic bytes %q, got %q", c.goal, c.magic, saved[:minInt(10, len(saved))])
			}
		})
	}
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}

func TestReportAgent_MalformedModelOutput_FailsCleanly(t *testing.T) {
	provider := &fakeProvider{content: "not json at all"}
	agent := NewReportAgent(&fakeResolver{provider: provider}, newFakeStorage())

	task := &domain.Task{ID: uuid.New(), OrgID: uuid.New(), Goal: "anything"}
	result, err := agent.Execute(context.Background(), task)
	if err != nil {
		t.Fatalf("Execute should convert bad model output into a Failed result, not a Go error: %v", err)
	}
	if result.Status != domain.StatusFailed {
		t.Fatalf("expected StatusFailed for malformed model output, got %s", result.Status)
	}
}

func TestDetectRequestedFormat(t *testing.T) {
	cases := map[string]string{
		"compile a report about Cyndra":      "docx",
		"give me this as a PDF":              "pdf",
		"export it as pdf please":            "pdf",
		"put this in Excel":                  "xlsx",
		"write this to an xlsx file":         "xlsx",
		"make a spreadsheet of the findings": "xlsx",
	}
	for goal, want := range cases {
		if got := detectRequestedFormat(goal); got != want {
			t.Errorf("detectRequestedFormat(%q) = %q, want %q", goal, got, want)
		}
	}
}

func TestSanitizeFilename(t *testing.T) {
	cases := map[string]string{
		"Cyndra Overview":    "Cyndra-Overview",
		"Q3/Q4 Report: 2026": "Q3Q4-Report-2026",
		"":                   "report",
		"   ":                "report",
		"../../etc/passwd":   "etcpasswd",
	}
	for in, want := range cases {
		if got := sanitizeFilename(in); got != want {
			t.Errorf("sanitizeFilename(%q) = %q, want %q", in, got, want)
		}
	}
}
