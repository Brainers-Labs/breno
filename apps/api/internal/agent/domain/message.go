package domain

import (
	"encoding/json"
	"time"

	"github.com/google/uuid"
)

type AgentMessage struct {
	ID        uuid.UUID       `json:"id"`
	OrgID     uuid.UUID       `json:"org_id"`
	TaskID    uuid.UUID       `json:"task_id"`
	Sender    string          `json:"sender"`
	Recipient string          `json:"recipient"`
	Payload   json.RawMessage `json:"payload"`
	CreatedAt time.Time       `json:"created_at"`
}
