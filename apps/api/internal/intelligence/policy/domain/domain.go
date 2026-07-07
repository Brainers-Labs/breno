package domain

import (
	"time"

	"github.com/google/uuid"
)

type Policy struct {
	ID            uuid.UUID
	OrgID         uuid.UUID
	Name          string
	Version       string
	Status        string // Published, Deprecated
	PolicyType    string // GDPR, NDPA, HIPAA, AI
	RiskThreshold int
	CreatedAt     time.Time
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
