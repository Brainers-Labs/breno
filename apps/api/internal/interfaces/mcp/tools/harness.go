package tools

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"time"

	"company-brain/api/internal/approvals"
	"company-brain/api/internal/governance/actionpolicy"
	"company-brain/api/internal/harness"
	"company-brain/api/internal/interfaces/mcp/registry"
	"company-brain/api/internal/interfaces/mcp/server"

	"github.com/google/uuid"
)

// HarnessApprovals is the control-plane bridge the MCP tools call.
type HarnessApprovals interface {
	RequestApproval(ctx context.Context, orgID uuid.UUID, req harness.ApprovalRequest) (*approvals.Approval, error)
	ApprovalStatus(ctx context.Context, orgID, userID, approvalID uuid.UUID) (*harness.ApprovalView, error)
}

// HarnessDeps wires the employee approval tools.
type HarnessDeps struct {
	Service HarnessApprovals
	Log     *slog.Logger
}

// RegisterHarnessTools exposes request_approval and approval_status. The
// session id is checked against the caller's own session in the service; a
// token cannot request an approval for another employee.
func RegisterHarnessTools(r *registry.ToolRegistry, deps HarnessDeps) {
	if deps.Service == nil {
		return
	}
	r.Register(registry.Tool{
		Name:        "request_approval",
		Title:       "Request approval",
		Description: "Pause this employee session and ask a human to approve a consequential step (a write, a merge, a customer message). Returns the approval id and status. The session resumes only after a decision.",
		InputSchema: map[string]interface{}{
			"type": "object",
			"properties": map[string]interface{}{
				"session_id": map[string]interface{}{"type": "string", "description": "The employee session id"},
				"title":      map[string]interface{}{"type": "string", "description": "Short title shown in the inbox"},
				"reason":     map[string]interface{}{"type": "string", "description": "Why this step needs a person"},
				"risk":       map[string]interface{}{"type": "string", "enum": []string{"low", "medium", "high", "critical"}, "description": "Risk class (default medium)"},
				"payload":    map[string]interface{}{"type": "object", "description": "Exact action payload the approver will see"},
				"evidence":   map[string]interface{}{"type": "array", "items": map[string]interface{}{"type": "string"}, "description": "Optional evidence/citations"},
				"approver_roles": map[string]interface{}{
					"type": "array", "items": map[string]interface{}{"type": "string"}, "description": "Roles that may decide (default owner/admin)",
				},
				"ttl_minutes": map[string]interface{}{"type": "integer", "minimum": 5, "maximum": 10080, "description": "Approval lifetime (default 24h)"},
			},
			"required":             []string{"session_id"},
			"additionalProperties": false,
		},
		Annotations: &registry.ToolAnnotations{Title: "Request approval", DestructiveHint: true},
		Handler: func(ctx context.Context, args map[string]interface{}) (interface{}, error) {
			orgID, sess, err := harnessCaller(ctx)
			if err != nil {
				return nil, err
			}
			sessionID, err := uuid.Parse(argString(args, "session_id"))
			if err != nil {
				return nil, fmt.Errorf("request_approval: invalid session_id")
			}
			risk := actionpolicy.Risk(argString(args, "risk"))
			if !risk.Valid() {
				risk = actionpolicy.RiskMedium
			}
			ttlMinutes := 0
			if v, ok := args["ttl_minutes"].(float64); ok && v >= 5 && v <= 10080 {
				ttlMinutes = int(v)
			}
			a, err := deps.Service.RequestApproval(ctx, orgID, harness.ApprovalRequest{
				SessionID:     sessionID,
				UserID:        sess.UserID,
				Title:         argString(args, "title"),
				Reason:        argString(args, "reason"),
				Risk:          risk,
				Payload:       argJSON(args, "payload", `{}`),
				Evidence:      argJSON(args, "evidence", `[]`),
				ApproverRoles: argStrings(args, "approver_roles"),
				TTL:           time.Duration(ttlMinutes) * time.Minute,
			})
			if err != nil {
				return nil, err
			}
			return map[string]interface{}{
				"approval_id": a.ID, "session_id": a.SubjectID, "status": a.Status,
				"risk": a.Risk, "title": a.Title, "expires_at": a.ExpiresAt,
			}, nil
		},
	})
	r.Register(registry.Tool{
		Name:        "approval_status",
		Title:       "Approval status",
		Description: "Check whether an employee approval is pending, approved, rejected or expired, and the state of the session it belongs to.",
		InputSchema: map[string]interface{}{
			"type": "object",
			"properties": map[string]interface{}{
				"approval_id": map[string]interface{}{"type": "string", "description": "The approval id returned by request_approval"},
			},
			"required":             []string{"approval_id"},
			"additionalProperties": false,
		},
		Annotations: &registry.ToolAnnotations{Title: "Approval status", ReadOnlyHint: true},
		Handler: func(ctx context.Context, args map[string]interface{}) (interface{}, error) {
			orgID, sess, err := harnessCaller(ctx)
			if err != nil {
				return nil, err
			}
			approvalID, err := uuid.Parse(argString(args, "approval_id"))
			if err != nil {
				return nil, fmt.Errorf("approval_status: invalid approval_id")
			}
			view, err := deps.Service.ApprovalStatus(ctx, orgID, sess.UserID, approvalID)
			if err != nil {
				return nil, err
			}
			return view, nil
		},
	})
}

func harnessCaller(ctx context.Context) (uuid.UUID, *server.Session, error) {
	orgID, err := server.OrgFromContext(ctx)
	if err != nil {
		return uuid.Nil, nil, err
	}
	sess, ok := server.SessionFromContext(ctx)
	if !ok || sess.UserID == uuid.Nil {
		return uuid.Nil, nil, fmt.Errorf("authenticated user required")
	}
	return orgID, sess, nil
}

func argJSON(args map[string]interface{}, key, empty string) json.RawMessage {
	v, ok := args[key]
	if !ok || v == nil {
		return json.RawMessage(empty)
	}
	b, err := json.Marshal(v)
	if err != nil {
		return json.RawMessage(empty)
	}
	return b
}
