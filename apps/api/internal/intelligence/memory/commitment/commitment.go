package commitment

import (
	"time"

	"github.com/google/uuid"
)

const (
	Prefix           = "commitment:"
	StatusPending    = "pending"
	StatusResurfaced = "resurfaced"
	StatusDone       = "done"
)

type Status string

// DueFrame holds parsed deadline from commitment language.
type DueFrame struct {
	Due           *time.Time `json:"due,omitempty"`
	Context       string     `json:"context,omitempty"`
	SourceEventID string     `json:"sourceEventID,omitempty"`
}

// Commitment is the domain type marshaled inside memory_records value JSON.
type Commitment struct {
	ID            string     `json:"id"`
	WorkspaceID   uuid.UUID  `json:"workspace_id"`
	OwnerID       *uuid.UUID `json:"owner_id,omitempty"`
	Text          string     `json:"text"`
	DueAt         *time.Time `json:"dueAt,omitempty"`
	Context       string     `json:"context,omitempty"`
	SourceEventID string     `json:"sourceEventID,omitempty"`
	Source        string     `json:"source,omitempty"`
	Sensitivity   string     `json:"sensitivity,omitempty"`
	Status        string     `json:"status"`
	CreatedAt     time.Time  `json:"createdAt"`
	ArtifactID    *string    `json:"artifactID,omitempty"`
	ArtifactTitle *string    `json:"artifactTitle,omitempty"`
}

type commitmentValue struct {
	ID            string     `json:"id"`
	Text          string     `json:"text"`
	Due           *time.Time `json:"due,omitempty"`
	Context       string     `json:"context,omitempty"`
	SourceEventID string     `json:"sourceEventID,omitempty"`
	Status        string     `json:"status"`
	CreatedAt     time.Time  `json:"createdAt"`
	ArtifactID    *string    `json:"artifactID,omitempty"`
	ArtifactTitle *string    `json:"artifactTitle,omitempty"`
}

// CommitmentResult is the resurface output with artifact suggestion.
type CommitmentResult struct {
	Record        interface{} `json:"record"`
	Commitment    *Commitment `json:"commitment"`
	ArtifactID    *string     `json:"artifactID,omitempty"`
	ArtifactTitle *string     `json:"artifactTitle,omitempty"`
}

// LadderLevel for commitment is capped at suggest (1) per spec.
const (
	LadderObserve LadderLevel = 0
	LadderSuggest LadderLevel = 1
)

type LadderLevel int

// LadderForCommitment returns at most suggest for commitments.
func LadderForCommitment(detected bool) LadderLevel {
	if detected {
		return LadderSuggest
	}
	return LadderObserve
}
