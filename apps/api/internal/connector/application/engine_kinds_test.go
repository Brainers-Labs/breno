package application

import (
	"context"
	"io"
	"log/slog"
	"testing"
	"time"

	"company-brain/api/internal/connector/domain"
	"github.com/google/uuid"
)

// issuesOnlyProvider ingests issues; its SyncDocuments is not implemented
// (the Asana/ClickUp/Zendesk/GitLab/Linear/Jira shape).
type issuesOnlyProvider struct {
	baseNoopProvider
	docsCalls, issueCalls int
}

func (p *issuesOnlyProvider) Manifest() domain.ConnectorManifest {
	return domain.ConnectorManifest{ProviderName: "issues-only", Implemented: true}
}
func (p *issuesOnlyProvider) Capabilities() domain.ConnectorCapabilities {
	return domain.ConnectorCapabilities{IngestKinds: []string{"issues"}, SupportsAttachments: true}
}
func (p *issuesOnlyProvider) Initialize(context.Context, *domain.ConnectorConfiguration) error {
	return nil
}
func (p *issuesOnlyProvider) Authenticate(context.Context, *domain.ConnectorCredential) error {
	return nil
}
func (p *issuesOnlyProvider) SyncDocuments(context.Context, *domain.SyncCheckpoint) (*domain.SyncResult, error) {
	p.docsCalls++
	return nil, domain.ErrNotImplemented
}
func (p *issuesOnlyProvider) SyncIssues(_ context.Context, cp *domain.SyncCheckpoint) (*domain.SyncResult, error) {
	p.issueCalls++
	return &domain.SyncResult{ObjectType: "issues", ItemsTotal: 2, NewCheckpoint: cp.CheckpointValue}, nil
}

// Undeclared content kinds are never dispatched, so an issue-only provider
// syncs its issues without touching documents, retries or failures.
func TestRunSync_SkipsUndeclaredKinds(t *testing.T) {
	p := &issuesOnlyProvider{}
	e := NewSyncEngine(NewConnectorRegistry(), &fakeEngineRepo{}, NewEventBus(), slog.New(slog.NewTextHandler(io.Discard, nil)))
	job := &domain.SyncJob{ID: uuid.NewString(), ConnectorID: "c", OrgID: "o", CreatedAt: time.Now()}
	start := time.Now()
	e.runSync(context.Background(), job, &domain.Connector{ID: "c", OrgID: "o", ProviderName: "issues-only"},
		p, &domain.ConnectorCredential{}, &domain.ConnectorConfiguration{ConnectorID: "c"}, nil)
	if p.docsCalls != 0 {
		t.Fatalf("documents dispatched %d times to a provider that doesn't declare them", p.docsCalls)
	}
	if p.issueCalls != 1 || job.ItemsProcessed != 2 || job.ItemsFailed != 0 || job.RetryCount != 0 {
		t.Fatalf("issues=%d job=%+v", p.issueCalls, job)
	}
	if job.State != domain.SyncJobCompleted || time.Since(start) > 2*time.Second {
		t.Fatalf("state %s after %s", job.State, time.Since(start))
	}
	got := e.resolveObjectTypes(p.Capabilities())
	for _, k := range got {
		if k == "documents" || k == "attachments" || k == "messages" || k == "comments" {
			t.Fatalf("resolved %v", got)
		}
	}
	// A connects-only provider gets no content dispatch at all.
	if got := e.resolveObjectTypes(domain.ConnectorCapabilities{IngestKinds: []string{}}); len(got) != 0 {
		t.Fatalf("connects-only resolved %v", got)
	}
}

// Even a declared kind that turns out unimplemented is tried once, not five
// times with backoff.
func TestSyncObjectWithRetry_NotImplementedIsNotRetried(t *testing.T) {
	p := &issuesOnlyProvider{}
	e := NewSyncEngine(NewConnectorRegistry(), &fakeEngineRepo{}, NewEventBus(), slog.New(slog.NewTextHandler(io.Discard, nil)))
	job := &domain.SyncJob{}
	start := time.Now()
	_, err := e.syncObjectWithRetry(context.Background(), job, p, "documents", &domain.SyncCheckpoint{})
	if err == nil || p.docsCalls != 1 || job.RetryCount != 0 || time.Since(start) > time.Second {
		t.Fatalf("err=%v calls=%d retries=%d after %s", err, p.docsCalls, job.RetryCount, time.Since(start))
	}
}
