package models

import (
	"time"
)

type MemoryRecord struct {
	ID        string    `json:"id"`
	Content   string    `json:"content"`
	Confidence float64   `json:"confidence"`
	CreatedAt time.Time `json:"created_at"`
}

type TrustAudit struct {
	EntityID  string    `json:"entity_id"`
	Grounded  bool      `json:"grounded"`
	Score     float64   `json:"score"`
}
