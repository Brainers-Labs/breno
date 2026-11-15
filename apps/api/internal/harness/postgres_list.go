package harness

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/google/uuid"
)

type rowScanner interface {
	Scan(dest ...any) error
}

func scanSession(row rowScanner) (*Session, error) {
	var (
		s             Session
		status        string
		employeeID    *uuid.UUID
		employeeVer   *int
		createdBy     *uuid.UUID
		contextBytes  []byte
		startedAt     *time.Time
		endedAt       *time.Time
		lastHeartbeat *time.Time
	)
	err := row.Scan(&s.ID, &s.OrgID, &employeeID, &employeeVer, &createdBy, &s.Harness, &s.HarnessVersion,
		&s.RuntimeSessionID, &status, &s.Task, &contextBytes, &s.ModelProvider, &s.Model, &s.BudgetCoins,
		&s.SpentCoins, &s.Error, &s.CreatedAt, &startedAt, &endedAt, &lastHeartbeat)
	if err != nil {
		return nil, err
	}
	s.Status = Status(status)
	s.EmployeeID, s.EmployeeVersion, s.CreatedBy = employeeID, employeeVer, createdBy
	s.Context = json.RawMessage(contextBytes)
	if len(s.Context) == 0 {
		s.Context = json.RawMessage(`{}`)
	}
	s.StartedAt, s.EndedAt, s.LastHeartbeatAt = startedAt, endedAt, lastHeartbeat
	return &s, nil
}

// ListSessions returns the newest sessions for a workspace.
func (p *PGStore) ListSessions(ctx context.Context, orgID uuid.UUID, limit int) ([]*Session, error) {
	if limit <= 0 || limit > 100 {
		limit = 20
	}
	rows, err := p.Pool.Query(ctx, `
		SELECT id, org_id, employee_id, employee_version, created_by, harness, harness_version,
		       runtime_session_id, status, task, context, model_provider, model, budget_coins,
		       spent_coins, error, created_at, started_at, ended_at, last_heartbeat_at
		FROM agent_sessions WHERE org_id = $1
		ORDER BY created_at DESC LIMIT $2`, orgID, limit)
	if err != nil {
		return nil, fmt.Errorf("harness: list sessions: %w", err)
	}
	defer rows.Close()
	var out []*Session
	for rows.Next() {
		s, err := scanSession(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, rows.Err()
}
