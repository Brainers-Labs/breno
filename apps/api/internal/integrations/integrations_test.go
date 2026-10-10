package integrations

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"company-brain/api/internal/connector/nango"

	"github.com/google/uuid"
)

// Both doubles are shared across the goroutines ReconcileAll starts — one per
// workspace (integrations.go:309) — so both lock. The real store is a database
// and the real Nango client is an HTTP client, both safe under that fan-out; a
// double that is not safe would report a race that exists only in the test.
type fakeNango struct {
	mu           sync.Mutex
	integrations []nango.Integration
	live         map[string][]nango.Connection // by workspace
	sessions     []nango.EndUser
	deleted      []string
	reconnects   []string // connection ids re-authorized
}

func (f *fakeNango) CreateReconnectSession(_ context.Context, connectionID, integration string) (*nango.ConnectSession, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.reconnects = append(f.reconnects, integration+"/"+connectionID)
	return &nango.ConnectSession{Token: "rtok", ConnectLink: "http://connect?reconnect", ExpiresAt: time.Now().Add(30 * time.Minute)}, nil
}

func (f *fakeNango) ListIntegrations(context.Context) ([]nango.Integration, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.integrations, nil
}
func (f *fakeNango) CreateConnectSession(_ context.Context, u nango.EndUser, _ []string) (*nango.ConnectSession, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.sessions = append(f.sessions, u)
	return &nango.ConnectSession{Token: "tok", ConnectLink: "http://connect", ExpiresAt: time.Now().Add(30 * time.Minute)}, nil
}
func (f *fakeNango) ListConnections(_ context.Context, ws string) ([]nango.Connection, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.live[ws], nil
}
func (f *fakeNango) DeleteConnection(_ context.Context, id, _ string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.deleted = append(f.deleted, id)
	return &nango.APIError{Status: 404} // already gone upstream: still fine
}

type memStore struct {
	mu   sync.Mutex
	rows map[uuid.UUID]*Connection
}

func (m *memStore) List(_ context.Context, org uuid.UUID) ([]*Connection, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []*Connection
	for _, r := range m.rows {
		c := *r
		out = append(out, &c)
	}
	return out, nil
}
func (m *memStore) Get(_ context.Context, _, id uuid.UUID) (*Connection, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if r, ok := m.rows[id]; ok {
		c := *r
		return &c, nil
	}
	return nil, ErrNotFound
}
func (m *memStore) Upsert(_ context.Context, _ uuid.UUID, integration, provider, name, connID string, by *uuid.UUID) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, r := range m.rows {
		if r.Integration == integration && r.ConnectionID == connID {
			r.State = "Connected"
			return nil
		}
	}
	id := uuid.New()
	m.rows[id] = &Connection{ID: id, Integration: integration, Provider: provider, Name: name, State: "Connected", ConnectionID: connID, ConnectedBy: by}
	return nil
}
func (m *memStore) MarkExpired(_ context.Context, _ uuid.UUID, integration, connID string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, r := range m.rows {
		if r.Integration == integration && r.ConnectionID == connID {
			r.State = "Expired"
		}
	}
	return nil
}
func (m *memStore) MarkDisconnected(_ context.Context, _, id uuid.UUID) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.rows[id].State = "Disconnected"
	return nil
}

func (m *memStore) SetSync(_ context.Context, _, id uuid.UUID, policy string, cfg map[string]any) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	r, ok := m.rows[id]
	if !ok {
		return ErrNotFound
	}
	r.Sync = &SyncInfo{Policy: policy, Config: cfg}
	return nil
}
func (m *memStore) SyncInfo(_ context.Context, c *Connection) (*SyncInfo, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if r, ok := m.rows[c.ID]; ok && r.Sync != nil {
		return r.Sync, nil
	}
	return &SyncInfo{Policy: "ManualOnly"}, nil
}

func (m *memStore) Activity(_ context.Context, _, id uuid.UUID) (*Activity, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if r, ok := m.rows[id]; ok {
		return &Activity{State: r.State, Jobs: []SyncJob{}, Logs: []SyncLogLine{}}, nil
	}
	return nil, ErrNotFound
}

func setup() (*Service, *fakeNango, *memStore, Actor) {
	ws, user := uuid.New(), uuid.New()
	f := &fakeNango{
		integrations: []nango.Integration{{UniqueKey: "slack", Provider: "slack", DisplayName: "Slack"}, {UniqueKey: "github-pat", Provider: "github-pat", DisplayName: "GitHub"}},
		live: map[string][]nango.Connection{ws.String(): {{
			ID: "c1", ProviderConfigKey: "slack", Provider: "slack",
			EndUser: &struct {
				ID           string `json:"id"`
				Email        string `json:"email"`
				Organization *struct {
					ID string `json:"id"`
				} `json:"organization"`
			}{ID: user.String()},
		}}},
	}
	st := &memStore{rows: map[uuid.UUID]*Connection{}}
	return NewService(f, st, nil), f, st, Actor{OrgID: ws, UserID: user, Role: "owner", Email: "maya@example.com"}
}

func TestOnlyAdminsConnect(t *testing.T) {
	svc, f, _, a := setup()
	a.Role = "member"
	if _, err := svc.StartConnect(context.Background(), a, "slack"); !errors.Is(err, ErrForbidden) {
		t.Fatalf("member connect err = %v", err)
	}
	a.Role = "admin"
	if _, err := svc.StartConnect(context.Background(), a, "salesforce"); !errors.Is(err, ErrUnknownIntegration) {
		t.Fatalf("unknown integration err = %v", err)
	}
	s, err := svc.StartConnect(context.Background(), a, "slack")
	if err != nil || s.Token == "" || f.sessions[0].OrgID != a.OrgID.String() || f.sessions[0].ID != a.UserID.String() {
		t.Fatalf("session %+v %v %+v", s, err, f.sessions)
	}
}

func TestReconcileRecordsAndRetires(t *testing.T) {
	svc, f, st, a := setup()
	conns, err := svc.Reconcile(context.Background(), a)
	if err != nil || len(conns) != 1 || conns[0].Name != "Slack" || conns[0].ConnectedBy == nil || *conns[0].ConnectedBy != a.UserID {
		t.Fatalf("reconcile %+v %v", conns, err)
	}
	if again, _ := svc.Reconcile(context.Background(), a); len(again) != 1 {
		t.Fatal("reconcile must be idempotent")
	}
	f.live[a.OrgID.String()] = nil // removed in Nango
	conns, _ = svc.Reconcile(context.Background(), a)
	if conns[0].State != "Disconnected" {
		t.Fatalf("vanished connection should be disconnected: %+v", conns[0])
	}
	cat, _ := svc.Catalog(context.Background(), a.OrgID)
	if len(cat) != 2 || len(cat[0].Connections) != 1 || len(cat[1].Connections) != 0 {
		t.Fatalf("catalog %+v", cat)
	}
	_ = st
}

func TestDisconnect(t *testing.T) {
	svc, f, st, a := setup()
	conns, _ := svc.Reconcile(context.Background(), a)
	a.Role = "member"
	if err := svc.Disconnect(context.Background(), a, conns[0].ID); !errors.Is(err, ErrForbidden) {
		t.Fatalf("member disconnect err = %v", err)
	}
	a.Role = "owner"
	if err := svc.Disconnect(context.Background(), a, conns[0].ID); err != nil {
		t.Fatalf("disconnect: %v", err)
	}
	if f.deleted[0] != "c1" || st.rows[conns[0].ID].State != "Disconnected" {
		t.Fatal("disconnect must delete in Nango and mark the row")
	}
	if err := svc.Disconnect(context.Background(), a, uuid.New()); !errors.Is(err, ErrNotFound) {
		t.Fatalf("unknown id err = %v", err)
	}
}

func TestNotConfigured(t *testing.T) {
	svc := NewService(nil, &memStore{rows: map[uuid.UUID]*Connection{}}, nil)
	if _, err := svc.Catalog(context.Background(), uuid.New()); !errors.Is(err, nango.ErrNotConfigured) {
		t.Fatalf("err = %v", err)
	}
}

// A connection whose token Nango couldn't refresh is marked expired, and
// recovers once Nango reports it healthy again.
func TestReconcileMarksBrokenConnectionsExpired(t *testing.T) {
	svc, f, _, a := setup()
	c := &f.live[a.OrgID.String()][0]
	c.Errors = []any{map[string]any{"type": "auth"}}
	conns, _ := svc.Reconcile(context.Background(), a)
	if conns[0].State != "Expired" {
		t.Fatalf("state %s", conns[0].State)
	}
	c.Errors = nil
	conns, _ = svc.Reconcile(context.Background(), a)
	if conns[0].State != "Connected" {
		t.Fatalf("recovered state %s", conns[0].State)
	}
	svc.ReconcileAll(context.Background(), []uuid.UUID{uuid.New(), a.OrgID}) // an empty workspace is skipped
}
