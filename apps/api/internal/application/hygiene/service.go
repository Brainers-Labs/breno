// Package hygiene implements the P8 knowledge pruning job: the knowledge
// base must not accumulate garbage as it scales. Pruning is deliberately
// conservative — it removes only rows that can no longer influence answers
// and that carry no provenance duty:
//
//   - chunk embeddings orphaned by deleted evidence
//   - evidence (and its embeddings) of documents soft-deleted > graceDays ago
//   - REJECTED discovery/merge candidates older than graceDays (approved ones
//     are provenance for materialized edges/merges and are kept forever)
//
// Search history, reasoning traces, memories and temporal edges are never
// touched here: retention there is a compliance/learning concern, not litter.
package hygiene

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"company-brain/api/internal/infrastructure/database/postgres"
)

const graceDays = 30

// Report is one pruning pass's outcome. Every count is rows actually deleted.
type Report struct {
	OrphanedEmbeddings   int64     `json:"orphaned_embeddings"`
	DeletedDocEvidence   int64     `json:"deleted_doc_evidence"`
	DeletedDocEmbeddings int64     `json:"deleted_doc_embeddings"`
	StaleRelCandidates   int64     `json:"stale_rejected_relationship_candidates"`
	StaleMergeCandidates int64     `json:"stale_rejected_merge_candidates"`
	DurationMS           int64     `json:"duration_ms"`
	RanAt                time.Time `json:"ran_at"`
}

type Service struct {
	pg  *postgres.Client
	log *slog.Logger
}

func NewService(pg *postgres.Client, log *slog.Logger) *Service {
	return &Service{pg: pg, log: log}
}

// Run executes one pruning pass for a single org.
func (s *Service) Run(ctx context.Context, orgID string) (*Report, error) {
	t0 := time.Now()
	rep := &Report{RanAt: t0.UTC()}

	exec := func(dst *int64, name, sql string, args ...interface{}) error {
		tag, err := s.pg.Pool.Exec(ctx, sql, args...)
		if err != nil {
			return fmt.Errorf("hygiene: %s: %w", name, err)
		}
		*dst = tag.RowsAffected()
		return nil
	}

	// 1. Embeddings whose evidence row no longer exists.
	if err := exec(&rep.OrphanedEmbeddings, "orphaned embeddings", `
		DELETE FROM evidence_chunk_embeddings ce
		WHERE NOT EXISTS (SELECT 1 FROM evidence e WHERE e.id = ce.evidence_id)`); err != nil {
		return nil, err
	}

	// 2a. Embeddings of evidence under long-soft-deleted documents (before
	// the evidence itself goes, so nothing is orphaned mid-pass).
	if err := exec(&rep.DeletedDocEmbeddings, "deleted-doc embeddings", `
		DELETE FROM evidence_chunk_embeddings ce
		USING evidence e, documents d
		WHERE ce.evidence_id = e.id AND e.doc_id = d.id
		  AND d.org_id = $1 AND d.deleted_at IS NOT NULL
		  AND d.deleted_at < now() - make_interval(days => $2)`,
		orgID, graceDays); err != nil {
		return nil, err
	}

	// 2b. The evidence rows themselves.
	if err := exec(&rep.DeletedDocEvidence, "deleted-doc evidence", `
		DELETE FROM evidence e
		USING documents d
		WHERE e.doc_id = d.id
		  AND d.org_id = $1 AND d.deleted_at IS NOT NULL
		  AND d.deleted_at < now() - make_interval(days => $2)`,
		orgID, graceDays); err != nil {
		return nil, err
	}

	// 3. Rejected candidates past the grace window. Approved ones stay:
	// they are the provenance of materialized edges and merges.
	if err := exec(&rep.StaleRelCandidates, "stale rejected relationship candidates", `
		DELETE FROM relationship_candidates
		WHERE org_id = $1 AND status = 'rejected'
		  AND created_at < now() - make_interval(days => $2)`,
		orgID, graceDays); err != nil {
		return nil, err
	}
	if err := exec(&rep.StaleMergeCandidates, "stale rejected merge candidates", `
		DELETE FROM entity_merge_candidates
		WHERE org_id = $1 AND status = 'rejected'
		  AND created_at < now() - make_interval(days => $2)`,
		orgID, graceDays); err != nil {
		return nil, err
	}

	rep.DurationMS = time.Since(t0).Milliseconds()
	s.log.Info("knowledge hygiene pass completed",
		"org_id", orgID,
		"orphaned_embeddings", rep.OrphanedEmbeddings,
		"deleted_doc_evidence", rep.DeletedDocEvidence,
		"deleted_doc_embeddings", rep.DeletedDocEmbeddings,
		"stale_rel_candidates", rep.StaleRelCandidates,
		"stale_merge_candidates", rep.StaleMergeCandidates,
		"duration_ms", rep.DurationMS)
	return rep, nil
}

// RunAll sweeps every org (the scheduled path). Per-org failures are logged
// and skipped so one tenant cannot block the sweep.
func (s *Service) RunAll(ctx context.Context) {
	rows, err := s.pg.Pool.Query(ctx, `SELECT id FROM organizations WHERE deleted_at IS NULL`)
	if err != nil {
		s.log.Error("hygiene sweep: list orgs", "error", err)
		return
	}
	defer rows.Close()
	var orgs []string
	for rows.Next() {
		var id string
		if rows.Scan(&id) == nil {
			orgs = append(orgs, id)
		}
	}
	for _, org := range orgs {
		if _, err := s.Run(ctx, org); err != nil {
			s.log.Error("hygiene sweep failed for org", "org_id", org, "error", err)
		}
	}
}

// StartScheduler prunes every interval until ctx is cancelled.
func (s *Service) StartScheduler(ctx context.Context, interval time.Duration) {
	go func() {
		t := time.NewTicker(interval)
		defer t.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-t.C:
				s.RunAll(ctx)
			}
		}
	}()
	s.log.Info("knowledge hygiene scheduler started", "interval", interval.String())
}
