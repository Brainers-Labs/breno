package interfaces

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"company-brain/api/internal/connector/application"
	"company-brain/api/internal/connector/domain"
	"company-brain/api/internal/shared/types"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

func withIdentity(r *http.Request, orgID string) *http.Request {
	orgUUID, _ := uuid.Parse(orgID)
	reqCtx := &types.RequestContext{Identity: &types.Identity{OrganizationID: orgUUID, UserID: uuid.New()}}
	return r.WithContext(types.ToContext(r.Context(), reqCtx))
}

func withURLParam(r *http.Request, key, value string) *http.Request {
	rctx := chi.NewRouteContext()
	rctx.URLParams.Add(key, value)
	return r.WithContext(context.WithValue(r.Context(), chi.RouteCtxKey, rctx))
}

// fakeConnectorRepo is a minimal in-memory domain.ConnectorRepository — just
// enough to exercise the org-ownership fix below. Methods this test suite
// doesn't exercise return zero values rather than panicking, matching the
// interfaces/http package's existing fake-repository convention.
type fakeConnectorRepo struct {
	connectors       map[string]*domain.Connector // id -> connector
	deleted          map[string]bool
	credDeleted      map[string]bool
	savedCredentials []*domain.ConnectorCredential
}

func newFakeConnectorRepo() *fakeConnectorRepo {
	return &fakeConnectorRepo{
		connectors:  map[string]*domain.Connector{},
		deleted:     map[string]bool{},
		credDeleted: map[string]bool{},
	}
}

func (f *fakeConnectorRepo) CreateConnector(_ context.Context, c *domain.Connector) error {
	f.connectors[c.ID] = c
	return nil
}
func (f *fakeConnectorRepo) GetConnector(_ context.Context, orgID, connectorID string) (*domain.Connector, error) {
	c, ok := f.connectors[connectorID]
	if !ok || c.OrgID != orgID {
		return nil, errNotFoundConn
	}
	return c, nil
}
func (f *fakeConnectorRepo) ListConnectors(_ context.Context, orgID string) ([]*domain.Connector, error) {
	var out []*domain.Connector
	for _, c := range f.connectors {
		if c.OrgID == orgID {
			out = append(out, c)
		}
	}
	return out, nil
}
func (f *fakeConnectorRepo) UpdateConnector(_ context.Context, c *domain.Connector) error {
	f.connectors[c.ID] = c
	return nil
}
func (f *fakeConnectorRepo) UpdateConnectorState(_ context.Context, connectorID string, state domain.ConnectorState) error {
	if c, ok := f.connectors[connectorID]; ok {
		c.State = state
	}
	return nil
}
func (f *fakeConnectorRepo) DeleteConnector(_ context.Context, connectorID string) error {
	f.deleted[connectorID] = true
	delete(f.connectors, connectorID)
	return nil
}
func (f *fakeConnectorRepo) SaveCredential(_ context.Context, c *domain.ConnectorCredential) error {
	f.savedCredentials = append(f.savedCredentials, c)
	return nil
}
func (f *fakeConnectorRepo) GetCredential(context.Context, string) (*domain.ConnectorCredential, error) {
	return nil, errNotFoundConn
}
func (f *fakeConnectorRepo) DeleteCredential(_ context.Context, connectorID string) error {
	f.credDeleted[connectorID] = true
	return nil
}
func (f *fakeConnectorRepo) SaveConfiguration(context.Context, *domain.ConnectorConfiguration) error {
	return nil
}
func (f *fakeConnectorRepo) GetConfiguration(context.Context, string) (*domain.ConnectorConfiguration, error) {
	return nil, errNotFoundConn
}
func (f *fakeConnectorRepo) GetCheckpoint(context.Context, string, string) (*domain.SyncCheckpoint, error) {
	return nil, errNotFoundConn
}
func (f *fakeConnectorRepo) SaveCheckpoint(context.Context, *domain.SyncCheckpoint) error { return nil }
func (f *fakeConnectorRepo) CreateSyncJob(context.Context, *domain.SyncJob) error         { return nil }
func (f *fakeConnectorRepo) UpdateSyncJob(context.Context, *domain.SyncJob) error         { return nil }
func (f *fakeConnectorRepo) GetSyncJob(context.Context, string) (*domain.SyncJob, error) {
	return nil, errNotFoundConn
}
func (f *fakeConnectorRepo) ListSyncJobs(context.Context, string, int) ([]*domain.SyncJob, error) {
	return nil, nil
}
func (f *fakeConnectorRepo) AppendSyncLog(context.Context, *domain.SyncLog) error { return nil }
func (f *fakeConnectorRepo) ListSyncLogs(context.Context, string, int) ([]*domain.SyncLog, error) {
	return nil, nil
}
func (f *fakeConnectorRepo) SaveWebhookEvent(context.Context, *domain.WebhookEvent) error { return nil }
func (f *fakeConnectorRepo) GetWebhookEvent(context.Context, string) (*domain.WebhookEvent, error) {
	return nil, errNotFoundConn
}
func (f *fakeConnectorRepo) MarkWebhookProcessed(context.Context, string) error        { return nil }
func (f *fakeConnectorRepo) SaveHealth(context.Context, *domain.ConnectorHealth) error { return nil }
func (f *fakeConnectorRepo) GetHealth(context.Context, string) (*domain.ConnectorHealth, error) {
	return &domain.ConnectorHealth{}, nil
}
func (f *fakeConnectorRepo) SaveMetrics(context.Context, *domain.ConnectorMetrics) error { return nil }
func (f *fakeConnectorRepo) GetMetrics(context.Context, string) (*domain.ConnectorMetrics, error) {
	return &domain.ConnectorMetrics{}, nil
}

var errNotFoundConn = &connNotFoundErr{}

type connNotFoundErr struct{}

func (*connNotFoundErr) Error() string { return "not found" }

func newTestConnectorHandler(repo *fakeConnectorRepo) *ConnectorHandler {
	return NewConnectorHandler(repo, nil, application.NewConnectorRegistry(), nil, nil)
}

// The regression this whole file exists to lock in: DeleteConnector,
// Disconnect, GetLogs, GetHealth, GetMetrics, and GetJobs took a bare
// connector_id with no org check at all, and the repository methods they
// call aren't org-scoped by themselves (confirmed against the actual SQL —
// e.g. "UPDATE connectors SET deleted_at=$1 WHERE id=$2", no org_id filter).
// Any authenticated user of ANY org could delete, disconnect, or read
// another org's connector data by guessing/knowing its UUID.

func setupCrossTenantConnector(repo *fakeConnectorRepo) (victimOrg, attackerOrg, connectorID string) {
	victimOrg = uuid.New().String()
	attackerOrg = uuid.New().String()
	connectorID = uuid.New().String()
	repo.connectors[connectorID] = &domain.Connector{ID: connectorID, OrgID: victimOrg, Name: "victim's connector"}
	return
}

func TestConnectorHandler_DeleteConnector_CrossTenantIs404NotDeleted(t *testing.T) {
	repo := newFakeConnectorRepo()
	_, attackerOrg, connectorID := setupCrossTenantConnector(repo)
	h := newTestConnectorHandler(repo)

	req := withIdentity(withURLParam(httptest.NewRequest(http.MethodDelete, "/api/v1/connectors/x", nil), "id", connectorID), attackerOrg)
	rec := httptest.NewRecorder()
	h.DeleteConnector(rec, req)

	if rec.Code != http.StatusNotFound {
		t.Errorf("expected 404 for another org's connector, got %d", rec.Code)
	}
	if repo.deleted[connectorID] {
		t.Error("the victim org's connector must not have been deleted by a cross-tenant request")
	}
	if _, stillThere := repo.connectors[connectorID]; !stillThere {
		t.Error("connector should still exist")
	}
}

func TestConnectorHandler_Disconnect_CrossTenantIs404NotDisconnected(t *testing.T) {
	repo := newFakeConnectorRepo()
	_, attackerOrg, connectorID := setupCrossTenantConnector(repo)
	h := newTestConnectorHandler(repo)

	req := withIdentity(withURLParam(httptest.NewRequest(http.MethodPost, "/api/v1/connectors/x/disconnect", nil), "id", connectorID), attackerOrg)
	rec := httptest.NewRecorder()
	h.Disconnect(rec, req)

	if rec.Code != http.StatusNotFound {
		t.Errorf("expected 404 for another org's connector, got %d", rec.Code)
	}
	if repo.credDeleted[connectorID] {
		t.Error("the victim org's credential must not have been deleted by a cross-tenant request")
	}
}

func TestConnectorHandler_GetLogs_CrossTenantIs404(t *testing.T) {
	repo := newFakeConnectorRepo()
	_, attackerOrg, connectorID := setupCrossTenantConnector(repo)
	h := newTestConnectorHandler(repo)

	req := withIdentity(withURLParam(httptest.NewRequest(http.MethodGet, "/api/v1/connectors/x/logs", nil), "id", connectorID), attackerOrg)
	rec := httptest.NewRecorder()
	h.GetLogs(rec, req)

	if rec.Code != http.StatusNotFound {
		t.Errorf("expected 404 for another org's connector, got %d", rec.Code)
	}
}

func TestConnectorHandler_GetHealth_CrossTenantIs404(t *testing.T) {
	repo := newFakeConnectorRepo()
	_, attackerOrg, connectorID := setupCrossTenantConnector(repo)
	h := newTestConnectorHandler(repo)

	req := withIdentity(withURLParam(httptest.NewRequest(http.MethodGet, "/api/v1/connectors/x/health", nil), "id", connectorID), attackerOrg)
	rec := httptest.NewRecorder()
	h.GetHealth(rec, req)

	if rec.Code != http.StatusNotFound {
		t.Errorf("expected 404 for another org's connector, got %d", rec.Code)
	}
}

func TestConnectorHandler_GetMetrics_CrossTenantIs404(t *testing.T) {
	repo := newFakeConnectorRepo()
	_, attackerOrg, connectorID := setupCrossTenantConnector(repo)
	h := newTestConnectorHandler(repo)

	req := withIdentity(withURLParam(httptest.NewRequest(http.MethodGet, "/api/v1/connectors/x/metrics", nil), "id", connectorID), attackerOrg)
	rec := httptest.NewRecorder()
	h.GetMetrics(rec, req)

	if rec.Code != http.StatusNotFound {
		t.Errorf("expected 404 for another org's connector, got %d", rec.Code)
	}
}

func TestConnectorHandler_GetJobs_CrossTenantIs404(t *testing.T) {
	repo := newFakeConnectorRepo()
	_, attackerOrg, connectorID := setupCrossTenantConnector(repo)
	h := newTestConnectorHandler(repo)

	req := withIdentity(withURLParam(httptest.NewRequest(http.MethodGet, "/api/v1/connectors/x/jobs", nil), "id", connectorID), attackerOrg)
	rec := httptest.NewRecorder()
	h.GetJobs(rec, req)

	if rec.Code != http.StatusNotFound {
		t.Errorf("expected 404 for another org's connector, got %d", rec.Code)
	}
}

// And the same-org path must keep working after the fix.
func TestConnectorHandler_DeleteConnector_SameOrgSucceeds(t *testing.T) {
	repo := newFakeConnectorRepo()
	orgID := uuid.New().String()
	connectorID := uuid.New().String()
	repo.connectors[connectorID] = &domain.Connector{ID: connectorID, OrgID: orgID}
	h := newTestConnectorHandler(repo)

	req := withIdentity(withURLParam(httptest.NewRequest(http.MethodDelete, "/api/v1/connectors/x", nil), "id", connectorID), orgID)
	rec := httptest.NewRecorder()
	h.DeleteConnector(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 for the connector's own org, got %d: %s", rec.Code, rec.Body.String())
	}
	if !repo.deleted[connectorID] {
		t.Error("expected the connector to actually be deleted for its own org")
	}
}

func TestConnectorHandler_ListConnectors_RequiresIdentity(t *testing.T) {
	h := newTestConnectorHandler(newFakeConnectorRepo())
	req := httptest.NewRequest(http.MethodGet, "/api/v1/connectors", nil)
	rec := httptest.NewRecorder()

	h.ListConnectors(rec, req)

	if rec.Code != http.StatusUnauthorized {
		t.Errorf("expected 401 without identity, got %d", rec.Code)
	}
}

func TestConnectorHandler_CreateConnector_UnknownProvider(t *testing.T) {
	h := newTestConnectorHandler(newFakeConnectorRepo())
	req := httptest.NewRequest(http.MethodPost, "/api/v1/connectors", strings.NewReader(`{"provider_name":"totally-not-real"}`))
	rec := httptest.NewRecorder()

	h.CreateConnector(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Errorf("expected 400 for an unregistered provider, got %d", rec.Code)
	}
}
