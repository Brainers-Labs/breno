package tools

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"company-brain/api/internal/application/knowledgeapi"
	"company-brain/api/internal/application/portability"
	appsearch "company-brain/api/internal/application/search"
	"company-brain/api/internal/domain/repositories"
	"company-brain/api/internal/governance/access"
	memDomain "company-brain/api/internal/intelligence/memory/domain"
	"company-brain/api/internal/interfaces/mcp/registry"
	"company-brain/api/internal/interfaces/mcp/server"
	"company-brain/api/internal/shared/types"
	"github.com/google/uuid"
)

// KnowledgeDeps are the real services behind the MCP tools. Every tool reads
// or writes the caller's actual workspace data through the shared read rule
// (access.DocReadPredicate) — there is no simulated data anywhere in MCP.
type KnowledgeDeps struct {
	// Knowledge serves search, fetch, listing and sources (*knowledgeapi.Service).
	Knowledge KnowledgeReader
	// Analysis adds an item's AI summary to read_document (optional).
	Analysis    repositories.AIAnalysisResultRepository
	Answer      *appsearch.AnswerService
	Portability *portability.Service
	// Access resolves the token user's membership roles (*access.Checker).
	Access DocAccess
	// Audit records knowledge exports (satisfied by *platform.AuditService).
	Audit AuditLogger
	// Billing refuses ask_knowledge when the workspace is out of coins.
	Billing BalanceChecker
	// Capture backs capture_note / capture_url (write scope); nil disables them.
	Capture *Capture
	Log     *slog.Logger
}

// KnowledgeReader is the read side the tools use (*knowledgeapi.Service).
type KnowledgeReader interface {
	Search(ctx context.Context, caller access.Caller, query string, f knowledgeapi.Filters, limit int) ([]*knowledgeapi.Hit, error)
	Fetch(ctx context.Context, caller access.Caller, id string, offset, maxChars int) (*knowledgeapi.Content, error)
	ListDocuments(ctx context.Context, caller access.Caller, f knowledgeapi.Filters, limit, offset int) (*knowledgeapi.ListPage, error)
	ListSources(ctx context.Context, caller access.Caller) ([]*knowledgeapi.Source, error)
}

// DocAccess is the shared read rule (*access.Checker): it resolves the
// roles a token user holds in the token's workspace and re-checks every id a
// tool is about to return.
type DocAccess interface {
	ReadableDocs(ctx context.Context, caller access.Caller, docIDs []string) (map[string]bool, error)
	ResolveRoles(ctx context.Context, orgID, userID uuid.UUID) ([]uuid.UUID, error)
}

// readable re-applies the read rule (access.Checker.ReadableDocs) to ids
// the knowledge service returned. The service's SQL already composes
// access.DocReadPredicate; this second, independent check means no MCP read
// path depends on a single query being right. Without Access wired every
// id passes (unit tests); production always wires it.
func readable(ctx context.Context, deps KnowledgeDeps, caller access.Caller, ids []string) (map[string]bool, error) {
	out := make(map[string]bool, len(ids))
	if deps.Access == nil {
		for _, id := range ids {
			out[id] = true
		}
		return out, nil
	}
	if len(ids) == 0 {
		return out, nil
	}
	return deps.Access.ReadableDocs(ctx, caller, ids)
}

// BalanceChecker is the coin balance (*billing.Service).
type BalanceChecker interface {
	Balance(ctx context.Context, orgID uuid.UUID) (int64, error)
}

// AuditLogger is the audit sink (same shape as middleware.AuditSink).
type AuditLogger interface {
	Log(ctx context.Context, action, resourceType, resourceID string, before, after map[string]interface{}, outcome string, durationMs int, r *http.Request)
}

func mcpLog(deps KnowledgeDeps) *slog.Logger {
	if deps.Log != nil {
		return deps.Log
	}
	return slog.Default()
}

// mcpCaller is the session's reader for access.DocReadPredicate. Token
// sessions carry no roles, so they are derived once per request from the
// user's membership in the token's workspace and cached on the session
// ("role_ids") so role-based label grants apply.
func mcpCaller(ctx context.Context, deps KnowledgeDeps) (access.Caller, error) {
	sess, ok := server.SessionFromContext(ctx)
	if !ok || sess.OrganizationID == uuid.Nil {
		return access.Caller{}, fmt.Errorf("authenticated workspace required")
	}
	if _, has := sess.GetMetadata("role_ids"); !has && deps.Access != nil && sess.UserID != uuid.Nil {
		roles, err := deps.Access.ResolveRoles(ctx, sess.OrganizationID, sess.UserID)
		if err != nil {
			return access.Caller{}, err
		}
		sess.SetMetadata("role_ids", roles)
	}
	var roleIDs []uuid.UUID
	if v, ok := sess.GetMetadata("role_ids"); ok {
		roleIDs, _ = v.([]uuid.UUID)
	}
	c := access.Caller{OrgID: sess.OrganizationID.String(), RoleIDs: access.RoleStrings(roleIDs)}
	if sess.UserID != uuid.Nil {
		c.UserID = sess.UserID.String()
	}
	return c, nil
}

func logCall(deps KnowledgeDeps, c access.Caller, tool string, attrs ...any) {
	mcpLog(deps).Info("mcp tool call", append([]any{"tool", tool, "workspace_id", c.OrgID, "actor_id", c.UserID}, attrs...)...)
}

// --- argument helpers -------------------------------------------------------

func argString(args map[string]interface{}, key string) string {
	s, _ := args[key].(string)
	return strings.TrimSpace(s)
}

// argStrings reads a set-valued filter. Models emit a one-element list far more
// often than they emit a bare string, but they do both, so accept either; a
// comma-separated string is also read as a set, because that is how a caller
// reading the tool description tends to write it.
func argStrings(args map[string]interface{}, key string) []string {
	switch v := args[key].(type) {
	case []interface{}:
		out := make([]string, 0, len(v))
		for _, item := range v {
			if s, ok := item.(string); ok {
				if s = strings.TrimSpace(s); s != "" {
					out = append(out, s)
				}
			}
		}
		return out
	case []string:
		return v
	case string:
		out := []string{}
		for _, part := range strings.Split(v, ",") {
			if part = strings.TrimSpace(part); part != "" {
				out = append(out, part)
			}
		}
		return out
	}
	return nil
}

func argInt(args map[string]interface{}, key string) int {
	switch v := args[key].(type) {
	case float64:
		return int(v)
	case string:
		var n int
		_, _ = fmt.Sscanf(v, "%d", &n)
		return n
	}
	return 0
}

func argTime(args map[string]interface{}, key string) (*time.Time, error) {
	s := argString(args, key)
	if s == "" {
		return nil, nil
	}
	for _, layout := range []string{time.RFC3339, "2006-01-02"} {
		if t, err := time.Parse(layout, s); err == nil {
			return &t, nil
		}
	}
	return nil, fmt.Errorf("%s must be a date (YYYY-MM-DD) or RFC 3339 timestamp", key)
}

func argFilters(args map[string]interface{}) (knowledgeapi.Filters, error) {
	f := knowledgeapi.Filters{
		Source:          argString(args, "source"),
		SpaceID:         argString(args, "space_id"),
		SourceTypes:     argStrings(args, "source_type"),
		SourceProviders: argStrings(args, "source_provider"),
		MimeTypes:       argStrings(args, "mime_type"),
		Tags:            argStrings(args, "tag"),
		OwnerIDs:        argStrings(args, "owner_id"),
		Visibility:      argStrings(args, "visibility"),
	}
	var err error
	if f.Since, err = argTime(args, "since"); err != nil {
		return f, err
	}
	if f.Until, err = argTime(args, "until"); err != nil {
		return f, err
	}
	// An end date means "through that day".
	if f.Until != nil && len(argString(args, "until")) == len("2006-01-02") {
		t := f.Until.Add(24*time.Hour - time.Nanosecond)
		f.Until = &t
	}
	return f, nil
}

// typedFilterProps are the filters that reach the retrieval arms themselves,
// so the best-N is computed inside the slice the caller asked for. They are
// named "typed" because each one matches exactly one column; the loose
// `source` in filterProps is a convenience that spans three, and therefore
// cannot be pushed into an arm's predicate.
var typedFilterProps = map[string]interface{}{
	"space_id":        map[string]interface{}{"type": "string", "description": "Only items in this space (UUID)"},
	"source_type":     stringArrayProp("Only items of this kind (upload, note, link, meeting, voice, photo, import, connector)"),
	"source_provider": stringArrayProp("Only items synced from this provider (slack, google_drive, notion, github…)"),
	"mime_type":       stringArrayProp("Only items of this MIME type (e.g. application/pdf)"),
	"tag":             stringArrayProp("Only items carrying every one of these tags"),
	"owner_id":        stringArrayProp("Only items saved by this user (UUID)"),
	"visibility":      stringArrayProp("Only items with this visibility (workspace, private)"),
	"since":           map[string]interface{}{"type": "string", "description": "Only items changed on or after this date (YYYY-MM-DD or RFC 3339)"},
	"until":           map[string]interface{}{"type": "string", "description": "Only items changed on or before this date (YYYY-MM-DD or RFC 3339)"},
}

// filterProps adds the loose `source` convenience to the typed set.
var filterProps = func() map[string]interface{} {
	all := map[string]interface{}{
		"source": map[string]interface{}{"type": "string",
			"description": "Only items from this provider (e.g. slack, google_drive, notion, github) or of this kind (upload, note, link, meeting, voice, photo, import)"},
	}
	for k, v := range typedFilterProps {
		all[k] = v
	}
	return all
}()

func stringArrayProp(description string) map[string]interface{} {
	return map[string]interface{}{
		"type":        "array",
		"items":       map[string]interface{}{"type": "string"},
		"description": description,
	}
}

func schema(required []string, props map[string]interface{}, extra ...map[string]interface{}) map[string]interface{} {
	all := map[string]interface{}{}
	for k, v := range props {
		all[k] = v
	}
	for _, e := range extra {
		for k, v := range e {
			all[k] = v
		}
	}
	s := map[string]interface{}{"type": "object", "properties": all, "additionalProperties": false}
	if len(required) > 0 {
		s["required"] = required
	}
	return s
}

func readOnly(title string) *registry.ToolAnnotations {
	return &registry.ToolAnnotations{Title: title, ReadOnlyHint: true, IdempotentHint: true}
}

func notFound(err error) error {
	if errors.Is(err, knowledgeapi.ErrNotFound) {
		return fmt.Errorf("document not found (it does not exist, was deleted, or this token's owner cannot read it)")
	}
	return err
}

// RegisterKnowledgeTools registers the real, workspace-scoped knowledge tools.
// Every handler takes its tenant and reader from the session (never from
// tool arguments), so a client cannot reach across workspaces or readers.
func RegisterKnowledgeTools(r *registry.ToolRegistry, deps KnowledgeDeps) {
	if deps.Knowledge != nil {
		registerReadTools(r, deps)
	}
	registerAskExport(r, deps)
	if deps.Capture != nil {
		registerCaptureTools(r, deps)
	}
}

func registerReadTools(r *registry.ToolRegistry, deps KnowledgeDeps) {
	// search — ChatGPT connector shape: {"results":[{id,title,url,...}]}.
	r.Register(registry.Tool{
		Name:  "search",
		Title: "Search knowledge",
		Description: "Search the workspace's knowledge (documents, notes, links, meetings, synced sources) with hybrid keyword + semantic retrieval. " +
			"Returns {\"results\":[{id,title,url,text,score,source,...}]} ranked best first, one entry per item; `text` is the best-matching passage. " +
			"Use fetch with a result id to read the full item. No answer is generated and no coins are spent.",
		InputSchema: schema([]string{"query"}, map[string]interface{}{
			"query": map[string]interface{}{"type": "string", "description": "What to look for (keywords or a natural-language question)"},
			"limit": map[string]interface{}{"type": "integer", "minimum": 1, "maximum": 50, "description": "Maximum results (default 10)"},
		}, filterProps),
		Annotations: readOnly("Search knowledge"),
		Handler: func(ctx context.Context, args map[string]interface{}) (interface{}, error) {
			caller, err := mcpCaller(ctx, deps)
			if err != nil {
				return nil, err
			}
			f, err := argFilters(args)
			if err != nil {
				return nil, err
			}
			hits, err := deps.Knowledge.Search(ctx, caller, argString(args, "query"), f, argInt(args, "limit"))
			if err != nil {
				return nil, err
			}
			ids := make([]string, 0, len(hits))
			for _, h := range hits {
				ids = append(ids, h.ID)
			}
			ok, err := readable(ctx, deps, caller, ids)
			if err != nil {
				return nil, err
			}
			kept := hits[:0]
			for _, h := range hits {
				if ok[h.ID] {
					kept = append(kept, h)
				}
			}
			hits = kept
			logCall(deps, caller, "search", "results", len(hits))
			results := make([]map[string]interface{}, 0, len(hits))
			for _, h := range hits {
				results = append(results, map[string]interface{}{
					"id": h.ID, "title": h.Title, "url": h.URL, "text": h.Snippet, "score": h.Score,
					"source":     sourceLabel(h.Provenance),
					"source_url": h.Provenance.SourceURL,
					"updated_at": h.UpdatedAt,
					"created_at": h.CreatedAt,
				})
			}
			return jsonText(map[string]interface{}{"results": results})
		},
	})

	// fetch — ChatGPT connector shape: {id,title,text,url,metadata}.
	r.Register(registry.Tool{
		Name:  "fetch",
		Title: "Fetch an item",
		Description: "Read one knowledge item in full by id (from search or list_documents). Returns {id,title,text,url,summary,metadata}; " +
			"summary is the item's AI summary when one exists. metadata carries provenance (source, author, dates) and paging: " +
			"when metadata.truncated is true, call again with offset = metadata.next_offset.",
		InputSchema: schema([]string{"id"}, map[string]interface{}{
			"id":        map[string]interface{}{"type": "string", "description": "The item id"},
			"offset":    map[string]interface{}{"type": "integer", "minimum": 0, "description": "Character offset to start from (default 0)"},
			"max_chars": map[string]interface{}{"type": "integer", "minimum": 1000, "maximum": 200000, "description": "Maximum characters to return (default 100000)"},
		}),
		Annotations: readOnly("Fetch an item"),
		Handler: func(ctx context.Context, args map[string]interface{}) (interface{}, error) {
			caller, err := mcpCaller(ctx, deps)
			if err != nil {
				return nil, err
			}
			id := argString(args, "id")
			if id == "" {
				id = argString(args, "document_id")
			}
			c, err := fetchReadable(ctx, deps, caller, id, argInt(args, "offset"), argInt(args, "max_chars"))
			if err != nil {
				return nil, notFound(err)
			}
			logCall(deps, caller, "fetch", "document_id", c.ID)
			out := fetchShape(c)
			if deps.Analysis != nil {
				if a, err := deps.Analysis.GetByDocument(ctx, c.ID); err == nil && a != nil {
					out["summary"] = a.Summary
				}
			}
			return jsonText(out)
		},
	})

	r.Register(registry.Tool{
		Name:  "list_documents",
		Title: "List items",
		Description: "List knowledge items newest first, optionally filtered by source, space or date. " +
			"Returns {documents:[{id,title,url,status,sensitivity,visibility,created_at,updated_at,provenance}], has_more, next_offset}.",
		InputSchema: schema(nil, map[string]interface{}{
			"limit":  map[string]interface{}{"type": "integer", "minimum": 1, "maximum": 100, "description": "Page size (default 20)"},
			"offset": map[string]interface{}{"type": "integer", "minimum": 0, "description": "Items to skip (use next_offset from the previous page)"},
		}, filterProps),
		Annotations: readOnly("List items"),
		Handler: func(ctx context.Context, args map[string]interface{}) (interface{}, error) {
			caller, err := mcpCaller(ctx, deps)
			if err != nil {
				return nil, err
			}
			f, err := argFilters(args)
			if err != nil {
				return nil, err
			}
			page, err := deps.Knowledge.ListDocuments(ctx, caller, f, argInt(args, "limit"), argInt(args, "offset"))
			if err != nil {
				return nil, err
			}
			if err := filterPage(ctx, deps, caller, page); err != nil {
				return nil, err
			}
			logCall(deps, caller, "list_documents", "count", len(page.Documents))
			return jsonText(page)
		},
	})

	// read_document is kept for clients configured before fetch existed.
	r.Register(registry.Tool{
		Name:        "read_document",
		Title:       "Read an item (legacy)",
		Description: "Read a knowledge item by document_id: its AI summary (when available) and extracted content. Prefer fetch.",
		InputSchema: schema([]string{"document_id"}, map[string]interface{}{
			"document_id": map[string]interface{}{"type": "string", "description": "The item id"},
		}),
		Annotations: readOnly("Read an item"),
		Handler: func(ctx context.Context, args map[string]interface{}) (interface{}, error) {
			caller, err := mcpCaller(ctx, deps)
			if err != nil {
				return nil, err
			}
			c, err := fetchReadable(ctx, deps, caller, argString(args, "document_id"), 0, 0)
			if err != nil {
				return nil, notFound(err)
			}
			logCall(deps, caller, "read_document", "document_id", c.ID)
			out := map[string]interface{}{"id": c.ID, "title": c.Title, "status": c.Status, "url": c.URL, "content": c.Text,
				"truncated": c.Truncated, "provenance": c.Provenance}
			if c.Provenance.SourceURL != "" {
				out["source_url"] = c.Provenance.SourceURL
			}
			if deps.Analysis != nil {
				if a, err := deps.Analysis.GetByDocument(ctx, c.ID); err == nil && a != nil {
					out["summary"] = a.Summary
				}
			}
			return jsonText(out)
		},
	})

	r.Register(registry.Tool{
		Name:  "list_sources",
		Title: "List connected sources",
		Description: "List the workspace's connected sources (Slack, Google Drive, Notion, GitHub…) with sync status: state, last sync, " +
			"last error, consecutive failures and how many of its items this token can read.",
		InputSchema: schema(nil, map[string]interface{}{}),
		Annotations: readOnly("List connected sources"),
		Handler: func(ctx context.Context, args map[string]interface{}) (interface{}, error) {
			caller, err := mcpCaller(ctx, deps)
			if err != nil {
				return nil, err
			}
			srcs, err := deps.Knowledge.ListSources(ctx, caller)
			if err != nil {
				return nil, err
			}
			logCall(deps, caller, "list_sources", "count", len(srcs))
			return jsonText(map[string]interface{}{"sources": srcs})
		},
	})
}

// fetchReadable is Knowledge.Fetch behind the independent read-rule check.
func fetchReadable(ctx context.Context, deps KnowledgeDeps, caller access.Caller, id string, offset, max int) (*knowledgeapi.Content, error) {
	c, err := deps.Knowledge.Fetch(ctx, caller, id, offset, max)
	if err != nil {
		return nil, err
	}
	ok, err := readable(ctx, deps, caller, []string{c.ID})
	if err != nil {
		return nil, err
	}
	if !ok[c.ID] {
		return nil, knowledgeapi.ErrNotFound
	}
	return c, nil
}

// filterPage drops any listed document the read rule refuses.
func filterPage(ctx context.Context, deps KnowledgeDeps, caller access.Caller, page *knowledgeapi.ListPage) error {
	ids := make([]string, 0, len(page.Documents))
	for _, d := range page.Documents {
		ids = append(ids, d.ID)
	}
	ok, err := readable(ctx, deps, caller, ids)
	if err != nil {
		return err
	}
	kept := page.Documents[:0]
	for _, d := range page.Documents {
		if ok[d.ID] {
			kept = append(kept, d)
		}
	}
	page.Documents = kept
	return nil
}

func sourceLabel(p knowledgeapi.Provenance) string {
	if p.Provider != "" {
		return p.Provider
	}
	return p.SourceType
}

func fetchShape(c *knowledgeapi.Content) map[string]interface{} {
	meta := map[string]interface{}{
		"source":       sourceLabel(c.Provenance),
		"source_type":  c.Provenance.SourceType,
		"status":       c.Status,
		"sensitivity":  c.Sensitivity,
		"visibility":   c.Visibility,
		"created_at":   c.CreatedAt,
		"updated_at":   c.UpdatedAt,
		"offset":       c.Offset,
		"total_chars":  c.TotalChars,
		"truncated":    c.Truncated,
		"tags":         c.Tags,
		"space_id":     c.SpaceID,
		"connection":   c.Provenance.ConnectionName,
		"author":       c.Provenance.Author,
		"source_url":   c.Provenance.SourceURL,
		"source_dated": c.Provenance.SourceUpdated,
	}
	if c.Truncated {
		meta["next_offset"] = c.NextOffset
	}
	return map[string]interface{}{"id": c.ID, "title": c.Title, "text": c.Text, "url": c.URL, "metadata": meta}
}

func registerAskExport(r *registry.ToolRegistry, deps KnowledgeDeps) {
	r.Register(registry.Tool{
		Name:  "ask_knowledge",
		Title: "Ask Breno",
		Description: "Ask a natural-language question; Breno answers from the workspace's knowledge with citations " +
			"({answer, confidence, citations:[{document_id,title,url,text}]}). Spends workspace coins — use search/fetch for plain lookups.",
		InputSchema: schema([]string{"question"}, map[string]interface{}{
			"question": map[string]interface{}{"type": "string", "description": "The question to answer from the knowledge base"},
		}, typedFilterProps),
		Annotations: &registry.ToolAnnotations{Title: "Ask Breno", ReadOnlyHint: true},
		Handler: func(ctx context.Context, args map[string]interface{}) (interface{}, error) {
			question := argString(args, "question")
			if question == "" {
				return nil, fmt.Errorf("a question is required")
			}
			if deps.Answer == nil {
				return nil, fmt.Errorf("answer service not configured")
			}
			caller, err := mcpCaller(ctx, deps)
			if err != nil {
				return nil, err
			}
			orgID, _ := uuid.Parse(caller.OrgID)
			if deps.Billing != nil {
				if bal, err := deps.Billing.Balance(ctx, orgID); err == nil && bal < 1 {
					return nil, fmt.Errorf("this workspace is out of coins — buy more in Breno to keep asking (search and fetch stay free)")
				}
			}
			logCall(deps, caller, "ask_knowledge")
			// Filters narrow what the answer may be grounded in, and they are
			// applied inside each arm — so the passages the model sees are the
			// best ones *within* the slice the caller asked for, not the best
			// overall with the rest struck out.
			filters, err := argFilters(args)
			if err != nil {
				return nil, err
			}
			// Pin the token's reader: every seam of the answer pipeline
			// (arms, catalog, memory, graph, citations) applies its access.
			askCtx := access.WithCaller(ctx, caller)
			if uid, err := uuid.Parse(caller.UserID); err == nil {
				askCtx = memDomain.WithViewer(askCtx, uid)
			}
			entry, candidates, err := deps.Answer.Ask(askCtx, caller.OrgID, question, "hybrid", "", "", filters.Domain(), caller.UserID, "")
			if err != nil {
				return nil, err
			}
			citations := make([]map[string]interface{}, 0, 5)
			seen := map[string]bool{}
			for _, c := range candidates {
				if len(citations) >= 5 {
					break
				}
				cite := map[string]interface{}{"document_id": c.DocumentID, "text": knowledgeapi.Snippet(c.Text, question, 400)}
				if deps.Knowledge != nil && !seen[c.DocumentID] {
					seen[c.DocumentID] = true
					if d, err := fetchReadable(ctx, deps, caller, c.DocumentID, 0, 1000); err == nil {
						cite["title"], cite["url"] = d.Title, d.URL
					}
				}
				citations = append(citations, cite)
			}
			return jsonText(map[string]interface{}{
				"answer":     entry.Answer,
				"confidence": entry.Confidence,
				"citations":  citations,
			})
		},
	})

	r.Register(registry.Tool{
		Name:        "export_knowledge",
		Title:       "Export knowledge",
		Description: "Export the knowledge this token can read in the portable v2 format (all items, or selected ids). Small sets are returned inline with their text; large sets return an export job to poll. Audit-logged.",
		InputSchema: schema(nil, map[string]interface{}{
			"document_ids": map[string]interface{}{"type": "array", "items": map[string]interface{}{"type": "string"},
				"description": "Optional item ids to export; empty exports everything readable"},
		}),
		Annotations: readOnly("Export knowledge"),
		Handler: func(ctx context.Context, args map[string]interface{}) (interface{}, error) {
			if deps.Portability == nil {
				return nil, fmt.Errorf("portability service not configured")
			}
			caller, err := mcpCaller(ctx, deps)
			if err != nil {
				return nil, err
			}
			logCall(deps, caller, "export_knowledge")
			var ids []string
			if raw, ok := args["document_ids"].([]interface{}); ok {
				for _, v := range raw {
					if s, ok := v.(string); ok {
						ids = append(ids, s)
					}
				}
			}
			start := time.Now()
			// Everything readable, or the selected ids. Not "personal": a token
			// has always exported what its owner may read, and the read rule is
			// what bounds that.
			opts := portability.CollectOptions{Scope: portability.ScopeWorkspace, DocIDs: ids}
			snap, err := deps.Portability.Collect(ctx, caller, opts)
			if err != nil {
				auditExport(ctx, deps, caller, ids, 0, err, start)
				return nil, err
			}
			// Past the inline cap the result cannot be a tool message, so the
			// caller gets the thing that can hold it: a job to poll. The job
			// carries the same collection this call would have returned —
			// workspace scope, bounded by the read rule — which is why it is
			// admins and owners who can ask for one.
			if len(snap.Bundle.Items) > portability.MaxSyncItems {
				job, err := deps.Portability.EnqueueExport(ctx, caller, portability.ExportOptions{Scope: portability.ScopeWorkspace})
				auditExport(ctx, deps, caller, ids, len(snap.Bundle.Items), err, start)
				if errors.Is(err, portability.ErrNotWorkspaceManager) {
					return nil, fmt.Errorf("this selection has %d items, too many to return inline (%d max); ask a workspace admin to start an export job, or pass document_ids",
						len(snap.Bundle.Items), portability.MaxSyncItems)
				}
				if err != nil {
					return nil, err
				}
				return jsonText(map[string]interface{}{
					"export_job": map[string]interface{}{
						"id": job.ID, "status": job.Status,
						"poll":     "GET /api/v1/knowledge/exports/" + job.ID,
						"download": "GET /api/v1/knowledge/exports/" + job.ID + "/download",
					},
					"items": len(snap.Bundle.Items),
					"note":  "too many items to return inline; the archive is ready when the job completes",
				})
			}
			inline, err := portability.MarshalInline(ctx, snap)
			auditExport(ctx, deps, caller, ids, len(snap.Bundle.Items), err, start)
			if err != nil {
				return nil, err
			}
			return jsonText(inline)
		},
	})
}

// auditExport records an MCP knowledge export in the audit log (the REST
// export is covered by the route's audit middleware).
func auditExport(ctx context.Context, deps KnowledgeDeps, caller access.Caller, requested []string, count int, err error, start time.Time) {
	if deps.Audit == nil {
		return
	}
	outcome := "success"
	if err != nil {
		outcome = "failure"
	}
	orgID, _ := uuid.Parse(caller.OrgID)
	actorID, _ := uuid.Parse(caller.UserID)
	auditCtx := types.ToContext(ctx, &types.RequestContext{Identity: &types.Identity{UserID: actorID, OrganizationID: orgID}})
	deps.Audit.Log(auditCtx, "MCP export_knowledge", "knowledge", "", nil,
		map[string]interface{}{"requested_ids": requested, "exported": count, "via": "mcp"},
		outcome, int(time.Since(start).Milliseconds()), nil)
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
