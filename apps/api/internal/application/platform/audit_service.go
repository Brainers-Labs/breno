package platform

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"time"

	"company-brain/api/internal/infrastructure/database/postgres"
	"company-brain/api/internal/shared/types"
	"github.com/google/uuid"
)

type AuditService struct {
	pg *postgres.Client
}

func NewAuditService(pg *postgres.Client) *AuditService {
	return &AuditService{pg: pg}
}

type AuditLogEntry struct {
	ID            uuid.UUID              `json:"id"`
	OrgID         uuid.UUID              `json:"org_id"`
	UserID        *uuid.UUID             `json:"user_id,omitempty"`
	ActorName     string                 `json:"actor_name"`
	Action        string                 `json:"action"`
	ResourceType  string                 `json:"resource_type"`
	ResourceID    string                 `json:"resource_id,omitempty"`
	CorrelationID string                 `json:"correlation_id,omitempty"`
	RequestID     string                 `json:"request_id,omitempty"`
	Endpoint      string                 `json:"endpoint,omitempty"`
	HTTPMethod    string                 `json:"http_method,omitempty"`
	BeforeState   map[string]interface{} `json:"before_state,omitempty"`
	AfterState    map[string]interface{} `json:"after_state,omitempty"`
	DurationMs    int                    `json:"duration_ms"`
	IPAddress     string                 `json:"ip_address,omitempty"`
	UserAgent     string                 `json:"user_agent,omitempty"`
	Outcome       string                 `json:"outcome"`
	CreatedAt     time.Time              `json:"created_at"`
}

func (s *AuditService) Log(
	ctx context.Context,
	action string,
	resourceType string,
	resourceID string,
	before map[string]interface{},
	after map[string]interface{},
	outcome string,
	durationMs int,
	r *http.Request,
) {
	reqCtx := types.FromContext(ctx)
	var orgID, userID uuid.UUID
	var isSuperAdmin bool
	actorName := "anonymous"

	if reqCtx != nil && reqCtx.Identity != nil {
		orgID = reqCtx.Identity.OrganizationID
		userID = reqCtx.Identity.UserID
		isSuperAdmin = reqCtx.Identity.IsSuperAdmin
		actorName = "User: " + userID.String()
		if isSuperAdmin {
			actorName = "Super Admin: " + userID.String()
		}
	}

	beforeJSON, _ := json.Marshal(before)
	afterJSON, _ := json.Marshal(after)

	var ip, userAgent, endpoint, method, reqID string
	if r != nil {
		ip = r.RemoteAddr
		userAgent = r.UserAgent()
		endpoint = r.URL.Path
		method = r.Method
		if reqCtx != nil {
			reqID = reqCtx.RequestID
		}
	}

	var uid *uuid.UUID
	if userID != uuid.Nil {
		uid = &userID
	}

	_, _ = s.pg.Pool.Exec(ctx, `
		INSERT INTO audit_logs (
			org_id, user_id, actor_name, action, resource_type, resource_id,
			correlation_id, request_id, endpoint, http_method,
			before_state, after_state, duration_ms, ip_address, user_agent, outcome
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16)`,
		orgID, uid, actorName, action, resourceType, resourceID,
		reqID, reqID, endpoint, method,
		beforeJSON, afterJSON, durationMs, ip, userAgent, outcome)
}

func (s *AuditService) ListLogs(ctx context.Context, orgID uuid.UUID, limit int) ([]*AuditLogEntry, error) {
	return s.ListLogsAdvanced(ctx, orgID, AuditListParams{Limit: limit})
}

// AuditListParams carries all optional pagination, filtering, and search parameters.
type AuditListParams struct {
	Offset  int
	Limit   int
	Search  string // free-text search across actor_name, action, endpoint
	Actor   string // exact-match filter on actor_name
	Action  string // substring filter on action
	Outcome string // exact-match filter on outcome (success/failure)
	// ISO-8601 date range (inclusive at the day boundary). Zero-length = not set.
	DateFrom string
	DateTo   string
}

// AuditListResult wraps the paginated result set with a total count.
type AuditListResult struct {
	Logs  []*AuditLogEntry `json:"logs"`
	Total int              `json:"total"`
}

// ListLogsAdvanced returns a paginated, filtered, searchable audit log for an org.
func (s *AuditService) ListLogsAdvanced(ctx context.Context, orgID uuid.UUID, p AuditListParams) ([]*AuditLogEntry, error) {
	where := "WHERE org_id = $1"
	args := []interface{}{orgID}
	argIdx := 2

	if p.Search != "" {
		where += fmt.Sprintf(" AND (actor_name ILIKE $%d OR action ILIKE $%d OR endpoint ILIKE $%d)", argIdx, argIdx, argIdx)
		args = append(args, "%"+p.Search+"%")
		argIdx++
	}
	if p.Actor != "" {
		where += fmt.Sprintf(" AND actor_name = $%d", argIdx)
		args = append(args, p.Actor)
		argIdx++
	}
	if p.Action != "" {
		where += fmt.Sprintf(" AND action ILIKE $%d", argIdx)
		args = append(args, "%"+p.Action+"%")
		argIdx++
	}
	if p.Outcome != "" {
		where += fmt.Sprintf(" AND outcome = $%d", argIdx)
		args = append(args, p.Outcome)
		argIdx++
	}
	if p.DateFrom != "" {
		where += fmt.Sprintf(" AND created_at >= $%d::timestamptz", argIdx)
		args = append(args, p.DateFrom)
		argIdx++
	}
	if p.DateTo != "" {
		where += fmt.Sprintf(" AND created_at <= $%d::timestamptz", argIdx)
		args = append(args, p.DateTo+"T23:59:59Z")
		argIdx++
	}

	query := `
		SELECT id, org_id, user_id, actor_name, action, resource_type, resource_id,
		       correlation_id, request_id, endpoint, http_method,
		       before_state, after_state, duration_ms, ip_address, user_agent, outcome, created_at
		FROM audit_logs ` + where + ` ORDER BY created_at DESC`

	if p.Limit > 0 {
		query += fmt.Sprintf(" LIMIT $%d", argIdx)
		args = append(args, p.Limit)
		argIdx++
	} else {
		query += fmt.Sprintf(" LIMIT $%d", argIdx)
		args = append(args, 50)
		argIdx++
	}
	query += fmt.Sprintf(" OFFSET $%d", argIdx)
	args = append(args, p.Offset)

	rows, err := s.pg.Pool.Query(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	logs := []*AuditLogEntry{}
	for rows.Next() {
		var l AuditLogEntry
		var beforeBytes, afterBytes []byte
		err := rows.Scan(
			&l.ID, &l.OrgID, &l.UserID, &l.ActorName, &l.Action, &l.ResourceType, &l.ResourceID, &l.CorrelationID, &l.RequestID, &l.Endpoint, &l.HTTPMethod,
			&beforeBytes, &afterBytes, &l.DurationMs, &l.IPAddress, &l.UserAgent, &l.Outcome, &l.CreatedAt)
		if err == nil {
			_ = json.Unmarshal(beforeBytes, &l.BeforeState)
			_ = json.Unmarshal(afterBytes, &l.AfterState)
			logs = append(logs, &l)
		}
	}
	return logs, nil
}

// CountLogs returns the total number of audit log entries matching the given filters for an org.
func (s *AuditService) CountLogs(ctx context.Context, orgID uuid.UUID, p AuditListParams) (int, error) {
	where := "WHERE org_id = $1"
	args := []interface{}{orgID}
	argIdx := 2

	if p.Search != "" {
		where += fmt.Sprintf(" AND (actor_name ILIKE $%d OR action ILIKE $%d OR endpoint ILIKE $%d)", argIdx, argIdx, argIdx)
		args = append(args, "%"+p.Search+"%")
		argIdx++
	}
	if p.Actor != "" {
		where += fmt.Sprintf(" AND actor_name = $%d", argIdx)
		args = append(args, p.Actor)
		argIdx++
	}
	if p.Action != "" {
		where += fmt.Sprintf(" AND action ILIKE $%d", argIdx)
		args = append(args, "%"+p.Action+"%")
		argIdx++
	}
	if p.Outcome != "" {
		where += fmt.Sprintf(" AND outcome = $%d", argIdx)
		args = append(args, p.Outcome)
		argIdx++
	}
	if p.DateFrom != "" {
		where += fmt.Sprintf(" AND created_at >= $%d::timestamptz", argIdx)
		args = append(args, p.DateFrom)
		argIdx++
	}
	if p.DateTo != "" {
		where += fmt.Sprintf(" AND created_at <= $%d::timestamptz", argIdx)
		args = append(args, p.DateTo+"T23:59:59Z")
		argIdx++
	}

	var total int
	err := s.pg.Pool.QueryRow(ctx, `SELECT COUNT(*) FROM audit_logs `+where, args...).Scan(&total)
	if err != nil {
		return 0, err
	}
	return total, nil
}
