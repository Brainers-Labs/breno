package domain

import (
	"time"

	"github.com/google/uuid"
)

type SignalType string

const (
	SignalConfirmed SignalType = "Confirmed"
	SignalRejected  SignalType = "Rejected"
	SignalCorrected SignalType = "Corrected"
	SignalRepeated  SignalType = "Repeated"
	SignalIgnored   SignalType = "Ignored"
	SignalExpired   SignalType = "Expired"
	SignalEscalated SignalType = "Escalated"
)

type KnowledgeSignal struct {
	ID           uuid.UUID  `json:"id"`
	OrgID        uuid.UUID  `json:"org_id"`
	EntityID     uuid.UUID  `json:"entity_id"`
	UserID       *uuid.UUID `json:"user_id,omitempty"`
	SignalType   SignalType `json:"signal_type"`
	Question     string     `json:"question,omitempty"`
	RawScore     float64    `json:"raw_score"`
	DecayedScore float64    `json:"decayed_score"`
	CreatedAt    time.Time  `json:"created_at"`
}
