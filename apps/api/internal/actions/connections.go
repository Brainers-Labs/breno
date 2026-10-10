package actions

import (
	"context"
	"errors"
	"fmt"

	connDomain "company-brain/api/internal/connector/domain"
	"company-brain/api/internal/connector/providers"

	"github.com/google/uuid"
)

// ErrConnectorNotConnected: the workspace hasn't connected the integration an
// action needs, so nothing was (or can be) sent.
var ErrConnectorNotConnected = errors.New("isn't connected for this workspace, so nothing was sent — connect it, then run the approved action again")

// ConnectedExecutor is an integration adapter that can execute actions once
// initialized and authenticated with one workspace's connection.
type ConnectedExecutor interface {
	ActionExecutor
	Initialize(ctx context.Context, cfg *connDomain.ConnectorConfiguration) error
	Authenticate(ctx context.Context, cred *connDomain.ConnectorCredential) error
}

// ConnectionSource finds a workspace's connections (the connector repository).
type ConnectionSource interface {
	ListConnectors(ctx context.Context, orgID string) ([]*connDomain.Connector, error)
	GetCredential(ctx context.Context, connectorID string) (*connDomain.ConnectorCredential, error)
	GetConfiguration(ctx context.Context, connectorID string) (*connDomain.ConnectorConfiguration, error)
}

type connectorBinding struct {
	provider    string // connector provider name, e.g. "google_calendar"
	displayName string
	newExec     func() ConnectedExecutor
}

// RegisterConnector binds an action connector key (e.g. "calendar") to the
// integration that executes it. Each execution gets a fresh adapter
// authenticated with that workspace's own credentials — never a shared,
// process-wide token.
func (s *Service) RegisterConnector(actionKey, providerName, displayName string, newExec func() ConnectedExecutor) {
	if s.bindings == nil {
		s.bindings = map[string]connectorBinding{}
	}
	s.bindings[actionKey] = connectorBinding{provider: providerName, displayName: displayName, newExec: newExec}
}

// SetConnections wires the connector repository.
func (s *Service) SetConnections(src ConnectionSource) { s.connections = src }

// usableStates are connection states in which the stored credential is live.
var usableStates = map[connDomain.ConnectorState]bool{
	connDomain.StateConnected: true, connDomain.StateHealthy: true, connDomain.StateSyncing: true,
	connDomain.StateRateLimited: true, connDomain.StateAuthenticating: true,
}

// executorFor returns an executor for the workspace: a bound integration
// authenticated with its connection, or a statically registered executor.
func (s *Service) executorFor(ctx context.Context, workspaceID uuid.UUID, connectorKey string) (ActionExecutor, error) {
	if connectorKey == mcpConnectorKey {
		if s.mcp == nil {
			return nil, fmt.Errorf("MCP tools %w", ErrConnectorNotConnected)
		}
		return &mcpExecutor{mcp: s.mcp}, nil
	}
	// A Nango connection (ADR-015) takes precedence over native credentials.
	if ex, err := s.nangoExecutorFor(ctx, workspaceID, connectorKey); err != nil || ex != nil {
		return ex, err
	}
	b, bound := s.bindings[connectorKey]
	if !bound {
		if ex, ok := s.executors[connectorKey]; ok {
			return ex, nil
		}
		return nil, fmt.Errorf("no executor for connector %q", connectorKey)
	}
	notConnected := fmt.Errorf("%s %w", b.displayName, ErrConnectorNotConnected)
	if s.connections == nil {
		return nil, notConnected
	}
	conns, err := s.connections.ListConnectors(ctx, workspaceID.String())
	if err != nil {
		return nil, fmt.Errorf("load connections: %w", err)
	}
	var conn *connDomain.Connector
	for _, c := range conns {
		if c.ProviderName == b.provider && c.Enabled && c.DeletedAt == nil && usableStates[c.State] {
			conn = c
			break
		}
	}
	if conn == nil {
		return nil, notConnected
	}
	cred, err := s.connections.GetCredential(ctx, conn.ID)
	if err != nil || cred == nil {
		return nil, notConnected
	}
	cfg, err := s.connections.GetConfiguration(ctx, conn.ID)
	if err != nil || cfg == nil {
		cfg = &connDomain.ConnectorConfiguration{ConnectorID: conn.ID}
	}
	ex := b.newExec()
	if err := ex.Initialize(ctx, cfg); err != nil {
		return nil, fmt.Errorf("%s connection is misconfigured: %w", b.displayName, err)
	}
	if err := ex.Authenticate(ctx, cred); err != nil {
		return nil, fmt.Errorf("%s connection needs to be reconnected: %w", b.displayName, err)
	}
	return ex, nil
}

// isNotConnected reports either layer's "not connected" error.
func isNotConnected(err error) bool {
	return errors.Is(err, ErrConnectorNotConnected) || errors.Is(err, providers.ErrActionNotConnected)
}
