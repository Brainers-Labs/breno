package graph

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"company-brain/api/internal/infrastructure/database/postgres"
	"github.com/google/uuid"
)

// NameEmbedder embeds short entity names for semantic merge-candidate
// generation. Satisfied by the search embedding provider.
type NameEmbedder interface {
	GenerateEmbedding(ctx context.Context, text string) ([]float64, error)
}

// DiscoveryReport summarizes one discovery pass.
type DiscoveryReport struct {
	RelationshipProposals int `json:"relationship_proposals"`
	EmbeddingsComputed    int `json:"embeddings_computed"`
	EmbeddingMergePairs   int `json:"embedding_merge_pairs"`
}

// DiscoveryService proposes NEW knowledge for human review (P4.5):
//
//  1. Relationship candidates: canonical pairs co-mentioned in the same
//     chunk ≥minCooccurrence times with no existing edge. Approval
//     materializes a real edge anchored to an actual co-mentioned mention
//     pair — provenance intact, nothing silently created.
//  2. Embedding merge candidates: canonical pairs whose NAME embeddings are
//     close but whose spellings are too different for trigram ("K8s" ↔
//     "Kubernetes"), queued into the 035 merge queue with method='embedding'.
type DiscoveryService struct {
	pg       *postgres.Client
	embedder NameEmbedder
	log      *slog.Logger
}

const (
	minCooccurrence        = 2
	embeddingMergeSimFloor = 0.80
)

func NewDiscoveryService(pg *postgres.Client, embedder NameEmbedder, log *slog.Logger) *DiscoveryService {
	return &DiscoveryService{pg: pg, embedder: embedder, log: log}
}

// Discover runs one pass for the org. Idempotent: existing candidates are
// left untouched (ON CONFLICT DO NOTHING), decided ones never re-propose.
func (s *DiscoveryService) Discover(ctx context.Context, orgID string) (*DiscoveryReport, error) {
	report := &DiscoveryReport{}

	// 1. Co-occurrence relationship proposals.
	tag, err := s.pg.Pool.Exec(ctx, `
		WITH cooc AS (
			SELECT LEAST(a.canonical_id, b.canonical_id)   AS ca,
			       GREATEST(a.canonical_id, b.canonical_id) AS cb,
			       count(*)                                  AS n,
			       (array_agg(a.id))[1]                      AS anchor_a,
			       (array_agg(b.id))[1]                      AS anchor_b
			FROM ai_entities a
			JOIN ai_entities b
			  ON a.doc_id = b.doc_id AND a.chunk_id = b.chunk_id
			 AND a.canonical_id < b.canonical_id
			JOIN documents d ON d.id = a.doc_id
			WHERE d.org_id = $1
			  AND a.canonical_id IS NOT NULL AND b.canonical_id IS NOT NULL
			GROUP BY 1, 2
			HAVING count(*) >= $2
		)
		INSERT INTO relationship_candidates
			(org_id, canonical_a, canonical_b, cooccurrence_count, anchor_mention_a, anchor_mention_b)
		SELECT $1, c.ca, c.cb, c.n, c.anchor_a, c.anchor_b
		FROM cooc c
		JOIN canonical_entities ea ON ea.id = c.ca AND ea.merged_into IS NULL
		JOIN canonical_entities eb ON eb.id = c.cb AND eb.merged_into IS NULL
		WHERE NOT EXISTS (
			SELECT 1
			FROM ai_relationships rel
			JOIN ai_entities fa ON fa.id = rel.from_entity_id
			JOIN ai_entities ta ON ta.id = rel.to_entity_id
			WHERE rel.valid_to IS NULL
			  AND ((fa.canonical_id = c.ca AND ta.canonical_id = c.cb)
			    OR (fa.canonical_id = c.cb AND ta.canonical_id = c.ca))
		)
		ON CONFLICT (canonical_a, canonical_b) DO NOTHING`, orgID, minCooccurrence)
	if err != nil {
		return nil, fmt.Errorf("discovery: co-occurrence pass: %w", err)
	}
	report.RelationshipProposals = int(tag.RowsAffected())

	// 2. Embed canonical names that lack a vector (bounded per pass).
	rows, err := s.pg.Pool.Query(ctx, `
		SELECT id, canonical_name FROM canonical_entities
		WHERE org_id = $1 AND merged_into IS NULL AND name_embedding IS NULL
		LIMIT 40`, orgID) // bounded: keeps the pass inside the HTTP timeout; passes are idempotent and cumulative
	if err != nil {
		return nil, fmt.Errorf("discovery: list unembedded: %w", err)
	}
	type pair struct{ id, name string }
	var todo []pair
	for rows.Next() {
		var p pair
		if rows.Scan(&p.id, &p.name) == nil {
			todo = append(todo, p)
		}
	}
	rows.Close()
	for _, p := range todo {
		vec, err := s.embedder.GenerateEmbedding(ctx, p.name)
		if err != nil {
			s.log.Warn("discovery: name embedding failed", "name", p.name, "error", err)
			continue
		}
		lit := vectorLiteral(vec)
		if _, err := s.pg.Pool.Exec(ctx, `
			UPDATE canonical_entities SET name_embedding = $2::vector WHERE id = $1`, p.id, lit); err == nil {
			report.EmbeddingsComputed++
		}
	}

	// 3. Embedding merge candidates: same type, cosine similarity ≥ floor,
	// not already queued/decided in the 035 merge queue.
	tag2, err := s.pg.Pool.Exec(ctx, `
		INSERT INTO entity_merge_candidates (org_id, canonical_a, canonical_b, similarity, method)
		SELECT $1, LEAST(a.id, b.id), GREATEST(a.id, b.id),
		       1 - (a.name_embedding <=> b.name_embedding), 'embedding'
		FROM canonical_entities a
		JOIN canonical_entities b
		  ON a.org_id = b.org_id AND a.entity_type = b.entity_type AND a.id < b.id
		WHERE a.org_id = $1
		  AND a.merged_into IS NULL AND b.merged_into IS NULL
		  AND a.name_embedding IS NOT NULL AND b.name_embedding IS NOT NULL
		  AND 1 - (a.name_embedding <=> b.name_embedding) >= $2
		ON CONFLICT (canonical_a, canonical_b) DO NOTHING`, orgID, embeddingMergeSimFloor)
	if err != nil {
		return nil, fmt.Errorf("discovery: embedding merge pass: %w", err)
	}
	report.EmbeddingMergePairs = int(tag2.RowsAffected())

	s.log.Info("discovery pass complete", "org", orgID,
		"relationship_proposals", report.RelationshipProposals,
		"name_embeddings", report.EmbeddingsComputed,
		"embedding_merge_pairs", report.EmbeddingMergePairs)
	return report, nil
}

// RelationshipCandidate is one pending proposal for review.
type RelationshipCandidate struct {
	ID           string    `json:"id"`
	NameA        string    `json:"entity_a"`
	NameB        string    `json:"entity_b"`
	Cooccurrence int       `json:"cooccurrence_count"`
	ProposedType string    `json:"proposed_type"`
	CreatedAt    time.Time `json:"created_at"`
}

func (s *DiscoveryService) ListPending(ctx context.Context, orgID string, limit int) ([]*RelationshipCandidate, error) {
	rows, err := s.pg.Pool.Query(ctx, `
		SELECT r.id, a.canonical_name, b.canonical_name, r.cooccurrence_count, r.proposed_type, r.created_at
		FROM relationship_candidates r
		JOIN canonical_entities a ON a.id = r.canonical_a
		JOIN canonical_entities b ON b.id = r.canonical_b
		WHERE r.org_id = $1 AND r.status = 'pending'
		ORDER BY r.cooccurrence_count DESC
		LIMIT $2`, orgID, limit)
	if err != nil {
		return nil, fmt.Errorf("discovery: list pending: %w", err)
	}
	defer rows.Close()
	var out []*RelationshipCandidate
	for rows.Next() {
		var c RelationshipCandidate
		if err := rows.Scan(&c.ID, &c.NameA, &c.NameB, &c.Cooccurrence, &c.ProposedType, &c.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, &c)
	}
	return out, nil
}

// Decide approves (materializing a provenance-anchored edge) or rejects.
func (s *DiscoveryService) Decide(ctx context.Context, orgID, candidateID, decision, decidedBy string) error {
	if decision != "approve" && decision != "reject" {
		return fmt.Errorf("discovery: decision must be approve or reject")
	}

	tx, err := s.pg.Pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx) //nolint:errcheck

	var anchorA, anchorB, proposedType string
	if err := tx.QueryRow(ctx, `
		SELECT anchor_mention_a, anchor_mention_b, proposed_type
		FROM relationship_candidates
		WHERE id = $1 AND org_id = $2 AND status = 'pending'
		FOR UPDATE`, candidateID, orgID).Scan(&anchorA, &anchorB, &proposedType); err != nil {
		return fmt.Errorf("discovery: candidate not found or already decided: %w", err)
	}

	if decision == "approve" {
		// Materialize a real edge on the anchor mention pair. doc/job/chunk
		// come from the anchor so provenance resolves like any extracted edge.
		if _, err := tx.Exec(ctx, `
			INSERT INTO ai_relationships
				(id, doc_id, job_id, from_entity_id, to_entity_id, relation_type,
				 confidence_score, source_text, chunk_id, metadata, created_at, valid_from)
			SELECT $1, a.doc_id, a.job_id, a.id, b.id, $4,
			       0.6, 'discovered via co-occurrence; human-approved', a.chunk_id,
			       '{"origin":"relationship_discovery"}', now(), now()
			FROM ai_entities a, ai_entities b
			WHERE a.id = $2 AND b.id = $3`,
			uuid.NewString(), anchorA, anchorB, proposedType); err != nil {
			return fmt.Errorf("discovery: materialize edge: %w", err)
		}
	}

	status := decision + "d" // approved | rejectd → fix below
	if decision == "reject" {
		status = "rejected"
	}
	if _, err := tx.Exec(ctx, `
		UPDATE relationship_candidates
		SET status = $2, decided_by = NULLIF($3,'')::uuid, decided_at = CURRENT_TIMESTAMP
		WHERE id = $1`, candidateID, status, decidedBy); err != nil {
		return fmt.Errorf("discovery: decide: %w", err)
	}
	return tx.Commit(ctx)
}

// vectorLiteral renders a pgvector literal.
func vectorLiteral(v []float64) string {
	b := make([]byte, 0, len(v)*10+2)
	b = append(b, '[')
	for i, f := range v {
		if i > 0 {
			b = append(b, ',')
		}
		b = append(b, []byte(fmt.Sprintf("%.7f", f))...)
	}
	b = append(b, ']')
	return string(b)
}
