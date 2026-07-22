package tools

import (
	"context"
	"strings"
	"testing"

	connectorDomain "company-brain/api/internal/connector/domain"
	"github.com/google/uuid"
)

type fakeConnectorRegistry struct{ names []string }

func (f *fakeConnectorRegistry) ListNames() []string { return f.names }

type fakeConnectorRepo struct {
	connectors []*connectorDomain.Connector
	err        error
}

func (f *fakeConnectorRepo) ListConnectors(_ context.Context, _ string) ([]*connectorDomain.Connector, error) {
	return f.connectors, f.err
}

func TestConnectorStatus_ListsRegisteredAndUnconnectedProviders(t *testing.T) {
	registry := &fakeConnectorRegistry{names: []string{"slack", "github", "notion"}}
	repo := &fakeConnectorRepo{connectors: []*connectorDomain.Connector{
		{ProviderName: "slack", State: connectorDomain.StateConnected},
	}}
	tool := NewConnectorStatus(repo, registry)

	out, err := tool.Gather(context.Background(), uuid.New(), "", 0)
	if err != nil {
		t.Fatalf("Gather: %v", err)
	}
	if !strings.Contains(out, "slack: Connected") {
		t.Errorf("expected slack's real state to be reported, got:\n%s", out)
	}
	if !strings.Contains(out, "github: not connected") || !strings.Contains(out, "notion: not connected") {
		t.Errorf("expected unconnected providers to be reported as not connected, got:\n%s", out)
	}
}

func TestConnectorStatus_UnsupportedNameIsSimplyAbsent(t *testing.T) {
	// The whole point: "whatsapp" is never in the registry's names, so it
	// never appears in the status block at all — the agent's system prompt
	// treats the list as complete, so an absent name reads as unsupported.
	registry := &fakeConnectorRegistry{names: []string{"slack"}}
	repo := &fakeConnectorRepo{}
	tool := NewConnectorStatus(repo, registry)

	out, err := tool.Gather(context.Background(), uuid.New(), "connect whatsapp", 0)
	if err != nil {
		t.Fatalf("Gather: %v", err)
	}
	if strings.Contains(strings.ToLower(out), "whatsapp") {
		t.Errorf("expected no mention of whatsapp (it isn't a registered connector), got:\n%s", out)
	}
	if !strings.Contains(out, "slack: not connected") {
		t.Errorf("expected slack listed as not connected, got:\n%s", out)
	}
}

func TestConnectorStatus_RepoErrorPropagates(t *testing.T) {
	registry := &fakeConnectorRegistry{names: []string{"slack"}}
	repo := &fakeConnectorRepo{err: context.DeadlineExceeded}
	tool := NewConnectorStatus(repo, registry)

	if _, err := tool.Gather(context.Background(), uuid.New(), "", 0); err == nil {
		t.Fatal("expected the repository error to propagate rather than being swallowed")
	}
}
