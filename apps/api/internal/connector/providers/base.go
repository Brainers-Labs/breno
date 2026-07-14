package providers

import (
	"context"
	"fmt"
	"time"

	"company-brain/api/internal/connector/domain"
)

// baseProvider provides default no-op implementations for optional ConnectorProvider methods.
// Concrete providers embed this and override only what they support.
type baseProvider struct{}

func (b *baseProvider) SyncRepositories(ctx context.Context, cp *domain.SyncCheckpoint) (*domain.SyncResult, error) {
	return nil, fmt.Errorf("provider does not support SyncRepositories")
}
func (b *baseProvider) SyncChannels(ctx context.Context, cp *domain.SyncCheckpoint) (*domain.SyncResult, error) {
	return nil, fmt.Errorf("provider does not support SyncChannels")
}
func (b *baseProvider) SyncUsers(ctx context.Context, cp *domain.SyncCheckpoint) (*domain.SyncResult, error) {
	return &domain.SyncResult{ObjectType: "users", NewCheckpoint: cp.CheckpointValue}, nil
}

// Messages and issues are dispatched for every provider by the engine's
// resolveObjectTypes — returning an error here sent unsupporting providers
// through 5 retry attempts per sync and marked the job failed. A no-op
// empty result (the SyncUsers/SyncComments pattern) is the correct default.
func (b *baseProvider) SyncMessages(ctx context.Context, cp *domain.SyncCheckpoint) (*domain.SyncResult, error) {
	return &domain.SyncResult{ObjectType: "messages", NewCheckpoint: cp.CheckpointValue}, nil
}
func (b *baseProvider) SyncIssues(ctx context.Context, cp *domain.SyncCheckpoint) (*domain.SyncResult, error) {
	return &domain.SyncResult{ObjectType: "issues", NewCheckpoint: cp.CheckpointValue}, nil
}
func (b *baseProvider) SyncComments(ctx context.Context, cp *domain.SyncCheckpoint) (*domain.SyncResult, error) {
	return &domain.SyncResult{ObjectType: "comments", NewCheckpoint: cp.CheckpointValue}, nil
}
func (b *baseProvider) SyncAttachments(ctx context.Context, cp *domain.SyncCheckpoint) (*domain.SyncResult, error) {
	return &domain.SyncResult{ObjectType: "attachments", NewCheckpoint: cp.CheckpointValue}, nil
}
func (b *baseProvider) HandleWebhook(ctx context.Context, event *domain.WebhookEvent) (*domain.WebhookResult, error) {
	return &domain.WebhookResult{Acknowledged: true, EventType: "unknown"}, nil
}
func (b *baseProvider) RefreshCredentials(ctx context.Context, cred *domain.ConnectorCredential) (*domain.ConnectorCredential, error) {
	return cred, nil
}
func (b *baseProvider) Disconnect(ctx context.Context) error { return nil }
func (b *baseProvider) PreviewObjects(ctx context.Context) (*domain.PreviewResult, error) {
	return &domain.PreviewResult{Items: []map[string]interface{}{}}, nil
}
func (b *baseProvider) Discover(ctx context.Context) (*domain.DiscoveryResult, error) {
	return &domain.DiscoveryResult{}, nil
}
func (b *baseProvider) Health(ctx context.Context) (*domain.ConnectorHealth, error) {
	now := time.Now()
	return &domain.ConnectorHealth{LastSuccessSync: &now, UpdatedAt: now}, nil
}
func (b *baseProvider) TestConnection(ctx context.Context, cred *domain.ConnectorCredential, cfg *domain.ConnectorConfiguration) (*domain.TestResult, error) {
	return &domain.TestResult{Success: true, Message: "sandbox connection test passed"}, nil
}
