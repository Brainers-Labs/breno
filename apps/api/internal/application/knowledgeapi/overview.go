package knowledgeapi

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"company-brain/api/internal/governance/access"
)

// Overview is the Home page: whether this caller's knowledge is safe, current
// and portable. Every figure is computed here, on the server, from the
// database and under the shared read rule — the same one search, export and
// the MCP tools use — so the page can never show a count the caller could not
// also reach by reading. Nothing is estimated and nothing is cached.
type Overview struct {
	Items      ItemCounts      `json:"items"`
	Sources    SourceSummary   `json:"sources"`
	LastExport *ExportSummary  `json:"last_export"`
	Recent     []*DocumentInfo `json:"recent"`
}

// ItemCounts counts the readable, non-deleted items.
type ItemCounts struct {
	Total int `json:"total"`
	// Processing are items still being read (anything not completed or failed).
	Processing int `json:"processing"`
	// Failed are items whose processing failed. They stay in the library.
	Failed         int `json:"failed"`
	AddedLast7Days int `json:"added_last_7_days"`
}

// SourceSummary summarises the workspace's connected sources.
type SourceSummary struct {
	Total         int               `json:"total"`
	NeedAttention int               `json:"need_attention"`
	LastSyncAt    *time.Time        `json:"last_sync_at,omitempty"`
	Attention     []AttentionSource `json:"attention"`
}

// AttentionSource is a source that is not syncing cleanly, and why.
type AttentionSource struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Provider string `json:"provider"`
	Reason   string `json:"reason"`
}

// ExportSummary is the caller's own most recent finished export.
type ExportSummary struct {
	ID         string     `json:"id"`
	Scope      string     `json:"scope"`
	ItemCount  int        `json:"item_count"`
	FinishedAt time.Time  `json:"finished_at"`
	ExpiresAt  *time.Time `json:"expires_at,omitempty"`
	// Downloadable is false once the archive has been swept (status expired).
	Downloadable bool `json:"downloadable"`
}

const overviewRecent = 5

// Overview builds the Home figures for one caller.
func (s *Service) Overview(ctx context.Context, caller access.Caller) (*Overview, error) {
	o := &Overview{Sources: SourceSummary{Attention: []AttentionSource{}}}
	pctx := scoped(ctx, caller.OrgID)

	read := access.DocReadPredicate("d", 2, 3)
	err := s.pg.Pool.QueryRow(pctx, `
		SELECT COUNT(*),
		       COUNT(*) FILTER (WHERE d.status NOT IN ('completed', 'failed')),
		       COUNT(*) FILTER (WHERE d.status = 'failed'),
		       COUNT(*) FILTER (WHERE d.created_at >= now() - interval '7 days')
		FROM documents d
		WHERE d.org_id = $1::uuid AND d.deleted_at IS NULL AND `+read,
		caller.OrgID, caller.UserArg(), caller.RolesArg(),
	).Scan(&o.Items.Total, &o.Items.Processing, &o.Items.Failed, &o.Items.AddedLast7Days)
	if err != nil {
		return nil, fmt.Errorf("overview items: %w", err)
	}

	srcs, err := s.ListSources(ctx, caller)
	if err != nil {
		return nil, fmt.Errorf("overview sources: %w", err)
	}
	o.Sources.Total = len(srcs)
	for _, src := range srcs {
		if src.LastSyncAt != nil && (o.Sources.LastSyncAt == nil || src.LastSyncAt.After(*o.Sources.LastSyncAt)) {
			t := *src.LastSyncAt
			o.Sources.LastSyncAt = &t
		}
		if reason := attentionReason(src); reason != "" {
			o.Sources.Attention = append(o.Sources.Attention, AttentionSource{
				ID: src.ID, Name: src.Name, Provider: src.Provider, Reason: reason,
			})
		}
	}
	o.Sources.NeedAttention = len(o.Sources.Attention)

	// The caller's own exports only: an export is a copy of what they can
	// read, and another member's archive is not theirs to see.
	var ex ExportSummary
	var status string
	err = s.pg.Pool.QueryRow(pctx, `
		SELECT id::text, scope, item_count, finished_at, expires_at, status
		FROM export_jobs
		WHERE org_id = $1::uuid AND requested_by = $2::uuid
		  AND status IN ('completed', 'expired') AND finished_at IS NOT NULL
		ORDER BY finished_at DESC LIMIT 1`,
		caller.OrgID, caller.UserID,
	).Scan(&ex.ID, &ex.Scope, &ex.ItemCount, &ex.FinishedAt, &ex.ExpiresAt, &status)
	switch {
	case err == nil:
		ex.Downloadable = status == "completed" && (ex.ExpiresAt == nil || ex.ExpiresAt.After(time.Now()))
		o.LastExport = &ex
	case errors.Is(err, pgx.ErrNoRows):
	default:
		return nil, fmt.Errorf("overview export: %w", err)
	}

	page, err := s.ListDocuments(ctx, caller, Filters{}, overviewRecent, 0)
	if err != nil {
		return nil, fmt.Errorf("overview recent: %w", err)
	}
	o.Recent = page.Documents
	return o, nil
}

// attentionReason says why a source needs attention, or "" when it is syncing
// cleanly. A disabled source is the owner's choice, not a fault.
func attentionReason(src *Source) string {
	if !src.Enabled || src.State == "Disabled" {
		return ""
	}
	switch src.State {
	case "Expired":
		return "Sign-in expired. Reconnect it."
	case "Error":
		return "Connection error."
	case "RateLimited":
		return "Rate limited by the provider."
	}
	switch src.LastJobState {
	case "Failed", "TimedOut":
		return "The last sync failed."
	case "PartiallyFailed":
		return "The last sync partly failed."
	}
	if src.SyncFailures > 0 {
		return "Recent syncs failed."
	}
	return ""
}
