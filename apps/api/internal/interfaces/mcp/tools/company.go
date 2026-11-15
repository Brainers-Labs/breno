package tools

import (
	"context"
	"fmt"
	"log/slog"

	"company-brain/api/internal/interfaces/mcp/registry"
	"company-brain/api/internal/interfaces/mcp/server"

	"github.com/google/uuid"
)

// CompanyReader returns the workspace facts an employee needs before it acts:
// who it is, which workspace it is in, and how much company material exists.
// It never returns an item the caller cannot read; counts are aggregate only.
type CompanyReader interface {
	Context(ctx context.Context, orgID, userID uuid.UUID) (*CompanyContext, error)
}

// CompanyContext is the small, stable packet an employee gets at session start.
type CompanyContext struct {
	Workspace WorkspaceSummary `json:"workspace"`
	Caller    CallerSummary    `json:"caller"`
	Counts    CompanyCounts    `json:"counts"`
}

type WorkspaceSummary struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

type CallerSummary struct {
	UserID string `json:"user_id,omitempty"`
	Role   string `json:"role,omitempty"`
}

type CompanyCounts struct {
	Members int64 `json:"members"`
	Spaces  int64 `json:"spaces"`
	Sources int64 `json:"sources"`
}

// CompanyDeps wires the company context tool.
type CompanyDeps struct {
	Reader CompanyReader
	Log    *slog.Logger
}

// RegisterCompanyTools adds the read-only company context tool. It is the
// first Breno-native tool a harness discovers; actions and approvals follow.
func RegisterCompanyTools(r *registry.ToolRegistry, deps CompanyDeps) {
	if deps.Reader == nil {
		return
	}
	r.Register(registry.Tool{
		Name:        "company_context",
		Title:       "Company context",
		Description: "Return the current workspace, the caller's role, and aggregate company counts (members, knowledge spaces, connected sources). Call this before planning work that depends on who the company is or who is asking.",
		InputSchema: map[string]interface{}{
			"type":                 "object",
			"properties":           map[string]interface{}{},
			"additionalProperties": false,
		},
		Annotations: &registry.ToolAnnotations{
			Title:        "Company context",
			ReadOnlyHint: true,
		},
		Handler: func(ctx context.Context, _ map[string]interface{}) (interface{}, error) {
			orgID, err := server.OrgFromContext(ctx)
			if err != nil {
				return nil, fmt.Errorf("company context: %w", err)
			}
			sess, ok := server.SessionFromContext(ctx)
			if !ok {
				return nil, fmt.Errorf("company context: authenticated session required")
			}
			out, err := deps.Reader.Context(ctx, orgID, sess.UserID)
			if err != nil {
				return nil, err
			}
			if deps.Log != nil {
				deps.Log.Info("mcp tool call", "tool", "company_context", "workspace_id", orgID.String(), "actor_id", sess.UserID.String())
			}
			return out, nil
		},
	})
}
