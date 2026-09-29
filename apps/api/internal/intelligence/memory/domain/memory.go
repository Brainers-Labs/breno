package domain

import (
	"encoding/json"
	"time"

	"github.com/google/uuid"
)

type MemoryLayer string

const (
	LayerWorking        MemoryLayer = "working"
	LayerLongTerm       MemoryLayer = "long_term"
	LayerOrganizational MemoryLayer = "organizational"
)

// PersonalCategory defines the 7 explicit cognitive memory categories (Layer 3)
// per BRENO_VISION_AND_PRODUCT_SPLIT.md §3.2.
type PersonalCategory string

const (
	CategoryWhoIAm        PersonalCategory = "who_i_am"
	CategoryWhatImDoing   PersonalCategory = "what_im_doing"
	CategoryWhatHappened  PersonalCategory = "what_happened"
	CategoryWhatIKnow     PersonalCategory = "what_i_know"
	CategoryWhatIPromised PersonalCategory = "what_i_promised"
	CategoryWhatLearned   PersonalCategory = "what_breno_learned"
	CategoryWhatToDo      PersonalCategory = "what_breno_is_supposed_to_do"
)

var AllPersonalCategories = []PersonalCategory{
	CategoryWhoIAm,
	CategoryWhatImDoing,
	CategoryWhatHappened,
	CategoryWhatIKnow,
	CategoryWhatIPromised,
	CategoryWhatLearned,
	CategoryWhatToDo,
}

func ValidPersonalCategory(c string) bool {
	switch PersonalCategory(c) {
	case CategoryWhoIAm, CategoryWhatImDoing, CategoryWhatHappened,
		CategoryWhatIKnow, CategoryWhatIPromised, CategoryWhatLearned, CategoryWhatToDo:
		return true
	default:
		return false
	}
}

type MemoryStatus string

const (
	StatusObserved   MemoryStatus = "Observed"
	StatusCandidate  MemoryStatus = "Candidate"
	StatusValidated  MemoryStatus = "Validated"
	StatusPreferred  MemoryStatus = "Preferred"
	StatusContested  MemoryStatus = "Contested"
	StatusSuperseded MemoryStatus = "Superseded"
	StatusArchived   MemoryStatus = "Archived"
	StatusForgotten  MemoryStatus = "Forgotten"
)

type Provenance struct {
	CreatedBy      uuid.UUID `json:"created_by,omitempty"`
	Reason         string    `json:"reason,omitempty"`
	DocumentID     string    `json:"document_id,omitempty"`
	ConversationID string    `json:"conversation_id,omitempty"`
	ConnectorID    string    `json:"connector_id,omitempty"`
	Model          string    `json:"model,omitempty"`
	Prompt         string    `json:"prompt,omitempty"`
	EvidenceRefs   []string  `json:"evidence_refs,omitempty"`
}

type MemoryRecord struct {
	ID             uuid.UUID        `json:"id"`
	OrgID          uuid.UUID        `json:"org_id"`
	WorkspaceID    uuid.UUID        `json:"workspace_id"`
	OwnerID        *uuid.UUID       `json:"owner_id,omitempty"`
	Source         string           `json:"source,omitempty"`
	Sensitivity    string           `json:"sensitivity,omitempty"`
	Permissions    json.RawMessage  `json:"permissions,omitempty"`
	Scope          string           `json:"scope,omitempty"`
	Category       PersonalCategory `json:"category,omitempty"`
	Layer          MemoryLayer      `json:"layer"`
	Key            string           `json:"key"`
	Value          json.RawMessage  `json:"value"`
	Status         MemoryStatus     `json:"status"`
	Confidence     float64          `json:"confidence"`
	Corroboration  int              `json:"corroboration"`
	Freshness      float64          `json:"freshness"`
	Authority      float64          `json:"authority"`
	Recency        float64          `json:"recency"`
	UsageCount     int              `json:"usage_count"`
	ConflictScore  float64          `json:"conflict_score"`
	DecayScore     float64          `json:"decay_score"`
	Provenance     Provenance       `json:"provenance"`
	ExpiresAt      *time.Time       `json:"expires_at,omitempty"`
	LastAccessedAt time.Time        `json:"last_accessed_at"`
	CreatedAt      time.Time        `json:"created_at"`
	UpdatedAt      time.Time        `json:"updated_at"`

	// Temporal validity (docs 06 §7): when the fact became true, when it
	// stopped being true (nil = still true), and when Breno learned it.
	ValidFrom  time.Time  `json:"valid_from"`
	ValidUntil *time.Time `json:"valid_until,omitempty"`
	ObservedAt time.Time  `json:"observed_at"`
	// Lineage: the version this one replaced, and the one that replaced it.
	Supersedes   *uuid.UUID `json:"supersedes,omitempty"`
	SupersededBy *uuid.UUID `json:"superseded_by,omitempty"`
	// Verification: unverified | verified | disputed.
	Verification string `json:"verification,omitempty"`
}

// IsCurrent reports whether the fact still holds now (not superseded,
// archived or forgotten, and inside its validity window).
func (r *MemoryRecord) IsCurrent(now time.Time) bool {
	switch r.Status {
	case StatusSuperseded, StatusArchived, StatusForgotten:
		return false
	}
	return r.ValidAt(now)
}

// ValidAt reports whether the fact was true at t (whatever happened since).
func (r *MemoryRecord) ValidAt(t time.Time) bool {
	if r.Status == StatusForgotten {
		return false
	}
	if !r.ValidFrom.IsZero() && t.Before(r.ValidFrom) {
		return false
	}
	return r.ValidUntil == nil || t.Before(*r.ValidUntil)
}

// Verification states.
const (
	VerificationUnverified = "unverified"
	VerificationVerified   = "verified"
	VerificationDisputed   = "disputed"
)

// WorkspaceIDOrOrg returns the explicit workspace boundary (arch §3).
// Before migration 069, WorkspaceID may be zero — fall back to OrgID.
func (r *MemoryRecord) WorkspaceIDOrOrg() uuid.UUID {
	if r.WorkspaceID != uuid.Nil {
		return r.WorkspaceID
	}
	return r.OrgID
}

// IsPrivate reports whether only the owner may see this memory.
func (r *MemoryRecord) IsPrivate() bool { return r.Scope == ScopePrivate }

// Envelope holds the mandatory metadata per arch §3. Every write must
// supply these explicitly; RLS is defense-in-depth, not a substitute.
type Envelope struct {
	WorkspaceID uuid.UUID        `json:"workspace_id"`
	OwnerID     *uuid.UUID       `json:"owner_id,omitempty"`
	Source      string           `json:"source,omitempty"`
	Sensitivity string           `json:"sensitivity,omitempty"`
	Permissions json.RawMessage  `json:"permissions,omitempty"`
	Scope       string           `json:"scope,omitempty"`
	Category    PersonalCategory `json:"category,omitempty"`
}

// ConversationTurn maps a single turn inside ConversationMemory
type ConversationTurn struct {
	Speaker   string    `json:"speaker"` // "user" | "assistant"
	Message   string    `json:"message"`
	Timestamp time.Time `json:"timestamp"`
}

type ConversationMemory struct {
	ID                 uuid.UUID          `json:"id"`
	OrgID              uuid.UUID          `json:"org_id"`
	SessionID          uuid.UUID          `json:"session_id"`
	UserID             uuid.UUID          `json:"user_id"`
	Messages           json.RawMessage    `json:"messages"` // Full history
	Turns              []ConversationTurn `json:"turns"`    // Turn objects
	Summaries          string             `json:"summaries,omitempty"`
	Topics             []string           `json:"topics,omitempty"`
	ReferencedEntities []string           `json:"referenced_entities,omitempty"`
	CreatedAt          time.Time          `json:"created_at"`
	UpdatedAt          time.Time          `json:"updated_at"`
}

type DecisionAlternative struct {
	Name        string `json:"name"`
	Description string `json:"description"`
}

type DecisionMemory struct {
	ID                   uuid.UUID             `json:"id"`
	OrgID                uuid.UUID             `json:"org_id"`
	DecisionName         string                `json:"decision_name"`
	Description          string                `json:"description,omitempty"`
	DecidedBy            uuid.UUID             `json:"decided_by,omitempty"`
	Rationale            string                `json:"rationale"`
	Alternatives         []DecisionAlternative `json:"alternatives,omitempty"`
	RejectedAlternatives []DecisionAlternative `json:"rejected_alternatives,omitempty"`
	Tradeoffs            string                `json:"tradeoffs,omitempty"`
	ExpectedOutcome      string                `json:"expected_outcome,omitempty"`
	ActualOutcome        string                `json:"actual_outcome,omitempty"`
	ReviewDate           *time.Time            `json:"review_date,omitempty"`
	EvidenceRefs         []string              `json:"evidence_refs,omitempty"`
	CreatedAt            time.Time             `json:"created_at"`
	UpdatedAt            time.Time             `json:"updated_at"`

	// Lineage (docs 07 §2: Decision SUPPORTED_BY Evidence, SUPERSEDES Decision).
	DecidedAt    time.Time  `json:"decided_at"`
	Status       string     `json:"status"` // active | superseded | reversed
	Supersedes   *uuid.UUID `json:"supersedes,omitempty"`
	SupersededBy *uuid.UUID `json:"superseded_by,omitempty"`
	SourceType   string     `json:"source_type"` // user | meeting | …
	SourceID     string     `json:"source_id,omitempty"`
}

type ExecutionPlanStep struct {
	Step string `json:"step"`
	Desc string `json:"desc"`
}

type ExecutionAction struct {
	Action string `json:"action"`
	Status string `json:"status"`
}

type ExecutionMemory struct {
	ID          uuid.UUID           `json:"id"`
	OrgID       uuid.UUID           `json:"org_id"`
	AgentName   string              `json:"agent_name"`
	ActionTaken string              `json:"action_taken"`
	Status      string              `json:"status"`
	Goal        string              `json:"goal"`
	Plan        []ExecutionPlanStep `json:"plan,omitempty"`
	Actions     []ExecutionAction   `json:"actions,omitempty"`
	Results     json.RawMessage     `json:"results,omitempty"`
	Failures    []string            `json:"failures,omitempty"`
	Retries     int                 `json:"retries"`
	DurationMS  int                 `json:"duration_ms"`
	Cost        float64             `json:"cost"`
	CreatedAt   time.Time           `json:"created_at"`
}
