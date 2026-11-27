package harness

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// PGStore is the production Store over the tables in migration 111.
type PGStore struct {
	Pool *pgxpool.Pool
}

// NewPGStore returns a Postgres-backed store.
func NewPGStore(pool *pgxpool.Pool) *PGStore { return &PGStore{Pool: pool} }

func (p *PGStore) CreateSession(ctx context.Context, s *Session) error {
	if err := s.Validate(); err != nil {
		return err
	}
	if s.CreatedAt.IsZero() {
		s.CreatedAt = time.Now().UTC()
	}
	if s.Context == nil {
		s.Context = json.RawMessage(`{}`)
	}
	_, err := p.Pool.Exec(ctx, `
		INSERT INTO agent_sessions
		  (id, org_id, employee_id, employee_version, created_by, harness, harness_version,
		   runtime_session_id, status, task, context, model_provider, model, budget_coins,
		   spent_coins, error, created_at, started_at, ended_at, last_heartbeat_at)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17,$18,$19,$20)`,
		s.ID, s.OrgID, s.EmployeeID, s.EmployeeVersion, s.CreatedBy, s.Harness, s.HarnessVersion,
		s.RuntimeSessionID, string(s.Status), s.Task, string(s.Context), s.ModelProvider, s.Model,
		s.BudgetCoins, s.SpentCoins, s.Error, s.CreatedAt, s.StartedAt, s.EndedAt, s.LastHeartbeatAt)
	if err != nil {
		return fmt.Errorf("harness: create session: %w", err)
	}
	return nil
}

func (p *PGStore) UpdateSession(ctx context.Context, s *Session) error {
	if err := s.Validate(); err != nil {
		return err
	}
	if s.Context == nil {
		s.Context = json.RawMessage(`{}`)
	}
	tag, err := p.Pool.Exec(ctx, `
		UPDATE agent_sessions SET
		  runtime_session_id = $3, status = $4, context = $5, model_provider = $6, model = $7,
		  budget_coins = $8, spent_coins = $9, error = $10, started_at = $11, ended_at = $12,
		  last_heartbeat_at = $13
		WHERE id = $1 AND org_id = $2`,
		s.ID, s.OrgID, s.RuntimeSessionID, string(s.Status), string(s.Context), s.ModelProvider, s.Model,
		s.BudgetCoins, s.SpentCoins, s.Error, s.StartedAt, s.EndedAt, s.LastHeartbeatAt)
	if err != nil {
		return fmt.Errorf("harness: update session: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrSessionNotFound
	}
	return nil
}

func (p *PGStore) GetSession(ctx context.Context, orgID, sessionID uuid.UUID) (*Session, error) {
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
	err := p.Pool.QueryRow(ctx, `
		SELECT id, org_id, employee_id, employee_version, created_by, harness, harness_version,
		       runtime_session_id, status, task, context, model_provider, model, budget_coins,
		       spent_coins, error, created_at, started_at, ended_at, last_heartbeat_at
		FROM agent_sessions WHERE id = $1 AND org_id = $2`, sessionID, orgID).
		Scan(&s.ID, &s.OrgID, &employeeID, &employeeVer, &createdBy, &s.Harness, &s.HarnessVersion,
			&s.RuntimeSessionID, &status, &s.Task, &contextBytes, &s.ModelProvider, &s.Model,
			&s.BudgetCoins, &s.SpentCoins, &s.Error, &s.CreatedAt, &startedAt, &endedAt, &lastHeartbeat)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrSessionNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("harness: get session: %w", err)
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

func (p *PGStore) AppendEvent(ctx context.Context, orgID, sessionID uuid.UUID, typ EventType, payload json.RawMessage) (Event, error) {
	if typ == "" {
		return Event{}, errors.New("harness: event type is required")
	}
	if payload == nil {
		payload = json.RawMessage(`{}`)
	}
	tx, err := p.Pool.Begin(ctx)
	if err != nil {
		return Event{}, fmt.Errorf("harness: begin event: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var locked uuid.UUID
	if err := tx.QueryRow(ctx, `SELECT id FROM agent_sessions WHERE id = $1 AND org_id = $2 FOR UPDATE`, sessionID, orgID).Scan(&locked); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return Event{}, ErrSessionNotFound
		}
		return Event{}, fmt.Errorf("harness: lock session: %w", err)
	}
	var seq int64
	if err := tx.QueryRow(ctx, `SELECT COALESCE(MAX(seq), 0) + 1 FROM agent_events WHERE session_id = $1`, sessionID).Scan(&seq); err != nil {
		return Event{}, fmt.Errorf("harness: next event seq: %w", err)
	}
	var ev Event
	var typOut string
	var payloadOut []byte
	err = tx.QueryRow(ctx, `
		INSERT INTO agent_events (org_id, session_id, seq, type, payload)
		VALUES ($1,$2,$3,$4,$5)
		RETURNING session_id, seq, type, payload, created_at`,
		orgID, sessionID, seq, string(typ), string(payload)).
		Scan(&ev.SessionID, &ev.Seq, &typOut, &payloadOut, &ev.At)
	if err != nil {
		return Event{}, fmt.Errorf("harness: append event: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return Event{}, fmt.Errorf("harness: commit event: %w", err)
	}
	ev.Type = EventType(typOut)
	ev.Payload = json.RawMessage(payloadOut)
	return ev, nil
}

func (p *PGStore) Events(ctx context.Context, orgID, sessionID uuid.UUID, afterSeq int64) ([]Event, error) {
	var exists uuid.UUID
	if err := p.Pool.QueryRow(ctx, `SELECT id FROM agent_sessions WHERE id = $1 AND org_id = $2`, sessionID, orgID).Scan(&exists); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrSessionNotFound
		}
		return nil, fmt.Errorf("harness: check session: %w", err)
	}
	rows, err := p.Pool.Query(ctx, `
		SELECT session_id, seq, type, payload, created_at
		FROM agent_events WHERE org_id = $1 AND session_id = $2 AND seq > $3
		ORDER BY seq`, orgID, sessionID, afterSeq)
	if err != nil {
		return nil, fmt.Errorf("harness: list events: %w", err)
	}
	defer rows.Close()
	var out []Event
	for rows.Next() {
		var ev Event
		var typ string
		var payload []byte
		if err := rows.Scan(&ev.SessionID, &ev.Seq, &typ, &payload, &ev.At); err != nil {
			return nil, err
		}
		ev.Type = EventType(typ)
		ev.Payload = json.RawMessage(payload)
		out = append(out, ev)
	}
	return out, rows.Err()
}

// EnqueueResume adds a queued job for the runtime worker. It does not start a
// process; that is the adapter's job.
func (p *PGStore) EnqueueResume(ctx context.Context, orgID, sessionID uuid.UUID) error {
	_, err := p.Pool.Exec(ctx, `
		INSERT INTO agent_jobs (org_id, session_id, status, available_at)
		VALUES ($1,$2,'queued',NOW())`, orgID, sessionID)
	if err != nil {
		return fmt.Errorf("harness: enqueue resume: %w", err)
	}
	return nil
}
