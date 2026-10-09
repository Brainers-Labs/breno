package domain

import (
	"time"
)

// ConnectorState represents the lifecycle state of a connector.
type ConnectorState string

const (
	StateDisconnected   ConnectorState = "Disconnected"
	StateConnecting     ConnectorState = "Connecting"
	StateAuthenticating ConnectorState = "Authenticating"
	StateConnected      ConnectorState = "Connected"
	StateSyncing        ConnectorState = "Syncing"
	StateHealthy        ConnectorState = "Healthy"
	StateRateLimited    ConnectorState = "RateLimited"
	StateExpired        ConnectorState = "Expired"
	StateError          ConnectorState = "Error"
	StateDisabled       ConnectorState = "Disabled"
)

// SyncPolicy determines how a connector schedules its synchronizations.
type SyncPolicy string

const (
	SyncPolicyRealtime   SyncPolicy = "Realtime"
	SyncPolicyEveryMin   SyncPolicy = "EveryMinute"
	SyncPolicyEveryHour  SyncPolicy = "EveryHour"
	SyncPolicyEveryDay   SyncPolicy = "EveryDay"
	SyncPolicyManualOnly SyncPolicy = "ManualOnly"
	SyncPolicyWebhook    SyncPolicy = "WebhookOnly"
	SyncPolicyDisabled   SyncPolicy = "Disabled"
)

// ConnectorCapabilities declares what a connector supports, enabling capability-driven execution.
type ConnectorCapabilities struct {
	SupportsOAuth        bool `json:"supports_oauth"`
	SupportsAPIKey       bool `json:"supports_api_key"`
	SupportsPAT          bool `json:"supports_pat"`
	SupportsPolling      bool `json:"supports_polling"`
	SupportsWebhook      bool `json:"supports_webhook"`
	SupportsRealtime     bool `json:"supports_realtime"`
	SupportsIncremental  bool `json:"supports_incremental"`
	SupportsAttachments  bool `json:"supports_attachments"`
	SupportsSearch       bool `json:"supports_search"`
	SupportsDeleteEvents bool `json:"supports_delete_events"`
	SupportsUsers        bool `json:"supports_users"`
	SupportsChannels     bool `json:"supports_channels"`
	// IngestKinds are the content object types this provider's sync really
	// turns into knowledge ("documents", "messages", "issues", …). It is the
	// one declaration the catalog's "Ingests knowledge" badge and the sync
	// engine's dispatch are derived from; providers' catalog-honesty tests
	// verify it against what each Sync* method actually does.
	IngestKinds []string `json:"ingest_kinds"`
	// DeletionSync: deletions in the source are propagated to Breno
	// (tombstones). False until a provider's sync actually does it.
	DeletionSync bool `json:"deletion_sync"`
}

// RateLimitConfig describes a provider's API rate limits.
//
// RequestsPerMin is PER WORKSPACE, not per deployment: almost every provider
// meters per user, per token or per tenant, so the published number is what one
// workspace may spend (the global request-budget bucket multiplies it — see
// internal/connector/ratelimit). The values here are load-bearing, since 9A
// books every provider call against them; docs/operations/SYNC_REQUEST_BUDGETS.md
// records the published limit behind each one and where it was verified.
//
// RequestsPerDay is declared and set by three providers but read by nothing —
// no code consumes it. Treat it as documentation, and check it before wiring it
// into a limit: GitHub's 5,000 is a per-hour figure, so as a daily cap it would
// be 24× stricter than the API it describes.
type RateLimitConfig struct {
	RequestsPerMin int `json:"requests_per_min"`
	RequestsPerDay int `json:"requests_per_day"`
	BurstSize      int `json:"burst_size"`
}

// ConnectorManifest is the declarative metadata of a connector — think of it as a plugin descriptor.
type ConnectorManifest struct {
	ProviderName     string                `json:"provider_name"`
	DisplayName      string                `json:"display_name"`
	Version          string                `json:"version"`
	APIVersion       string                `json:"api_version"`
	SchemaVersion    string                `json:"schema_version"`
	Author           string                `json:"author"`
	Description      string                `json:"description"`
	LogoURL          string                `json:"logo_url"`
	Scopes           []string              `json:"scopes"`
	SupportedObjects []string              `json:"supported_objects"`
	RateLimits       RateLimitConfig       `json:"rate_limits"`
	Capabilities     ConnectorCapabilities `json:"capabilities"`
	// Implemented distinguishes real, connectable providers from stubs and
	// placeholders shown in the catalog as "coming soon". Only implemented
	// providers may authenticate, connect, or sync.
	Implemented bool `json:"implemented"`
}

// Connector is the central entity representing an active external integration for an organization.
type Connector struct {
	ID           string         `json:"id"`
	OrgID        string         `json:"org_id"`
	Name         string         `json:"name"`
	ProviderName string         `json:"provider_name"`
	State        ConnectorState `json:"state"`
	SyncPolicy   SyncPolicy     `json:"sync_policy"`
	Enabled      bool           `json:"enabled"`
	CreatedAt    time.Time      `json:"created_at"`
	UpdatedAt    time.Time      `json:"updated_at"`
	DeletedAt    *time.Time     `json:"deleted_at,omitempty"`
	CreatedBy    *string        `json:"created_by,omitempty"`
	UpdatedBy    *string        `json:"updated_by,omitempty"`
}

// ConnectorCredential stores the encrypted authentication secrets for a connector.
type ConnectorCredential struct {
	ConnectorID      string    `json:"connector_id"`
	OrgID            string    `json:"org_id"`
	AuthType         string    `json:"auth_type"`
	EncryptedPayload []byte    `json:"-"`
	CreatedAt        time.Time `json:"created_at"`
	UpdatedAt        time.Time `json:"updated_at"`
}

// ConnectorConfiguration holds the org-specific settings for a connector.
type ConnectorConfiguration struct {
	ConnectorID string                 `json:"connector_id"`
	Config      map[string]interface{} `json:"config"`
	CreatedAt   time.Time              `json:"created_at"`
	UpdatedAt   time.Time              `json:"updated_at"`
}

// ConnectorHealth summarizes the live health status of a connector.
type ConnectorHealth struct {
	ConnectorID        string     `json:"connector_id"`
	LastSuccessSync    *time.Time `json:"last_success_sync,omitempty"`
	LastFailedSync     *time.Time `json:"last_failed_sync,omitempty"`
	AverageDurationMS  int        `json:"average_duration_ms"`
	RateLimitRemaining *int       `json:"rate_limit_remaining,omitempty"`
	RateLimitReset     *time.Time `json:"rate_limit_reset,omitempty"`
	UpdatedAt          time.Time  `json:"updated_at"`
}

// ConnectorMetrics aggregates long-running statistics for a connector.
type ConnectorMetrics struct {
	ConnectorID           string    `json:"connector_id"`
	TotalObjectsSynced    int64     `json:"total_objects_synced"`
	TotalObjectsFailed    int64     `json:"total_objects_failed"`
	TotalBytesDownloaded  int64     `json:"total_bytes_downloaded"`
	TotalAPICalls         int64     `json:"total_api_calls"`
	LastSuccessDurationMS int       `json:"last_success_duration_ms"`
	UpdatedAt             time.Time `json:"updated_at"`
}

// SyncCheckpoint records the incremental cursor for each object type within a connector.
type SyncCheckpoint struct {
	ConnectorID     string    `json:"connector_id"`
	ObjectType      string    `json:"object_type"`
	CheckpointValue string    `json:"checkpoint_value"`
	UpdatedAt       time.Time `json:"updated_at"`
}

// WebhookEvent records an incoming webhook payload for idempotent processing.
type WebhookEvent struct {
	ID              string    `json:"id"`
	ProviderName    string    `json:"provider_name"`
	ExternalEventID string    `json:"external_event_id"`
	IdempotencyKey  string    `json:"idempotency_key"`
	Processed       bool      `json:"processed"`
	Payload         []byte    `json:"payload"`
	CreatedAt       time.Time `json:"created_at"`
}
