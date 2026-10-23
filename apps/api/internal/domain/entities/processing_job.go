package entities

import "time"

type ProcessingJob struct {
	ID           string     `json:"id"`
	DocID        string     `json:"doc_id"`
	OrgID        string     `json:"org_id"`
	Status       string     `json:"status"`
	WorkerID     string     `json:"worker_id"`
	ErrorMessage string     `json:"error_message"`
	StartedAt    *time.Time `json:"started_at,omitempty"`
	CompletedAt  *time.Time `json:"completed_at,omitempty"`
	CreatedAt    time.Time  `json:"created_at"`
	UpdatedAt    time.Time  `json:"updated_at"`

	// Queue state (migration 089). Attempts counts claims; a transient
	// failure re-queues with NextAttemptAt pushed out until MaxAttempts.
	Attempts       int        `json:"attempts"`
	MaxAttempts    int        `json:"max_attempts"`
	NextAttemptAt  *time.Time `json:"next_attempt_at,omitempty"`
	LeaseExpiresAt *time.Time `json:"lease_expires_at,omitempty"`
	// ForceCapture makes the next run re-fetch a URL capture even when
	// evidence from an earlier fetch exists (set by a manual retry).
	ForceCapture bool `json:"force_capture"`
	// EnrichmentWarning is set when chunks were embedded (the document is
	// searchable) but entity/summary/tag enrichment failed.
	EnrichmentWarning string `json:"enrichment_warning,omitempty"`
	// Heavy marks a big document (migration 104): the queue starts at most one
	// heavy job at a time so the small ones keep moving.
	Heavy bool `json:"heavy,omitempty"`
}
