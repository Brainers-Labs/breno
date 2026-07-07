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
}
