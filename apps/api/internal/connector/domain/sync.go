package connector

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
	ExternalID   string            `json:"external_id"`
	Title        string            `json:"title"`
	Content      string            `json:"content"`
	ContentType  string            `json:"content_type"`
	Size         int64             `json:"size"`
	SourceURL    string            `json:"source_url"`
	Author       string            `json:"author"`
	Tags         []string          `json:"tags"`
	Metadata     map[string]string `json:"metadata"`
	CreatedAt    time.Time         `json:"created_at"`
	UpdatedAt    time.Time         `json:"updated_at"`
}

// CanonicalMessage represents a normalised communication artefact (Slack, Teams, email).
type CanonicalMessage struct {
	ExternalID  string            `json:"external_id"`
	ChannelID   string            `json:"channel_id"`
	AuthorID    string            `json:"author_id"`
	AuthorName  string            `json:"author_name"`
	Content     string            `json:"content"`
	ThreadID    *string           `json:"thread_id,omitempty"`
	Reactions   []string          `json:"reactions"`
	Metadata    map[string]string `json:"metadata"`
	Timestamp   time.Time         `json:"timestamp"`
}

// CanonicalWikiPage represents a normalized documentation page (Notion, Confluence).
type CanonicalWikiPage struct {
	ExternalID   string            `json:"external_id"`
	ParentID     *string           `json:"parent_id,omitempty"`
	Title        string            `json:"title"`
	Content      string            `json:"content"`
	SpaceKey     string            `json:"space_key"`
	AuthorID     string            `json:"author_id"`
	Metadata     map[string]string `json:"metadata"`
	CreatedAt    time.Time         `json:"created_at"`
	UpdatedAt    time.Time         `json:"updated_at"`
}

// CanonicalIssue represents a normalized project management issue (Jira, Linear, GitHub Issues).
type CanonicalIssue struct {
	ExternalID   string            `json:"external_id"`
	Title        string            `json:"title"`
	Description  string            `json:"description"`
	Status       string            `json:"status"`
	Priority     string            `json:"priority"`
	AssigneeID   *string           `json:"assignee_id,omitempty"`
	ReporterID   string            `json:"reporter_id"`
	Labels       []string          `json:"labels"`
	Metadata     map[string]string `json:"metadata"`
	CreatedAt    time.Time         `json:"created_at"`
	UpdatedAt    time.Time         `json:"updated_at"`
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
