package entities

import "time"

type Organization struct {
	ID          string     `json:"id"`
	Name        string     `json:"name"`
	AccountType string     `json:"account_type"`
	Plan        string     `json:"plan"`
	CreatedAt   time.Time  `json:"created_at"`
	UpdatedAt   time.Time  `json:"updated_at"`
	DeletedAt   *time.Time `json:"deleted_at,omitempty"`
}
