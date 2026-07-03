package graph

import "time"

type ProjectionStatus string

const (
	StatusActive        ProjectionStatus = "ACTIVE"
	StatusSuperseded    ProjectionStatus = "SUPERSEDED"
	StatusDeprecated    ProjectionStatus = "DEPRECATED"
	StatusPendingReview ProjectionStatus = "PENDING_REVIEW"
)

type Entity struct {
	ID                string           `json:"id"`
	OrgID             string           `json:"org_id"`
	Type              string           `json:"type"`
	Name              string           `json:"name"`
	CanonicalName     string           `json:"canonical_name"`
	Description       string           `json:"description"`
	Confidence        float64          `json:"confidence"`
	DocCount          int              `json:"doc_count"`
	EvidenceCount     int              `json:"evidence_count"`
	Status            ProjectionStatus `json:"status"`
	CreatedAt         time.Time        `json:"created_at"`
	UpdatedAt         time.Time        `json:"updated_at"`
	ProcessingVersion string           `json:"processing_version"`
}
