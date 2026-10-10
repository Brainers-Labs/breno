package application

import (
	"context"
	"log/slog"
	"strings"
	"testing"
	"time"

	"company-brain/api/internal/connector/domain"
	"github.com/google/uuid"
)

// fakeEngineRepo is a minimal in-memory domain.ConnectorRepository, enough
// to drive runSync end to end and observe what it persisted.
type fakeEngineRepo struct {
	domain.ConnectorRepository
	savedCreds []*domain.ConnectorCredential
}

func (f *fakeEngineRepo) GetCheckpoint(context.Context, string, string) (*domain.SyncCheckpoint, error) {
	return nil, errEngineTest
}
func (f *fakeEngineRepo) SaveCheckpoint(context.Context, *domain.SyncCheckpoint) error { return nil }
func (f *fakeEngineRepo) CreateSyncJob(context.Context, *domain.SyncJob) error         { return nil }
func (f *fakeEngineRepo) UpdateSyncJob(context.Context, *domain.SyncJob) error         { return nil }
func (f *fakeEngineRepo) UpdateConnectorState(context.Context, string, domain.ConnectorState) error {
	return nil
}
func (f *fakeEngineRepo) SaveHealth(context.Context, *domain.ConnectorHealth) error { return nil }
func (f *fakeEngineRepo) AppendSyncLog(context.Context, *domain.SyncLog) error      { return nil }
func (f *fakeEngineRepo) SaveCredential(_ context.Context, c *domain.ConnectorCredential) error {
	f.savedCreds = append(f.savedCreds, c)
	return nil
}

var errEngineTest = &engineTestErr{}

type engineTestErr struct{}

func (*engineTestErr) Error() string { return "not found" }

// expiringOnceProvider fails its first SyncDocuments call with
// ErrCredentialExpired, then succeeds — simulating an OAuth access token
// that was expired at the start of this run and refreshed mid-run.
type expiringOnceProvider struct {
	baseNoopProvider
	failedOnce     bool
	refreshCalled  bool
	authCallCount  int
	lastAuthedCred *domain.ConnectorCredential
}

func (p *expiringOnceProvider) Manifest() domain.ConnectorManifest {
	return domain.ConnectorManifest{ProviderName: "expiring-test", Implemented: true}
}
func (p *expiringOnceProvider) Capabilities() domain.ConnectorCapabilities {
	return domain.ConnectorCapabilities{IngestKinds: []string{"documents"}}
}
func (p *expiringOnceProvider) Initialize(context.Context, *domain.ConnectorConfiguration) error {
	return nil
}
func (p *expiringOnceProvider) Authenticate(_ context.Context, cred *domain.ConnectorCredential) error {
	p.authCallCount++
	p.lastAuthedCred = cred
	return nil
}
func (p *expiringOnceProvider) SyncDocuments(context.Context, *domain.SyncCheckpoint) (*domain.SyncResult, error) {
	if !p.failedOnce {
		p.failedOnce = true
		return nil, domain.ErrCredentialExpired
	}
	return &domain.SyncResult{ObjectType: "documents", ItemsTotal: 1}, nil
}
func (p *expiringOnceProvider) RefreshCredentials(_ context.Context, cred *domain.ConnectorCredential) (*domain.ConnectorCredential, error) {
	p.refreshCalled = true
	refreshed := *cred
	refreshed.EncryptedPayload = []byte(`{"token":"refreshed-token"}`)
	return &refreshed, nil
}

// baseNoopProvider satisfies the rest of domain.ConnectorProvider with
// harmless no-ops, so expiringOnceProvider only needs to override what
// this test actually exercises.
type baseNoopProvider struct{ domain.ConnectorProvider }

func (baseNoopProvider) Validate(context.Context) error { return nil }
func (baseNoopProvider) SyncMessages(_ context.Context, cp *domain.SyncCheckpoint) (*domain.SyncResult, error) {
	return &domain.SyncResult{ObjectType: "messages"}, nil
}
func (baseNoopProvider) SyncUsers(_ context.Context, cp *domain.SyncCheckpoint) (*domain.SyncResult, error) {
	return &domain.SyncResult{ObjectType: "users"}, nil
}
func (baseNoopProvider) SyncChannels(_ context.Context, cp *domain.SyncCheckpoint) (*domain.SyncResult, error) {
	return &domain.SyncResult{ObjectType: "channels"}, nil
}
func (baseNoopProvider) SyncRepositories(_ context.Context, cp *domain.SyncCheckpoint) (*domain.SyncResult, error) {
	return &domain.SyncResult{ObjectType: "repositories"}, nil
}
func (baseNoopProvider) SyncIssues(_ context.Context, cp *domain.SyncCheckpoint) (*domain.SyncResult, error) {
	return &domain.SyncResult{ObjectType: "issues"}, nil
}
func (baseNoopProvider) SyncAttachments(_ context.Context, cp *domain.SyncCheckpoint) (*domain.SyncResult, error) {
	return &domain.SyncResult{ObjectType: "attachments"}, nil
}
func (baseNoopProvider) SyncComments(_ context.Context, cp *domain.SyncCheckpoint) (*domain.SyncResult, error) {
	return &domain.SyncResult{ObjectType: "comments"}, nil
}

// The core regression this locks in: a sync that hits an expired OAuth
// credential mid-run refreshes exactly once, persists the refreshed
// credential, re-authenticates the provider with it, and retries the
// failed sync successfully — rather than failing the whole job or
// burning the exponential-backoff retry budget on a request that could
// never succeed until the token was refreshed.
func TestSyncEngine_RunSync_RefreshesExpiredCredentialAndRetries(t *testing.T) {
	repo := &fakeEngineRepo{}
	provider := &expiringOnceProvider{}
	registry := NewConnectorRegistry()
	registry.Register(provider)

	engine := NewSyncEngine(registry, repo, NewEventBus(), slog.Default())

	connector := &domain.Connector{ID: "conn-1", OrgID: "org-1", ProviderName: "expiring-test"}
	cred := &domain.ConnectorCredential{ConnectorID: "conn-1", EncryptedPayload: []byte(`{"token":"stale-token"}`)}
	cfg := &domain.ConnectorConfiguration{ConnectorID: "conn-1"}
	job := &domain.SyncJob{ID: uuid.NewString(), ConnectorID: "conn-1", OrgID: "org-1", CreatedAt: time.Now()}

	engine.runSync(context.Background(), job, connector, provider, cred, cfg, nil)

	if !provider.refreshCalled {
		t.Error("expected RefreshCredentials to be called after an ErrCredentialExpired failure")
	}
	if len(repo.savedCreds) != 1 {
		t.Fatalf("expected exactly 1 refreshed credential to be persisted, got %d", len(repo.savedCreds))
	}
	if string(repo.savedCreds[0].EncryptedPayload) != `{"token":"refreshed-token"}` {
		t.Errorf("persisted credential = %s, want the refreshed payload", repo.savedCreds[0].EncryptedPayload)
	}
	if provider.authCallCount != 2 {
		t.Errorf("expected Authenticate to be called twice (initial + post-refresh), got %d", provider.authCallCount)
	}
	if job.ItemsFailed != 0 {
		t.Errorf("expected the retried sync to succeed (ItemsFailed=0), got %d", job.ItemsFailed)
	}
	if job.State != domain.SyncJobCompleted {
		t.Errorf("expected the job to complete after the successful retry, got state %q", job.State)
	}
}

type panickingProvider struct{ expiringOnceProvider }

func (p *panickingProvider) SyncDocuments(context.Context, *domain.SyncCheckpoint) (*domain.SyncResult, error) {
	panic("provider bug")
}

// A panicking provider fails its job instead of crashing the process.
func TestRunSyncRecoversFromProviderPanic(t *testing.T) {
	engine := NewSyncEngine(NewConnectorRegistry(), &fakeEngineRepo{}, NewEventBus(), slog.Default())
	job := &domain.SyncJob{ID: uuid.NewString(), ConnectorID: "conn-p", OrgID: "org-1", CreatedAt: time.Now()}
	engine.runSync(context.Background(), job, &domain.Connector{ID: "conn-p", OrgID: "org-1", ProviderName: "buggy"},
		&panickingProvider{}, &domain.ConnectorCredential{ConnectorID: "conn-p", EncryptedPayload: []byte(`{"token":"t"}`)},
		&domain.ConnectorConfiguration{ConnectorID: "conn-p"}, nil)
	if job.State != domain.SyncJobFailed || job.ErrorMessage == nil || !strings.Contains(*job.ErrorMessage, "internal error") {
		t.Fatalf("job %+v", job)
	}
}
