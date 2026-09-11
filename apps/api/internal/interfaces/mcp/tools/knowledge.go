package tools

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"strings"

	"company-brain/api/internal/application/portability"
	appsearch "company-brain/api/internal/application/search"
	"company-brain/api/internal/domain/repositories"
	"company-brain/api/internal/interfaces/mcp/registry"
	"company-brain/api/internal/interfaces/mcp/server"
	"github.com/google/uuid"
)

// KnowledgeDeps are the real services behind the externally-exposed MCP tools.
// Unlike the demo tools in this package, everything registered here reads the
// caller's actual org data — which is exactly why these are the ONLY tools the
// scope allow-list (server/scopes.go) lets an external token reach.
type KnowledgeDeps struct {
	Docs           repositories.DocumentRepository
	Evidence       repositories.EvidenceRepository
	Analysis       repositories.AIAnalysisResultRepository
	Answer         *appsearch.AnswerService
	Portability    *portability.Service
	LabelEnforcer  LabelEnforcer
	Log            *slog.Logger
}

// LabelEnforcer is the minimal sensitivity gate used by MCP tools.
// Implemented by governance/labels.Enforcer; injected as interface for testability.
type LabelEnforcer interface {
	EnforceRead(ctx context.Context, workspaceID, actorID uuid.UUID, roleIDs []uuid.UUID, sensitivity string) error
}

func mcpLog(deps KnowledgeDeps) *slog.Logger {
	if deps.Log != nil {
		return deps.Log
	}
	return slog.Default()
}

func mcpIdent(ctx context.Context) (workspaceID, actorID uuid.UUID, roleIDs []uuid.UUID, err error) {
	sess, ok := server.SessionFromContext(ctx)
	if !ok || sess.OrganizationID == uuid.Nil {
		return uuid.Nil, uuid.Nil, nil, fmt.Errorf("authenticated workspace required")
	}
	workspaceID = sess.OrganizationID
	actorID = sess.UserID
	if v, ok := sess.GetMetadata("role_ids"); ok {
		if ids, ok := v.([]uuid.UUID); ok {
			roleIDs = ids
		}
	}
	return workspaceID, actorID, roleIDs, nil
}

// RegisterKnowledgeTools registers the real, org-scoped knowledge tools. Every
// handler takes its tenant from the session context (server.OrgFromContext) —
// never from tool arguments — so an external client cannot reach across orgs.
func RegisterKnowledgeTools(r *registry.ToolRegistry, deps KnowledgeDeps) {
	r.RegisterTool(
		"list_documents",
		"List the organization's captured documents (most recent first): id, title, source URL and status",
		map[string]interface{}{
			"type": "object",
			"properties": map[string]interface{}{
				"limit": map[string]interface{}{
					"type":        "number",
					"description": "Maximum documents to return (default 20, max 100)",
				},
			},
		},
		func(ctx context.Context, args map[string]interface{}) (interface{}, error) {
			orgID, err := server.OrgFromContext(ctx)
			if err != nil {
				return nil, err
			}
			wsID, actorID, roleIDs, _ := mcpIdent(ctx)
			limit := 20
			if l, ok := args["limit"].(float64); ok && l > 0 {
				limit = int(l)
			}
			if limit > 100 {
				limit = 100
			}
			docs, err := deps.Docs.ListByOrgPage(ctx, orgID.String(), limit, 0)
			if err != nil {
				return nil, err
			}
			filtered := docs
			if deps.LabelEnforcer != nil && wsID != uuid.Nil {
				tmp := filtered[:0]
				for _, d := range filtered {
					sens := d.Sensitivity
					if sens == "" {
						sens = "internal"
					}
					if err := deps.LabelEnforcer.EnforceRead(ctx, wsID, actorID, roleIDs, sens); err == nil {
						tmp = append(tmp, d)
					}
				}
				filtered = tmp
			}
			mcpLog(deps).Info("mcp list_documents",
				slog.String("workspace_id", orgID.String()),
				slog.String("actor_id", actorID.String()),
				slog.String("tool", "list_documents"),
				slog.Int("count", len(filtered)))
			out := make([]map[string]interface{}, 0, len(filtered))
			for _, d := range filtered {
				entry := map[string]interface{}{"id": d.ID, "title": d.Title, "status": d.Status, "created_at": d.CreatedAt, "sensitivity": d.Sensitivity}
				if d.SourceURL != nil {
					entry["source_url"] = *d.SourceURL
				}
				out = append(out, entry)
			}
			return jsonText(out)
		},
	)

	r.RegisterTool(
		"read_document",
		"Read a document's summary and extracted content by document id",
		map[string]interface{}{
			"type": "object",
			"properties": map[string]interface{}{
				"document_id": map[string]interface{}{
					"type":        "string",
					"description": "The document id (from list_documents)",
				},
			},
			"required": []string{"document_id"},
		},
		func(ctx context.Context, args map[string]interface{}) (interface{}, error) {
			orgID, err := server.OrgFromContext(ctx)
			if err != nil {
				return nil, err
			}
			wsID, actorID, roleIDs, _ := mcpIdent(ctx)
			docID, _ := args["document_id"].(string)
			doc, err := deps.Docs.GetByIDForOrg(ctx, docID, orgID.String())
			if err != nil || doc == nil {
				return nil, fmt.Errorf("document not found")
			}
			if deps.LabelEnforcer != nil && wsID != uuid.Nil {
				sens := doc.Sensitivity
				if sens == "" {
					sens = "internal"
				}
				if err := deps.LabelEnforcer.EnforceRead(ctx, wsID, actorID, roleIDs, sens); err != nil {
					mcpLog(deps).Warn("sensitivity denied",
						slog.String("workspace_id", wsID.String()),
						slog.String("actor_id", actorID.String()),
						slog.String("tool", "read_document"),
						slog.String("sensitivity", sens))
					return nil, fmt.Errorf("forbidden: sensitivity %q not granted", sens)
				}
			}
			mcpLog(deps).Info("mcp read_document",
				slog.String("workspace_id", orgID.String()),
				slog.String("actor_id", actorID.String()),
				slog.String("tool", "read_document"))
			result := map[string]interface{}{"id": doc.ID, "title": doc.Title, "status": doc.Status}
			if doc.SourceURL != nil {
				result["source_url"] = *doc.SourceURL
			}
			if deps.Analysis != nil {
				if a, err := deps.Analysis.GetByDocument(ctx, doc.ID); err == nil && a != nil {
					result["summary"] = a.Summary
				}
			}
			if deps.Evidence != nil {
				if evs, err := deps.Evidence.ListByDocument(ctx, doc.ID); err == nil {
					var b strings.Builder
					for _, e := range evs {
						b.WriteString(e.ExtractedText)
						b.WriteString("\n\n")
					}
					result["content"] = strings.TrimSpace(b.String())
				}
			}
			return jsonText(result)
		},
	)

	r.RegisterTool(
		"ask_knowledge",
		"Ask a natural-language question; answers are grounded in the organization's knowledge base with citations",
		map[string]interface{}{
			"type": "object",
			"properties": map[string]interface{}{
				"question": map[string]interface{}{
					"type":        "string",
					"description": "The question to answer from the knowledge base",
				},
			},
			"required": []string{"question"},
		},
		func(ctx context.Context, args map[string]interface{}) (interface{}, error) {
			orgID, err := server.OrgFromContext(ctx)
			if err != nil {
				return nil, err
			}
			wsID, actorID, _, _ := mcpIdent(ctx)
			question, _ := args["question"].(string)
			if strings.TrimSpace(question) == "" {
				return nil, fmt.Errorf("a question is required")
			}
			mcpLog(deps).Info("mcp ask_knowledge",
				slog.String("workspace_id", orgID.String()),
				slog.String("actor_id", actorID.String()),
				slog.String("tool", "ask_knowledge"))
			_ = wsID
			if deps.Answer == nil {
				return nil, fmt.Errorf("answer service not configured")
			}
			entry, candidates, err := deps.Answer.Ask(ctx, orgID.String(), question, "hybrid", "", "", "", "")
			if err != nil {
				return nil, err
			}
			citations := make([]map[string]interface{}, 0, len(candidates))
			for i, c := range candidates {
				if i >= 5 {
					break
				}
				citations = append(citations, map[string]interface{}{
					"document_id": c.DocumentID,
					"text":        c.Text,
				})
			}
			return jsonText(map[string]interface{}{
				"answer":     entry.Answer,
				"confidence": entry.Confidence,
				"citations":  citations,
			})
		},
	)

	r.RegisterTool(
		"export_knowledge",
		"Export the organization's knowledge as a portable bundle (all documents, or selected ids)",
		map[string]interface{}{
			"type": "object",
			"properties": map[string]interface{}{
				"document_ids": map[string]interface{}{
					"type":        "array",
					"items":       map[string]interface{}{"type": "string"},
					"description": "Optional document ids to export; empty exports everything",
				},
			},
		},
		func(ctx context.Context, args map[string]interface{}) (interface{}, error) {
			orgID, err := server.OrgFromContext(ctx)
			if err != nil {
				return nil, err
			}
			wsID, actorID, _, _ := mcpIdent(ctx)
			mcpLog(deps).Info("mcp export_knowledge",
				slog.String("workspace_id", orgID.String()),
				slog.String("actor_id", actorID.String()),
				slog.String("tool", "export_knowledge"))
			_ = wsID
			if deps.Portability == nil {
				return nil, fmt.Errorf("portability service not configured")
			}
			var ids []string
			if raw, ok := args["document_ids"].([]interface{}); ok {
				for _, v := range raw {
					if s, ok := v.(string); ok {
						ids = append(ids, s)
					}
				}
			}
			bundle, err := deps.Portability.Export(ctx, orgID.String(), ids)
			if err != nil {
				return nil, err
			}
			return jsonText(bundle)
		},
	)
}

// jsonText renders a result as compact JSON so the MCP text content a client
// receives is structured rather than Go's fmt of a map.
func jsonText(v interface{}) (interface{}, error) {
	b, err := json.Marshal(v)
	if err != nil {
		return nil, err
	}
	return string(b), nil
}
