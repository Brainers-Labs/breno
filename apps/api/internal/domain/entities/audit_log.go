package entities

import "time"

type AuditLog struct {
	ID         string    `json:"id"`
	ActorID    *string   `json:"actor_id,omitempty"`
	Action     string    `json:"action"`
	Resource   string    `json:"resource"`
	ResourceID string    `json:"resource_id"`
	Payload    string    `json:"payload"` // JSON string representation
	CreatedAt  time.Time `json:"created_at"`
}
