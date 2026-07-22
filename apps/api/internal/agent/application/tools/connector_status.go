package tools

import (
	"context"
	"fmt"
	"sort"
	"strings"

	connectorDomain "company-brain/api/internal/connector/domain"
	"github.com/google/uuid"
)

// ConnectorNameLister is the narrow slice of connector/application's
// ConnectorRegistry this tool needs — just enough to enumerate the real,
// registered provider names, without importing the whole connector
// application layer into the agent tools package.
type ConnectorNameLister interface {
	ListNames() []string
}

// ConnectorLister is the narrow slice of connector/domain's ConnectorRepository
// this tool needs — just enough to list an org's configured connectors and
// their state, rather than the full CRUD/credentials/sync-log repository
// interface (which would make a test fake implement over a dozen unrelated
// methods just to satisfy the type).
type ConnectorLister interface {
	ListConnectors(ctx context.Context, orgID string) ([]*connectorDomain.Connector, error)
}

// ConnectorStatus tells ConnectorAgent which connectors are real, registered
// integrations on this platform, and which of those this specific org has
// already connected (and their state) — so the agent can't recommend an
// integration plan for something that was never a real, connectable option
// here (e.g. "WhatsApp", which is a separate feature, not a connector), and
// doesn't repeat generic advice for something already connected and healthy.
type ConnectorStatus struct {
	repo     ConnectorLister
	registry ConnectorNameLister
}

func NewConnectorStatus(repo ConnectorLister, registry ConnectorNameLister) *ConnectorStatus {
	return &ConnectorStatus{repo: repo, registry: registry}
}

func (t *ConnectorStatus) Name() string { return "connector_status" }

// Gather ignores query/limit (there's no relevance ranking here — the full
// list is always the answer) to satisfy the shared Retriever interface.
func (t *ConnectorStatus) Gather(ctx context.Context, orgID uuid.UUID, _ string, _ int) (string, error) {
	names := append([]string(nil), t.registry.ListNames()...)
	sort.Strings(names)

	configured, err := t.repo.ListConnectors(ctx, orgID.String())
	if err != nil {
		return "", err
	}
	stateByProvider := make(map[string]string, len(configured))
	for _, c := range configured {
		stateByProvider[c.ProviderName] = string(c.State)
	}

	var b strings.Builder
	b.WriteString("CONNECTOR STATUS — these are the ONLY real connectors this platform supports; anything else is not a real, connectable integration here:\n")
	for _, name := range names {
		if state, ok := stateByProvider[name]; ok {
			fmt.Fprintf(&b, "- %s: %s\n", name, state)
		} else {
			fmt.Fprintf(&b, "- %s: not connected\n", name)
		}
	}
	return b.String(), nil
}
