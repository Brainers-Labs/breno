package contextbridge

import (
	"strings"
	"time"

	"github.com/google/uuid"
)

// Status of a bridge request — never a standing merge (arch §5, §9).
type Status string

const (
	StatusPending   Status = "pending"
	StatusConsented Status = "consented"
	StatusDenied    Status = "denied"
	StatusExpired   Status = "expired"
)

// BridgeRequest models a per-request, deliberated, consented cross-workspace
// pull. Default is no bridging — opt-in via ConfirmBridge, per act audited.
type BridgeRequest struct {
	ID                uuid.UUID  `json:"id"`
	SourceWorkspaceID uuid.UUID  `json:"source_workspace_id"`
	TargetWorkspaceID uuid.UUID  `json:"target_workspace_id"`
	ActorID           uuid.UUID  `json:"actor_id"`
	Reason            string     `json:"reason"`
	Status            Status     `json:"status"`
	CreatedAt         time.Time  `json:"created_at"`
	ConsentedAt       *time.Time `json:"consented_at,omitempty"`
	ExpiresAt         *time.Time `json:"expires_at,omitempty"`
	UpdatedAt         time.Time  `json:"updated_at"`
}

// IsConsented reports whether this bridge may be used for retrieval.
func (b *BridgeRequest) IsConsented() bool {
	if b.Status != StatusConsented {
		return false
	}
	if b.ExpiresAt != nil && time.Now().After(*b.ExpiresAt) {
		return false
	}
	return true
}

// IsExpired reports whether a pending bridge has passed its TTL.
func (b *BridgeRequest) IsExpired() bool {
	if b.ExpiresAt == nil {
		return false
	}
	return time.Now().After(*b.ExpiresAt)
}

// ContainsAcme is the stub entity extractor for the Phase 4 scenario:
// personal calendar event "meeting with Acme investor tomorrow" → propose bridge.
// Keeps scope to one keyword match per execution brief.
func ContainsAcme(content string) bool {
	return strings.Contains(strings.ToLower(content), "acme")
}

// ProposalMessage is the consent prompt shown when Acme is detected.
func ProposalMessage(targetName string) string {
	if targetName == "" {
		targetName = "your work"
	}
	return "I found company context about Acme that may help you prepare. Would you like me to use your " + targetName + " context?"
}

// IsValidStatus reports whether s is a known bridge status.
func IsValidStatus(s string) bool {
	switch Status(s) {
	case StatusPending, StatusConsented, StatusDenied, StatusExpired:
		return true
	default:
		return false
	}
}
