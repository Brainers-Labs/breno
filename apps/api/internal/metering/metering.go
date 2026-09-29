// Package metering records per-org usage for billing and cost observability
// (H5.4). Recording is best-effort and non-blocking on the request path;
// rollups aggregate the append-only event log over a window.
package metering

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// Standard metric names.
const (
	MetricRAGQuery           = "rag_query"
	MetricLLMTokens          = "llm_tokens"
	MetricDocumentIngest     = "document_ingest"
	MetricAgentRun           = "agent_run"
	MetricWorkflowRun        = "workflow_run"
	MetricConnectorSync      = "connector_sync"
	MetricMediaTranscription = "media_transcription_seconds"
)

type Service struct {
	pool *pgxpool.Pool
}

func NewService(pool *pgxpool.Pool) *Service { return &Service{pool: pool} }

// Record appends a usage event. Errors are swallowed: metering must never
// fail a user request. quantity <= 0 is ignored.
func (s *Service) Record(ctx context.Context, orgID, metric string, quantity int64) {
	s.recordWithUser(ctx, orgID, "", metric, quantity)
}

// RecordForUser is like Record but also captures the user_id for per-member
// breakdown support. Use when the caller has access to the user identity.
func (s *Service) RecordForUser(ctx context.Context, orgID, userID, metric string, quantity int64) {
	s.recordWithUser(ctx, orgID, userID, metric, quantity)
}

func (s *Service) recordWithUser(ctx context.Context, orgID, userID, metric string, quantity int64) {
	if s.pool == nil || orgID == "" || quantity <= 0 {
		return
	}
	// user_id is a nullable UUID column — every existing caller still goes
	// through Record() (RecordForUser has no callers yet), which passes "".
	// Postgres rejects "" as invalid UUID syntax, so every insert would
	// silently fail (errors here are swallowed by design) unless empty is
	// mapped to a real SQL NULL instead of the literal empty string.
	var uid interface{}
	if userID != "" {
		uid = userID
	}
	_, _ = s.pool.Exec(ctx,
		`INSERT INTO usage_events (org_id, user_id, metric, quantity) VALUES ($1, $2, $3, $4)`,
		orgID, uid, metric, quantity)
}

// Rollup is a metric total for an org over a window.
type Rollup struct {
	Metric string `json:"metric"`
	Total  int64  `json:"total"`
}

// Report aggregates usage for an org since `since`. Powers the usage export
// API and, downstream, billing.
func (s *Service) Report(ctx context.Context, orgID string, since time.Time) ([]Rollup, error) {
	if s.pool == nil {
		return []Rollup{}, nil
	}
	rows, err := s.pool.Query(ctx,
		`SELECT metric, COALESCE(SUM(quantity),0) AS total
		 FROM usage_events
		 WHERE org_id = $1 AND created_at >= $2
		 GROUP BY metric
		 ORDER BY metric`, orgID, since)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []Rollup
	for rows.Next() {
		var r Rollup
		if err := rows.Scan(&r.Metric, &r.Total); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, nil
}

// PerUserRollup is a metric total for a specific user over a window.
type PerUserRollup struct {
	UserID string `json:"user_id"`
	Metric string `json:"metric"`
	Total  int64  `json:"total"`
}

// ReportByUser aggregates usage per user for an org since `since`. Returns a
// list of per-user per-metric totals — empty when there's no pool or no data.
func (s *Service) ReportByUser(ctx context.Context, orgID string, since time.Time) ([]PerUserRollup, error) {
	if s.pool == nil {
		return []PerUserRollup{}, nil
	}
	rows, err := s.pool.Query(ctx,
		`SELECT COALESCE(user_id::text, 'unknown') AS user_id, metric, COALESCE(SUM(quantity),0) AS total
		 FROM usage_events
		 WHERE org_id = $1 AND created_at >= $2
		 GROUP BY user_id, metric
		 ORDER BY user_id, metric`, orgID, since)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []PerUserRollup
	for rows.Next() {
		var r PerUserRollup
		if err := rows.Scan(&r.UserID, &r.Metric, &r.Total); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, nil
}

// CheckCap checks if the workspace has remaining capacity for the given
// action under its plan. Only the free Solo plan is capped; every paid plan
// on the ladder bypasses the checks.
func (s *Service) CheckCap(ctx context.Context, orgID string, action string) (bool, int, error) {
	if s.pool == nil || orgID == "" {
		return true, 999999, nil
	}

	var plan string
	err := s.pool.QueryRow(ctx, `SELECT plan FROM organizations WHERE id = $1`, orgID).Scan(&plan)
	if err != nil {
		return true, 999999, err
	}

	if plan != "solo" {
		return true, 999999, nil
	}

	now := time.Now().UTC()

	switch action {
	case "chat":
		startOfToday := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)
		var total int64
		err := s.pool.QueryRow(ctx,
			`SELECT COALESCE(SUM(quantity), 0) 
			 FROM usage_events 
			 WHERE org_id = $1 AND metric = $2 AND created_at >= $3`,
			orgID, MetricRAGQuery, startOfToday).Scan(&total)
		if err != nil {
			return true, 999999, err
		}
		limit := int64(50)
		if total >= limit {
			return false, 0, nil
		}
		return true, int(limit - total), nil

	case "upload":
		startOfMonth := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, time.UTC)
		var total int64
		err := s.pool.QueryRow(ctx,
			`SELECT COALESCE(SUM(quantity), 0) 
			 FROM usage_events 
			 WHERE org_id = $1 AND metric = $2 AND created_at >= $3`,
			orgID, MetricDocumentIngest, startOfMonth).Scan(&total)
		if err != nil {
			return true, 999999, err
		}
		limit := int64(100)
		if total >= limit {
			return false, 0, nil
		}
		return true, int(limit - total), nil

	case "transcription":
		startOfMonth := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, time.UTC)
		var total int64
		err := s.pool.QueryRow(ctx,
			`SELECT COALESCE(SUM(quantity), 0) 
			 FROM usage_events 
			 WHERE org_id = $1 AND metric = $2 AND created_at >= $3`,
			orgID, "media_transcription_seconds", startOfMonth).Scan(&total)
		if err != nil {
			return true, 999999, err
		}
		limitSeconds := int64(7200) // 120 minutes * 60 seconds
		if total >= limitSeconds {
			return false, 0, nil
		}
		remainingMinutes := int((limitSeconds - total) / 60)
		return true, remainingMinutes, nil

	default:
		return true, 999999, nil
	}
}
