// Package integrations connects a workspace to third-party apps through
// self-hosted Nango (ADR-015). Nango runs the OAuth/API-key flows and keeps
// the tokens; this package records which workspace owns each connection (as
// a Nango-backed row in `connectors`), lets owners and admins connect and
// disconnect, and reconciles Breno's view with Nango's.
package integrations

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	"company-brain/api/internal/connector/nango"
	"company-brain/api/internal/governance/actionpolicy"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// Connection is a workspace's connected account for one integration.
type Connection struct {
	ID           uuid.UUID  `json:"id"`
	Integration  string     `json:"integration"`
	Provider     string     `json:"provider"`
	Name         string     `json:"name"`
	State        string     `json:"state"`
	ConnectionID string     `json:"connection_id"`
	ConnectedBy  *uuid.UUID `json:"connected_by,omitempty"`
	CreatedAt    time.Time  `json:"created_at"`
	UpdatedAt    time.Time  `json:"updated_at"`
	// Sync is whether and how the connection syncs into knowledge.
	Sync *SyncInfo `json:"sync,omitempty"`

	orgID uuid.UUID
}

// Errors.
var (
	ErrForbidden          = errors.New("only workspace owners and admins can manage connections")
	ErrUnknownIntegration = errors.New("this integration isn't set up for Breno yet")
	ErrNotFound           = errors.New("connection not found")
)

// Pool is the subset of pgxpool used here.
type Pool interface {
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

// Repository stores Nango-backed connections as `connectors` rows.
type Repository struct{ pool Pool }

func NewRepository(pool Pool) *Repository { return &Repository{pool: pool} }

const cols = `id, nango_integration, provider_name, name, state::text, nango_connection_id, connected_by, created_at, updated_at`

func scan(row interface{ Scan(...any) error }) (*Connection, error) {
	var c Connection
	if err := row.Scan(&c.ID, &c.Integration, &c.Provider, &c.Name, &c.State, &c.ConnectionID, &c.ConnectedBy, &c.CreatedAt, &c.UpdatedAt); err != nil {
		return nil, err
	}
	return &c, nil
}

// List returns the workspace's Nango-backed connections (connected or not).
func (r *Repository) List(ctx context.Context, orgID uuid.UUID) ([]*Connection, error) {
	rows, err := r.pool.Query(ctx, `SELECT `+cols+` FROM connectors
		WHERE org_id = $1 AND auth_backend = 'nango' AND deleted_at IS NULL ORDER BY created_at`, orgID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []*Connection{}
	for rows.Next() {
		c, err := scan(rows)
		if err != nil {
			return nil, err
		}
		c.orgID = orgID
		out = append(out, c)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	rows.Close()
	for _, c := range out {
		if c.Sync, err = r.SyncInfo(ctx, c); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// Get returns one connection in the workspace.
func (r *Repository) Get(ctx context.Context, orgID, id uuid.UUID) (*Connection, error) {
	c, err := scan(r.pool.QueryRow(ctx, `SELECT `+cols+` FROM connectors
		WHERE org_id = $1 AND id = $2 AND auth_backend = 'nango' AND deleted_at IS NULL`, orgID, id))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	c.orgID = orgID
	return c, nil
}

// NangoRouteKey is the webhook routing key a Nango connection is recorded
// under, so Nango's auth webhook can find the workspace that owns a connection
// from the connection id alone — the delivery names the connection, never the
// tenant. It is saved by Upsert and read by NangoWebhookHandler; the two must
// agree on the spelling.
func NangoRouteKey(integration, connectionID string) string {
	return integration + "/" + connectionID
}

// Upsert records a live Nango connection for the workspace.
//
// It also records the connection's webhook route in the same statement: the
// route table is the one place a cross-tenant lookup by an opaque external key
// is legitimate (see connector_webhook_routes), and writing both together
// means a connection is never discoverable by webhook without being fully
// recorded — or the reverse.
func (r *Repository) Upsert(ctx context.Context, orgID uuid.UUID, integration, provider, name, connectionID string, by *uuid.UUID) error {
	_, err := r.pool.Exec(ctx, `
		WITH upserted AS (
			INSERT INTO connectors (org_id, name, provider_name, state, enabled, auth_backend, nango_integration, nango_connection_id, connected_by, created_by)
			VALUES ($1, $2, $3, 'Connected', TRUE, 'nango', $4, $5, $6, $6)
			ON CONFLICT (org_id, nango_integration, nango_connection_id) WHERE auth_backend = 'nango'
			DO UPDATE SET
			    -- Back to Connected only from a state that needed reconnecting:
			    -- the hourly reconcile must not reset a syncing, healthy or
			    -- failing connection (its sync backoff keys off its state).
			    state = CASE WHEN connectors.state IN ('Disconnected', 'Expired') OR connectors.deleted_at IS NOT NULL
			                 THEN 'Connected'::connector_state ELSE connectors.state END,
			    enabled = TRUE, deleted_at = NULL, provider_name = EXCLUDED.provider_name, updated_at = NOW()
			RETURNING id, org_id
		)
		INSERT INTO connector_webhook_routes (provider, route_key, connector_id, org_id)
		SELECT 'nango', $4 || '/' || $5, id, org_id FROM upserted
		ON CONFLICT (provider, route_key, connector_id) DO UPDATE SET updated_at = now()`,
		orgID, name, provider, integration, connectionID, by)
	return err
}

// MarkExpired flags a connection whose credentials Nango couldn't refresh:
// actions then report it as not connected until someone reconnects.
func (r *Repository) MarkExpired(ctx context.Context, orgID uuid.UUID, integration, connectionID string) error {
	_, err := r.pool.Exec(ctx, `UPDATE connectors SET state = 'Expired', updated_at = NOW()
		WHERE org_id = $1 AND auth_backend = 'nango' AND nango_integration = $2 AND nango_connection_id = $3`, orgID, integration, connectionID)
	return err
}

// MarkDisconnected flags a connection that no longer exists in Nango.
func (r *Repository) MarkDisconnected(ctx context.Context, orgID, id uuid.UUID) error {
	_, err := r.pool.Exec(ctx, `UPDATE connectors SET state = 'Disconnected', enabled = FALSE, updated_at = NOW()
		WHERE org_id = $1 AND id = $2 AND auth_backend = 'nango'`, orgID, id)
	return err
}

// FindUsable returns a live connection whose provider is one of providers —
// the seam actions execute through (actions.NangoConnections).
func (r *Repository) FindUsable(ctx context.Context, orgID uuid.UUID, providers []string) (connectionID, integration, provider string, ok bool, err error) {
	err = r.pool.QueryRow(ctx, `SELECT nango_connection_id, nango_integration, provider_name FROM connectors
		WHERE org_id = $1 AND auth_backend = 'nango' AND deleted_at IS NULL AND enabled
		  AND state NOT IN ('Disconnected', 'Disabled', 'Expired') AND provider_name = ANY($2)
		ORDER BY updated_at DESC LIMIT 1`, orgID, providers).Scan(&connectionID, &integration, &provider)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", "", "", false, nil
	}
	return connectionID, integration, provider, err == nil, err
}

// Nango is the part of the Nango client the service uses.
type Nango interface {
	ListIntegrations(ctx context.Context) ([]nango.Integration, error)
	CreateConnectSession(ctx context.Context, u nango.EndUser, integrations []string) (*nango.ConnectSession, error)
	CreateReconnectSession(ctx context.Context, connectionID, integration string) (*nango.ConnectSession, error)
	ListConnections(ctx context.Context, workspaceID string) ([]nango.Connection, error)
	DeleteConnection(ctx context.Context, connectionID, integration string) error
}

// Store is the repository as the service uses it.
type Store interface {
	List(ctx context.Context, orgID uuid.UUID) ([]*Connection, error)
	Get(ctx context.Context, orgID, id uuid.UUID) (*Connection, error)
	Upsert(ctx context.Context, orgID uuid.UUID, integration, provider, name, connectionID string, by *uuid.UUID) error
	MarkDisconnected(ctx context.Context, orgID, id uuid.UUID) error
	MarkExpired(ctx context.Context, orgID uuid.UUID, integration, connectionID string) error
	SetSync(ctx context.Context, orgID, id uuid.UUID, policy string, config map[string]any) error
	SyncInfo(ctx context.Context, c *Connection) (*SyncInfo, error)
	Activity(ctx context.Context, orgID, id uuid.UUID) (*Activity, error)
}

// Auditor records connect/disconnect events.
type Auditor interface {
	Write(ctx context.Context, orgID, userID uuid.UUID, act, resourceID string, details map[string]any) error
}

// Service manages a workspace's connections.
type Service struct {
	nango  Nango
	store  Store
	audit  Auditor
	syncer SyncTrigger
	items  ConnectionItems
}

// ConnectionItems settles a removed connection's synced items
// (*provenance.Store): kept as owned knowledge (detached from the source),
// or moved to the trash.
type ConnectionItems interface {
	RemoveConnection(ctx context.Context, orgID, connectionID, actorID string, keepItems bool) (int, error)
}

// SetConnectionItems lets Disconnect keep or trash the connection's items.
func (s *Service) SetConnectionItems(c ConnectionItems) { s.items = c }

func NewService(n Nango, store Store, audit Auditor) *Service {
	return &Service{nango: n, store: store, audit: audit}
}

// Configured reports whether Nango is set up.
func (s *Service) Configured() bool { return s != nil && s.nango != nil }

func canManage(role string) bool {
	return actionpolicy.IsManager(role)
}

// CatalogItem is one integration with this workspace's connections to it.
type CatalogItem struct {
	nango.Integration
	Connections []*Connection `json:"connections"`
}

// Catalog lists the integrations Breno is set up for, with this workspace's
// connections.
func (s *Service) Catalog(ctx context.Context, orgID uuid.UUID) ([]CatalogItem, error) {
	if !s.Configured() {
		return nil, nango.ErrNotConfigured
	}
	ints, err := s.nango.ListIntegrations(ctx)
	if err != nil {
		return nil, err
	}
	conns, err := s.store.List(ctx, orgID)
	if err != nil {
		return nil, err
	}
	out := make([]CatalogItem, 0, len(ints))
	for _, in := range ints {
		item := CatalogItem{Integration: in, Connections: []*Connection{}}
		for _, c := range conns {
			if c.Integration == in.UniqueKey {
				item.Connections = append(item.Connections, c)
			}
		}
		out = append(out, item)
	}
	return out, nil
}

// Connections lists the workspace's Nango-backed connections (connected or
// not) with their sync state. Works without Nango configured.
func (s *Service) Connections(ctx context.Context, orgID uuid.UUID) ([]*Connection, error) {
	if s == nil || s.store == nil {
		return []*Connection{}, nil
	}
	return s.store.List(ctx, orgID)
}

// Actor is who is asking.
type Actor struct {
	OrgID, UserID uuid.UUID
	Role, Email   string
	Name, OrgName string
}

// reconcileConcurrency bounds how many workspaces ReconcileAll reconciles
// at once.
const reconcileConcurrency = 8

// ReconcileAll reconciles every listed workspace that has Nango
// connections (the periodic check: connections removed or broken in Nango
// are reflected without anyone opening the page). Workspaces are reconciled
// concurrently (bounded), and the integration list is fetched once per pass
// instead of once per workspace.
func (s *Service) ReconcileAll(ctx context.Context, orgs []uuid.UUID) {
	if !s.Configured() {
		return
	}
	ints, err := s.nango.ListIntegrations(ctx)
	if err != nil {
		return
	}
	names := integrationNames(ints)
	sem := make(chan struct{}, reconcileConcurrency)
	var wg sync.WaitGroup
	for _, org := range orgs {
		if ctx.Err() != nil {
			break
		}
		sem <- struct{}{}
		wg.Add(1)
		go func(org uuid.UUID) {
			defer wg.Done()
			defer func() { <-sem }()
			rows, err := s.store.List(ctx, org)
			if err != nil || len(rows) == 0 {
				return
			}
			_, _ = s.reconcile(ctx, Actor{OrgID: org}, names)
		}(org)
	}
	wg.Wait()
}

func integrationNames(ints []nango.Integration) map[string]string {
	names := map[string]string{}
	for _, in := range ints {
		names[in.UniqueKey] = in.DisplayName
	}
	return names
}

// StartConnect opens a Connect UI session for one integration.
func (s *Service) StartConnect(ctx context.Context, a Actor, integration string) (*nango.ConnectSession, error) {
	if !canManage(a.Role) {
		return nil, ErrForbidden
	}
	if !s.Configured() {
		return nil, nango.ErrNotConfigured
	}
	ints, err := s.nango.ListIntegrations(ctx)
	if err != nil {
		return nil, err
	}
	known := false
	for _, in := range ints {
		known = known || in.UniqueKey == integration
	}
	if !known {
		return nil, ErrUnknownIntegration
	}
	sess, err := s.nango.CreateConnectSession(ctx, nango.EndUser{
		ID: a.UserID.String(), Email: a.Email, DisplayName: a.Name, OrgID: a.OrgID.String(), OrgName: a.OrgName,
	}, []string{integration})
	if err != nil {
		return nil, err
	}
	s.write(ctx, a, "integration.connect_started", integration, map[string]any{"integration": integration})
	return sess, nil
}

// ErrReconnectUnavailable: the connection no longer exists in Nango, so
// there is nothing to re-authorize — it has to be connected again.
var ErrReconnectUnavailable = errors.New("this connection was removed from the connection service — connect the app again from Browse")

// ReconnectSession is a Connect UI session that re-authorizes one existing
// connection.
type ReconnectSession struct {
	*nango.ConnectSession
	ConnectionID uuid.UUID `json:"connection_id"`
}

// Reconnect opens a Connect UI session that re-authorizes an existing
// connection in place (expired or revoked sign-ins). Nango keeps the
// connection id, so the Reconcile that follows updates the same Breno row:
// its sync settings, history and the items attributed to whoever connected
// it are kept — no duplicate row is created.
func (s *Service) Reconnect(ctx context.Context, a Actor, id uuid.UUID) (*ReconnectSession, error) {
	if !canManage(a.Role) {
		return nil, ErrForbidden
	}
	if !s.Configured() {
		return nil, nango.ErrNotConfigured
	}
	c, err := s.store.Get(ctx, a.OrgID, id)
	if err != nil {
		return nil, err
	}
	if c.State == "Disconnected" {
		return nil, ErrReconnectUnavailable
	}
	sess, err := s.nango.CreateReconnectSession(ctx, c.ConnectionID, c.Integration)
	var apiErr *nango.APIError
	if errors.As(err, &apiErr) && apiErr.Status == 404 {
		return nil, ErrReconnectUnavailable
	}
	if err != nil {
		return nil, err
	}
	s.write(ctx, a, "integration.reconnect_started", id.String(), map[string]any{"integration": c.Integration, "provider": c.Provider})
	return &ReconnectSession{ConnectSession: sess, ConnectionID: id}, nil
}

// Activity is a connection's recent sync history (any member may read it).
func (s *Service) Activity(ctx context.Context, a Actor, id uuid.UUID) (*Activity, error) {
	if _, err := s.store.Get(ctx, a.OrgID, id); err != nil {
		return nil, err
	}
	return s.store.Activity(ctx, a.OrgID, id)
}

// Reconcile makes Breno's rows match Nango's connections for the workspace:
// new ones are recorded (attributed to whoever connected them), vanished
// ones are marked disconnected. Idempotent.
func (s *Service) Reconcile(ctx context.Context, a Actor) ([]*Connection, error) {
	if !s.Configured() {
		return nil, nango.ErrNotConfigured
	}
	ints, err := s.nango.ListIntegrations(ctx)
	if err != nil {
		return nil, err
	}
	return s.reconcile(ctx, a, integrationNames(ints))
}

// reconcile is Reconcile with the integration display names already known.
func (s *Service) reconcile(ctx context.Context, a Actor, names map[string]string) ([]*Connection, error) {
	live, err := s.nango.ListConnections(ctx, a.OrgID.String())
	if err != nil {
		return nil, err
	}
	seen := map[string]bool{}
	for _, c := range live {
		var by *uuid.UUID
		if c.EndUser != nil {
			if id, err := uuid.Parse(c.EndUser.ID); err == nil {
				by = &id
			}
		}
		name := names[c.ProviderConfigKey]
		if name == "" {
			name = c.ProviderConfigKey
		}
		if err := s.store.Upsert(ctx, a.OrgID, c.ProviderConfigKey, c.Provider, name, c.ID, by); err != nil {
			return nil, fmt.Errorf("record connection: %w", err)
		}
		if len(c.Errors) > 0 {
			// Nango records a failed token refresh as a connection error.
			if err := s.store.MarkExpired(ctx, a.OrgID, c.ProviderConfigKey, c.ID); err != nil {
				return nil, err
			}
		}
		seen[c.ProviderConfigKey+"/"+c.ID] = true
	}
	rows, err := s.store.List(ctx, a.OrgID)
	if err != nil {
		return nil, err
	}
	for _, r := range rows {
		if !seen[r.Integration+"/"+r.ConnectionID] && r.State != "Disconnected" {
			if err := s.store.MarkDisconnected(ctx, a.OrgID, r.ID); err != nil {
				return nil, err
			}
			r.State = "Disconnected"
		}
	}
	return s.store.List(ctx, a.OrgID)
}

// Disconnect removes a connection in Nango (revoking its stored tokens) and
// marks it disconnected, keeping the items it synced.
func (s *Service) Disconnect(ctx context.Context, a Actor, id uuid.UUID) error {
	_, err := s.DisconnectWithItems(ctx, a, id, true)
	return err
}

// DisconnectWithItems is Disconnect with the person's choice for the items
// the connection synced: keepItems leaves them as owned knowledge ("your
// knowledge stays with you"; they stop syncing), otherwise they move to the
// trash, restorable for 30 days. Returns how many items were kept/trashed.
func (s *Service) DisconnectWithItems(ctx context.Context, a Actor, id uuid.UUID, keepItems bool) (int, error) {
	if !canManage(a.Role) {
		return 0, ErrForbidden
	}
	if err := s.disconnect(ctx, a, id); err != nil {
		return 0, err
	}
	n := 0
	if s.items != nil {
		var err error
		if n, err = s.items.RemoveConnection(ctx, a.OrgID.String(), id.String(), a.UserID.String(), keepItems); err != nil {
			return 0, err
		}
	}
	s.write(ctx, a, "integration.items_settled", id.String(), map[string]any{"keep_items": keepItems, "items": n})
	return n, nil
}

// disconnect revokes the connection in Nango and marks it disconnected.
func (s *Service) disconnect(ctx context.Context, a Actor, id uuid.UUID) error {
	c, err := s.store.Get(ctx, a.OrgID, id)
	if err != nil {
		return err
	}
	if s.Configured() {
		var apiErr *nango.APIError
		if err := s.nango.DeleteConnection(ctx, c.ConnectionID, c.Integration); err != nil && !(errors.As(err, &apiErr) && apiErr.Status == 404) {
			return err
		}
	}
	if err := s.store.MarkDisconnected(ctx, a.OrgID, id); err != nil {
		return err
	}
	s.write(ctx, a, "integration.disconnected", id.String(), map[string]any{"integration": c.Integration, "provider": c.Provider})
	return nil
}

func (s *Service) write(ctx context.Context, a Actor, act, resource string, details map[string]any) {
	if s.audit != nil {
		_ = s.audit.Write(ctx, a.OrgID, a.UserID, act, resource, details)
	}
}

// BearerSource is the Nango client as TokenSource uses it.
type BearerSource interface {
	BearerToken(ctx context.Context, connectionID, integration string) (string, error)
}

// TokenSource resolves one of a workspace's connections to a bearer token
// for a single request — how remote MCP servers are signed in to through
// Nango (mcpgateway.Tokens). Only the workspace's own, live connections
// resolve.
type TokenSource struct {
	store Store
	nango BearerSource
}

func NewTokenSource(store Store, nango BearerSource) *TokenSource {
	return &TokenSource{store: store, nango: nango}
}

// ErrConnectionUnusable: the connection was disconnected.
var ErrConnectionUnusable = errors.New("that connection is disconnected — reconnect it under Integrations")

func (t *TokenSource) Token(ctx context.Context, orgID, connectorID uuid.UUID) (string, error) {
	if t == nil || t.nango == nil {
		return "", nango.ErrNotConfigured
	}
	c, err := t.store.Get(ctx, orgID, connectorID)
	if err != nil {
		return "", err
	}
	if c.State == "Disconnected" {
		return "", ErrConnectionUnusable
	}
	return t.nango.BearerToken(ctx, c.ConnectionID, c.Integration)
}
