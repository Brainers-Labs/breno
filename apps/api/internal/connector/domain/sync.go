package domain

import "time"

// SyncJobState captures the lifecycle of a background sync job.
type SyncJobState string

const (
	SyncJobPending   SyncJobState = "Pending"
	SyncJobQueued    SyncJobState = "Queued"
	SyncJobRunning   SyncJobState = "Running"
	SyncJobRetrying  SyncJobState = "Retrying"
	SyncJobCompleted SyncJobState = "Completed"
	SyncJobCancelled SyncJobState = "Cancelled"
	SyncJobFailed    SyncJobState = "Failed"
	SyncJobTimedOut  SyncJobState = "TimedOut"
)

// SyncJob represents a single synchronization execution run for a connector.
type SyncJob struct {
	ID              string       `json:"id"`
	ConnectorID     string       `json:"connector_id"`
	OrgID           string       `json:"org_id"`
	State           SyncJobState `json:"state"`
	ItemsProcessed  int          `json:"items_processed"`
	ItemsFailed     int          `json:"items_failed"`
	BytesDownloaded int64        `json:"bytes_downloaded"`
	APICallsCount   int          `json:"api_calls_count"`
	ErrorMessage    *string      `json:"error_message,omitempty"`
	RetryCount      int          `json:"retry_count"`
	StartedAt       *time.Time   `json:"started_at,omitempty"`
	FinishedAt      *time.Time   `json:"finished_at,omitempty"`
	CreatedAt       time.Time    `json:"created_at"`
}

// SyncLog records a timestamped message emitted during a sync job execution.
type SyncLog struct {
	ID          string    `json:"id"`
	JobID       *string   `json:"job_id,omitempty"`
	ConnectorID string    `json:"connector_id"`
	LogLevel    string    `json:"log_level"`
	Message     string    `json:"message"`
	CreatedAt   time.Time `json:"created_at"`
}

// CanonicalDocument is the normalized document form before entering the ingestion pipeline.
type CanonicalDocument struct {
	ExternalID  string            `json:"external_id"`
	Title       string            `json:"title"`
	Content     string            `json:"content"`
	ContentType string            `json:"content_type"`
	Size        int64             `json:"size"`
	SourceURL   string            `json:"source_url"`
	Author      string            `json:"author"`
	Tags        []string          `json:"tags"`
	Metadata    map[string]string `json:"metadata"`
	CreatedAt   time.Time         `json:"created_at"`
	UpdatedAt   time.Time         `json:"updated_at"`
}

// CanonicalMessage represents a normalised communication artefact (Slack, Teams, email).
type CanonicalMessage struct {
	ExternalID string            `json:"external_id"`
	ChannelID  string            `json:"channel_id"`
	AuthorID   string            `json:"author_id"`
	AuthorName string            `json:"author_name"`
	Content    string            `json:"content"`
	ThreadID   *string           `json:"thread_id,omitempty"`
	Reactions  []string          `json:"reactions"`
	Metadata   map[string]string `json:"metadata"`
	Timestamp  time.Time         `json:"timestamp"`
}

// CanonicalWikiPage represents a normalized documentation page (Notion, Confluence).
type CanonicalWikiPage struct {
	ExternalID string  `json:"external_id"`
	ParentID   *string `json:"parent_id,omitempty"`
	Title      string  `json:"title"`
	Content    string  `json:"content"`
	SpaceKey   string  `json:"space_key"`
	AuthorID   string  `json:"author_id"`
	// AuthorName is the author's display name or email when known.
	AuthorName string `json:"author_name,omitempty"`
	// SourceURL opens the page at its source.
	SourceURL string            `json:"source_url,omitempty"`
	Metadata  map[string]string `json:"metadata"`
	CreatedAt time.Time         `json:"created_at"`
	UpdatedAt time.Time         `json:"updated_at"`
}

// CanonicalIssue represents a normalized project management issue (Jira, Linear, GitHub Issues).
type CanonicalIssue struct {
	ExternalID  string  `json:"external_id"`
	Title       string  `json:"title"`
	Description string  `json:"description"`
	Status      string  `json:"status"`
	Priority    string  `json:"priority"`
	AssigneeID  *string `json:"assignee_id,omitempty"`
	ReporterID  string  `json:"reporter_id"`
	// ReporterName is the reporter's display name or login when known
	// (ReporterID is often an opaque account id).
	ReporterName string `json:"reporter_name,omitempty"`
	// SourceURL opens the issue at its source (html_url, browse link…).
	SourceURL string            `json:"source_url,omitempty"`
	Labels    []string          `json:"labels"`
	Metadata  map[string]string `json:"metadata"`
	CreatedAt time.Time         `json:"created_at"`
	UpdatedAt time.Time         `json:"updated_at"`
}

// CanonicalCommit represents a normalized source control commit (GitHub, GitLab).
type CanonicalCommit struct {
	SHA         string    `json:"sha"`
	Message     string    `json:"message"`
	AuthorName  string    `json:"author_name"`
	AuthorEmail string    `json:"author_email"`
	Branch      string    `json:"branch"`
	Repository  string    `json:"repository"`
	Timestamp   time.Time `json:"timestamp"`
}

// CanonicalAttachment is a file attached to a message, issue, or page.
type CanonicalAttachment struct {
	ExternalID  string    `json:"external_id"`
	ParentID    string    `json:"parent_id"`
	ParentType  string    `json:"parent_type"`
	Filename    string    `json:"filename"`
	ContentType string    `json:"content_type"`
	Size        int64     `json:"size"`
	DownloadURL string    `json:"download_url"`
	CreatedAt   time.Time `json:"created_at"`
}

// SourceItem is the canonical connector item handed to the knowledge layer:
// one item at its source (a file, page, issue, email, conversation digest),
// with everything needed to trace it back and keep it in step — which
// connection synced it, its id and link at the source, who wrote it and
// when, or that it was deleted there.
type SourceItem struct {
	// ConnectionID is the connection (connectors.id, native or Nango).
	ConnectionID string `json:"connection_id"`
	// Provider is the provider that produced it (google_drive, slack, …).
	Provider string `json:"provider"`
	// ObjectType is the sync object type (documents, messages, issues…).
	ObjectType string `json:"object_type"`
	// ExternalID is the item's stable id at the source.
	ExternalID string `json:"external_id"`
	Title      string `json:"title"`
	// Content is the item's text (Markdown).
	Content         string    `json:"content"`
	SourceURL       string    `json:"source_url,omitempty"`
	Author          string    `json:"author,omitempty"`
	SourceCreatedAt time.Time `json:"source_created_at,omitempty"`
	SourceUpdatedAt time.Time `json:"source_updated_at,omitempty"`
	MimeType        string    `json:"mime_type,omitempty"`
	// Deleted: the item was deleted at the source (a tombstone — only
	// ConnectionID, Provider, ObjectType and ExternalID are meaningful).
	Deleted bool `json:"deleted,omitempty"`
}

// ItemOutcome is what the knowledge layer did with one synced item.
type ItemOutcome string

const (
	ItemCreated   ItemOutcome = "created"
	ItemUpdated   ItemOutcome = "updated"
	ItemUnchanged ItemOutcome = "unchanged"
	ItemTrashed   ItemOutcome = "trashed"
	ItemSkipped   ItemOutcome = "skipped"
)
