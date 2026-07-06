package platform

import (
	"context"
	"encoding/json"
	"net/http"
	"time"

	"github.com/google/uuid"
	"company-brain/api/internal/infrastructure/database/postgres"
	"company-brain/api/internal/shared/types"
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
	rows, err := s.pg.Pool.Query(ctx, `
		SELECT id, org_id, user_id, actor_name, action, resource_type, resource_id, correlation_id, request_id, endpoint, http_method, before_state, after_state, duration_ms, ip_address, user_agent, outcome, created_at
		FROM audit_logs
		WHERE org_id = $1
		ORDER BY created_at DESC
		LIMIT $2`, orgID, limit)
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
