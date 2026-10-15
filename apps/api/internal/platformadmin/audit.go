package platformadmin

import (
	"context"
	"encoding/json"
	"time"

	"github.com/google/uuid"
)

// AuditEntry is one thing an administrator did (or tried to do).
type AuditEntry struct {
	AdminID    *uuid.UUID
	AdminEmail string
	Action     string // e.g. login, workspace.suspend, coins.grant, users.list
	TargetType string
	TargetID   string
	Outcome    string // ok | failed | refused
	Detail     map[string]any
	IP         string
}

// Audit appends to platform_admin_audit. It never blocks the action it records:
// a failure to write is logged loudly, and the caller carries on.
func (s *Service) Audit(ctx context.Context, e AuditEntry) {
	if e.Outcome == "" {
		e.Outcome = "ok"
	}
	if e.Detail == nil {
		e.Detail = map[string]any{}
	}
	detail, _ := json.Marshal(e.Detail)
	if _, err := s.pool.Exec(ctx, `INSERT INTO platform_admin_audit (admin_id, admin_email, action, target_type, target_id, outcome, detail, ip)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8)`, e.AdminID, e.AdminEmail, e.Action, e.TargetType, e.TargetID, e.Outcome, detail, e.IP); err != nil {
		s.log.Error("platform admin audit write failed", "action", e.Action, "error", err)
	}
}

// AuditRow is a row of the admin audit as the portal shows it.
type AuditRow struct {
	ID         int64          `json:"id"`
	At         time.Time      `json:"at"`
	AdminEmail string         `json:"admin_email"`
	Action     string         `json:"action"`
	TargetType string         `json:"target_type"`
	TargetID   string         `json:"target_id"`
	Outcome    string         `json:"outcome"`
	Detail     map[string]any `json:"detail"`
	IP         string         `json:"ip"`
}

// AuditList returns the newest entries first.
func (s *Service) AuditList(ctx context.Context, action string, limit, offset int) ([]AuditRow, error) {
	limit, offset = page(limit, offset)
	rows, err := s.pool.Query(ctx, `SELECT id, at, admin_email, action, target_type, target_id, outcome, detail, ip
		FROM platform_admin_audit WHERE ($1 = '' OR action LIKE $1 || '%') ORDER BY id DESC LIMIT $2 OFFSET $3`, action, limit, offset)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []AuditRow{}
	for rows.Next() {
		var r AuditRow
		var raw []byte
		if err := rows.Scan(&r.ID, &r.At, &r.AdminEmail, &r.Action, &r.TargetType, &r.TargetID, &r.Outcome, &raw, &r.IP); err != nil {
			return nil, err
		}
		_ = json.Unmarshal(raw, &r.Detail)
		out = append(out, r)
	}
	return out, rows.Err()
}

func page(limit, offset int) (int, int) {
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	if offset < 0 {
		offset = 0
	}
	return limit, offset
}
