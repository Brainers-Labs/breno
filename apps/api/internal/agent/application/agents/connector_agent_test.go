package agents

import (
	"context"
	"strings"
	"testing"

	"company-brain/api/internal/agent/domain"
	"github.com/google/uuid"
)

func TestConnectorAgent_PrependsConnectorStatusToThePrompt(t *testing.T) {
	// fakeRetriever (defined in report_agent_test.go) stands in for
	// connector_status here — same Retriever interface, so ConnectorAgent
	// doesn't need to know it's talking to the real connector repo/registry.
	statusText := "CONNECTOR STATUS — these are the ONLY real connectors this platform supports:\n- slack: Connected\n- github: not connected\n"
	status := &fakeRetriever{name: "connector_status", text: statusText}
	provider := &fakeProvider{content: "Slack is already connected; no action needed."}
	agent := NewConnectorAgent(&fakeResolver{provider: provider}, status)

	task := &domain.Task{ID: uuid.New(), OrgID: uuid.New(), Goal: "connect whatsapp"}
	result, err := agent.Execute(context.Background(), task)
	if err != nil {
		t.Fatalf("Execute returned error: %v", err)
	}
	if result.Status != domain.StatusSucceeded {
		t.Fatalf("expected StatusSucceeded, got %s (err_msg=%s)", result.Status, result.ErrorMsg)
	}
	if !strings.Contains(provider.lastRequest.UserPrompt, statusText) {
		t.Errorf("expected the connector status block in the actual prompt sent to the model, got prompt:\n%s", provider.lastRequest.UserPrompt)
	}
	if !strings.Contains(provider.lastRequest.UserPrompt, "connect whatsapp") {
		t.Errorf("expected the original goal still present in the prompt, got:\n%s", provider.lastRequest.UserPrompt)
	}
}

func TestConnectorAgent_WorksWithoutAStatusRetriever(t *testing.T) {
	// A nil status Retriever must not panic — defensive nil-check mirrors
	// DocumentAgent's optional-retriever pattern.
	provider := &fakeProvider{content: "Generic advice."}
	agent := NewConnectorAgent(&fakeResolver{provider: provider}, nil)

	task := &domain.Task{ID: uuid.New(), OrgID: uuid.New(), Goal: "connect slack"}
	result, err := agent.Execute(context.Background(), task)
	if err != nil || result.Status != domain.StatusSucceeded {
		t.Fatalf("expected success with a nil status retriever, got status=%v err=%v msg=%s", result.Status, err, result.ErrorMsg)
	}
}

func TestConnectorAgent_StatusRetrieverErrorDoesNotFailTheTask(t *testing.T) {
	// A Retriever that errors (e.g. a transient DB issue) degrades to no
	// grounding rather than failing the whole task — matches the same
	// best-effort pattern SearchAgent/DocumentAgent already use for their
	// retrievers (Gather errors are swallowed, not propagated).
	erroringStatus := &erroringRetriever{}
	provider := &fakeProvider{content: "Generic advice without grounding."}
	agent := NewConnectorAgent(&fakeResolver{provider: provider}, erroringStatus)

	task := &domain.Task{ID: uuid.New(), OrgID: uuid.New(), Goal: "connect slack"}
	result, err := agent.Execute(context.Background(), task)
	if err != nil || result.Status != domain.StatusSucceeded {
		t.Fatalf("expected the task to still succeed despite a retriever error, got status=%v err=%v msg=%s", result.Status, err, result.ErrorMsg)
	}
}

type erroringRetriever struct{}

func (r *erroringRetriever) Name() string { return "erroring" }
func (r *erroringRetriever) Gather(_ context.Context, _ uuid.UUID, _ string, _ int) (string, error) {
	return "", context.DeadlineExceeded
}
