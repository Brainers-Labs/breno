package domain

import "context"

// ConnectorProvider is the core interface every integration adapter must implement.
// Implementing this interface is sufficient to register a new connector with no changes elsewhere.
type ConnectorProvider interface {
	// Manifest returns static descriptor metadata about this connector.
	Manifest() ConnectorManifest

	// Capabilities advertises what this provider supports.
	Capabilities() ConnectorCapabilities

	// Initialize sets up any provider-specific resources (clients, configs).
	Initialize(ctx context.Context, cfg *ConnectorConfiguration) error

	// Authenticate verifies or exchanges credentials for an access token.
	Authenticate(ctx context.Context, cred *ConnectorCredential) error

	// Validate checks that the current credentials and configuration are working.
	Validate(ctx context.Context) error

	// Discover identifies available objects (channels, repositories, spaces) before first sync.
	Discover(ctx context.Context) (*DiscoveryResult, error)

	// SyncDocuments fetches and normalizes document-type objects.
	SyncDocuments(ctx context.Context, checkpoint *SyncCheckpoint) (*SyncResult, error)

	// SyncMessages fetches and normalizes conversation messages.
	SyncMessages(ctx context.Context, checkpoint *SyncCheckpoint) (*SyncResult, error)

	// SyncUsers fetches organization members/users from the provider.
	SyncUsers(ctx context.Context, checkpoint *SyncCheckpoint) (*SyncResult, error)

	// SyncChannels fetches channels or spaces from the provider.
	SyncChannels(ctx context.Context, checkpoint *SyncCheckpoint) (*SyncResult, error)

	// SyncRepositories fetches repositories (source control providers only).
	SyncRepositories(ctx context.Context, checkpoint *SyncCheckpoint) (*SyncResult, error)

	// SyncIssues fetches project issues (Jira, Linear, GitHub Issues).
	SyncIssues(ctx context.Context, checkpoint *SyncCheckpoint) (*SyncResult, error)

	// SyncAttachments fetches file attachments from the provider.
	SyncAttachments(ctx context.Context, checkpoint *SyncCheckpoint) (*SyncResult, error)

	// SyncComments fetches comment threads for supported objects.
	SyncComments(ctx context.Context, checkpoint *SyncCheckpoint) (*SyncResult, error)

	// HandleWebhook processes an incoming webhook event.
	HandleWebhook(ctx context.Context, event *WebhookEvent) (*WebhookResult, error)

	// RefreshCredentials rotates or refreshes expiring tokens (OAuth refresh flows).
	RefreshCredentials(ctx context.Context, cred *ConnectorCredential) (*ConnectorCredential, error)

	// Health returns live status information about the provider API connection.
	Health(ctx context.Context) (*ConnectorHealth, error)

	// Disconnect revokes credentials and resets the connector state.
	Disconnect(ctx context.Context) error

	// TestConnection validates credentials in sandbox mode without modifying state.
	TestConnection(ctx context.Context, cred *ConnectorCredential, cfg *ConnectorConfiguration) (*TestResult, error)

	// PreviewObjects returns a small sample of available objects for dry-run.
	PreviewObjects(ctx context.Context) (*PreviewResult, error)
}

// ConnectorRepository defines the persistence operations for the connector bounded context.
type ConnectorRepository interface {
	// Connector CRUD
	CreateConnector(ctx context.Context, c *Connector) error
	GetConnector(ctx context.Context, orgID, connectorID string) (*Connector, error)
	ListConnectors(ctx context.Context, orgID string) ([]*Connector, error)
	UpdateConnector(ctx context.Context, c *Connector) error
	UpdateConnectorState(ctx context.Context, connectorID string, state ConnectorState) error
	DeleteConnector(ctx context.Context, connectorID string) error

	// Credentials
	SaveCredential(ctx context.Context, cred *ConnectorCredential) error
	GetCredential(ctx context.Context, connectorID string) (*ConnectorCredential, error)
	DeleteCredential(ctx context.Context, connectorID string) error

	// Configuration
	SaveConfiguration(ctx context.Context, cfg *ConnectorConfiguration) error
	GetConfiguration(ctx context.Context, connectorID string) (*ConnectorConfiguration, error)

	// Checkpoints
	GetCheckpoint(ctx context.Context, connectorID, objectType string) (*SyncCheckpoint, error)
	SaveCheckpoint(ctx context.Context, cp *SyncCheckpoint) error

	// Sync Jobs
	CreateSyncJob(ctx context.Context, job *SyncJob) error
	UpdateSyncJob(ctx context.Context, job *SyncJob) error
	GetSyncJob(ctx context.Context, jobID string) (*SyncJob, error)
	ListSyncJobs(ctx context.Context, connectorID string, limit int) ([]*SyncJob, error)

	// Sync Logs
	AppendSyncLog(ctx context.Context, log *SyncLog) error
	ListSyncLogs(ctx context.Context, connectorID string, limit int) ([]*SyncLog, error)

	// Webhook Events
	SaveWebhookEvent(ctx context.Context, event *WebhookEvent) error
	GetWebhookEvent(ctx context.Context, idempotencyKey string) (*WebhookEvent, error)
	MarkWebhookProcessed(ctx context.Context, id string) error

	// Health & Metrics
	SaveHealth(ctx context.Context, h *ConnectorHealth) error
	GetHealth(ctx context.Context, connectorID string) (*ConnectorHealth, error)
	SaveMetrics(ctx context.Context, m *ConnectorMetrics) error
	GetMetrics(ctx context.Context, connectorID string) (*ConnectorMetrics, error)
}

// DiscoveryResult holds objects discovered during the initial provider exploration.
type DiscoveryResult struct {
	Channels     []string          `json:"channels"`
	Repositories []string          `json:"repositories"`
	Spaces       []string          `json:"spaces"`
	Metadata     map[string]string `json:"metadata"`
}

// SyncResult encapsulates the output of a single object-type sync operation.
type SyncResult struct {
	ObjectType    string                 `json:"object_type"`
	Documents     []*CanonicalDocument   `json:"documents,omitempty"`
	Messages      []*CanonicalMessage    `json:"messages,omitempty"`
	WikiPages     []*CanonicalWikiPage   `json:"wiki_pages,omitempty"`
	Issues        []*CanonicalIssue      `json:"issues,omitempty"`
	Commits       []*CanonicalCommit     `json:"commits,omitempty"`
	Attachments   []*CanonicalAttachment `json:"attachments,omitempty"`
	NewCheckpoint string                 `json:"new_checkpoint"`
	ItemsTotal    int                    `json:"items_total"`
	ItemsSkipped  int                    `json:"items_skipped"`
	HasMore       bool                   `json:"has_more"`
	// Deleted lists external ids the source reported as deleted (Graph
	// delta @removed/deleted, Notion archived, Zendesk deleted tickets…).
	// Closed/resolved/archived-as-done is not deleted.
	Deleted []string `json:"deleted,omitempty"`
	// ListingComplete: the provider enumerated EVERY live item of this
	// object type in this run (ListedIDs plus the items returned above).
	// Only then may the knowledge layer treat a previously synced item that
	// is missing from the listing as deleted at the source. A partial,
	// capped or failed listing must leave this false.
	ListingComplete bool     `json:"listing_complete,omitempty"`
	ListedIDs       []string `json:"listed_ids,omitempty"`
	// ListingTruncated: a full listing of the live set was attempted but
	// could not be finished (the provider's enumeration is capped and this
	// source is larger than the cap, or the listing call failed). The sync
	// must not read the missing items as deleted; the engine surfaces this
	// so the incompleteness is visible rather than silent.
	ListingTruncated bool `json:"listing_truncated,omitempty"`
}

// WebhookResult captures the outcome of processing a webhook event. It
// never claims work that wasn't done: SyncsQueued counts the incremental
// syncs actually queued for the connections the event mapped to.
type WebhookResult struct {
	Acknowledged bool   `json:"acknowledged"`
	EventType    string `json:"event_type"`
	// Connections is how many of Breno's connections the event belongs to.
	Connections int `json:"connections"`
	// SyncsQueued is how many syncs were queued (or coalesced into one
	// already waiting).
	SyncsQueued int `json:"syncs_queued"`
	// ItemsApplied is how many single-item changes (a Slack message edit or
	// deletion) were applied to the knowledge layer. Zero for an event that
	// was handled as a sync instead.
	ItemsApplied int `json:"items_applied"`
	// Challenge is a provider handshake to echo back (Slack url_verification).
	Challenge string `json:"-"`
}

// TestResult represents the outcome of a sandbox connection test.
type TestResult struct {
	Success bool   `json:"success"`
	Message string `json:"message"`
}

// PreviewResult contains a small sample of items for dry-run inspection.
type PreviewResult struct {
	Items []map[string]interface{} `json:"items"`
}
