package domain

import (
	"time"

	"github.com/google/uuid"
)

type Policy struct {
	ID            uuid.UUID `json:"id"`
	OrgID         uuid.UUID `json:"org_id"`
	Name          string    `json:"name"`
	Version       string    `json:"version"`
	Status        string    `json:"status"`      // Published, Deprecated
	PolicyType    string    `json:"policy_type"` // GDPR, NDPA, HIPAA, AI
	RiskThreshold int       `json:"risk_threshold"`
	CreatedAt     time.Time `json:"created_at"`
}

type Rule struct {
	ID            uuid.UUID
	PolicyID      uuid.UUID
	Name          string
	ConditionJSON string
	CreatedAt     time.Time
}

type EvaluationResult struct {
	RiskScore   int
	Decision    string // Permit, Deny, Redact
	Explanation string
}

type AuditRecord struct {
	ID          uuid.UUID
	OrgID       uuid.UUID
	UserID      uuid.UUID
	Action      string
	RiskScore   int
	Decision    string
	Explanation string
	CreatedAt   time.Time
}
