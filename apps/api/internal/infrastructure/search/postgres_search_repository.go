package search

import (
	"company-brain/api/internal/domain/search"
	"company-brain/api/internal/infrastructure/database/postgres"
	"context"
	"fmt"
	"github.com/google/uuid"
)

type PostgresSearchRepository struct {
	client *postgres.Client
}

func NewPostgresSearchRepository(client *postgres.Client) *PostgresSearchRepository {
	return &PostgresSearchRepository{client: client}
}

func (r *PostgresSearchRepository) SaveEmbedding(ctx context.Context, evidenceID string, embedding []float64, modelName, modelVersion string, dims int, runID string, docVer int) error {
	// Write both the legacy float8[] and the pgvector column so the HNSW
	// index (024) can serve similarity queries. Only vectors of the fixed
	// dimension go into embedding_vec; others leave it NULL and fall out of
	// the ANN path.
	var vec interface{}
	if len(embedding) == embeddingDimensions {
		vec = vectorLiteral(embedding)
	}
	query := `
		INSERT INTO evidence_embeddings (evidence_id, embedding, embedding_vec, model_name, model_version, dimensions, processing_run_id, document_version)
		VALUES ($1, $2, $3::vector, $4, $5, $6, $7, $8)
		ON CONFLICT (evidence_id) DO UPDATE SET
			embedding = EXCLUDED.embedding,
			embedding_vec = EXCLUDED.embedding_vec,
			model_name = EXCLUDED.model_name,
			model_version = EXCLUDED.model_version,
			dimensions = EXCLUDED.dimensions,
			processing_run_id = EXCLUDED.processing_run_id,
			document_version = EXCLUDED.document_version
	`
	_, err := r.client.Pool.Exec(ctx, query, evidenceID, embedding, vec, modelName, modelVersion, dims, runID, docVer)
	if err != nil {
		return fmt.Errorf("failed to save embedding: %w", err)
	}
	return nil
}

// SaveChunkEmbedding stores one chunk's vector (034). Chunk-level vectors fit
// the embedding model's input cap and give retrieval passage-level precision;
// chunk_text is persisted so retrieval is self-contained across chunker changes.
func (r *PostgresSearchRepository) SaveChunkEmbedding(ctx context.Context, evidenceID string, chunkIndex int, chunkText string, embedding []float64, modelName string) error {
	var vec interface{}
	if len(embedding) == embeddingDimensions {
		vec = vectorLiteral(embedding)
	}
	_, err := r.client.Pool.Exec(ctx, `
		INSERT INTO evidence_chunk_embeddings (evidence_id, chunk_index, chunk_text, embedding_vec, model_name)
		VALUES ($1, $2, $3, $4::vector, $5)
		ON CONFLICT (evidence_id, chunk_index) DO UPDATE SET
			chunk_text = EXCLUDED.chunk_text,
			embedding_vec = EXCLUDED.embedding_vec,
			model_name = EXCLUDED.model_name`,
		evidenceID, chunkIndex, chunkText, vec, modelName)
	if err != nil {
		return fmt.Errorf("failed to save chunk embedding: %w", err)
	}
	return nil
}

// PruneChunkEmbeddings deletes the document's chunk vectors a re-index did
// not produce: chunk indexes >= keep on evidenceID (an edit that shortened a
// note) and every vector on the document's other evidence rows (a re-capture
// stored fresh text in a new row). Without this the stale tail keeps
// answering questions with text that no longer exists.
func (r *PostgresSearchRepository) PruneChunkEmbeddings(ctx context.Context, docID, evidenceID string, keep int) error {
	_, err := r.client.Pool.Exec(ctx, `
		DELETE FROM evidence_chunk_embeddings ce
		USING evidence e
		WHERE ce.evidence_id = e.id
		  AND e.doc_id = $1
		  AND (e.id <> $2 OR ce.chunk_index >= $3)`,
		docID, evidenceID, keep)
	if err != nil {
		return fmt.Errorf("failed to prune chunk embeddings: %w", err)
	}
	return nil
}

func (r *PostgresSearchRepository) GetEmbedding(ctx context.Context, evidenceID string) ([]float64, error) {
	query := `SELECT embedding FROM evidence_embeddings WHERE evidence_id = $1`
	var vec []float64
	err := r.client.Pool.QueryRow(ctx, query, evidenceID).Scan(&vec)
	if err != nil {
		return nil, err
	}
	return vec, nil
}

func (r *PostgresSearchRepository) SaveHistory(ctx context.Context, entry *search.SearchHistoryEntry) error {
	if entry.ID == "" {
		entry.ID = uuid.New().String()
	}
	query := `
		INSERT INTO search_history (
			id, org_id, user_id, conversation_id, question, answer, confidence, search_mode, prompt_version, model_version,
			retrieval_version, processing_time_ms, retrieved_chunk_count, retrieved_entity_count,
			retrieved_docs, retrieved_entities, feedback, tokens_used
		)
		VALUES ($1, $2, NULLIF($3, '')::uuid, NULLIF($4, '')::uuid, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17, $18)
		RETURNING id, created_at
	`
	err := r.client.Pool.QueryRow(ctx, query,
		entry.ID, entry.OrgID, entry.UserID, entry.ConversationID, entry.Question, entry.Answer, entry.Confidence, entry.SearchMode, entry.PromptVersion,
		entry.ModelVersion, entry.RetrievalVersion, entry.ProcessingTimeMs, entry.RetrievedChunkCount,
		entry.RetrievedEntityCount, entry.RetrievedDocs, entry.RetrievedEntities, entry.Feedback, entry.TokensUsed,
	).Scan(&entry.ID, &entry.CreatedAt)

	if err != nil {
		return fmt.Errorf("failed to save search history: %w", err)
	}
	return nil
}

func (r *PostgresSearchRepository) GetHistory(ctx context.Context, orgID string, limit int) ([]*search.SearchHistoryEntry, error) {
	query := `
		SELECT
			id, question, answer, confidence, search_mode, prompt_version, model_version,
			retrieval_version, processing_time_ms, retrieved_chunk_count, retrieved_entity_count,
			retrieved_docs, retrieved_entities, COALESCE(feedback, ''), tokens_used, created_at
		FROM search_history
		WHERE org_id = $1
		ORDER BY created_at DESC
		LIMIT $2
	`
	rows, err := r.client.Pool.Query(ctx, query, orgID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var entries []*search.SearchHistoryEntry
	for rows.Next() {
		entry := &search.SearchHistoryEntry{}
		err := rows.Scan(
			&entry.ID, &entry.Question, &entry.Answer, &entry.Confidence, &entry.SearchMode, &entry.PromptVersion,
			&entry.ModelVersion, &entry.RetrievalVersion, &entry.ProcessingTimeMs, &entry.RetrievedChunkCount,
			&entry.RetrievedEntityCount, &entry.RetrievedDocs, &entry.RetrievedEntities, &entry.Feedback, &entry.TokensUsed, &entry.CreatedAt,
		)
		if err != nil {
			return nil, err
		}
		entries = append(entries, entry)
	}
	return entries, nil
}

// ListConversations groups search_history rows by conversation_id — its
// title is the thread's first question, its activity time the latest row.
// Rows with no conversation_id (asked before 062, or a one-off Ask outside
// the assistant page) never group into a thread, which is the right default:
// there's nothing to name them or resume them as.
func (r *PostgresSearchRepository) ListConversations(ctx context.Context, orgID, userID string, limit int) ([]*search.Conversation, error) {
	rows, err := r.client.Pool.Query(ctx, `
		SELECT conversation_id,
		       (ARRAY_AGG(question ORDER BY created_at ASC))[1] AS title,
		       COUNT(*) AS message_count,
		       MAX(created_at) AS last_activity
		FROM search_history
		WHERE org_id = $1 AND user_id = $2 AND conversation_id IS NOT NULL
		GROUP BY conversation_id
		ORDER BY last_activity DESC
		LIMIT $3`, orgID, userID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []*search.Conversation
	for rows.Next() {
		c := &search.Conversation{}
		if err := rows.Scan(&c.ID, &c.Title, &c.MessageCount, &c.LastActivity); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// GetConversation returns one thread's full history, scoped to both org and
// the requesting user so a guessed conversation_id from another user (even
// in the same org) resolves to nothing rather than leaking their chat.
func (r *PostgresSearchRepository) GetConversation(ctx context.Context, orgID, userID, conversationID string) ([]*search.SearchHistoryEntry, error) {
	rows, err := r.client.Pool.Query(ctx, `
		SELECT id, question, answer, confidence, search_mode, prompt_version, model_version,
		       retrieval_version, processing_time_ms, retrieved_chunk_count, retrieved_entity_count,
		       retrieved_docs, retrieved_entities, COALESCE(feedback, ''), tokens_used, created_at
		FROM search_history
		WHERE org_id = $1 AND user_id = $2 AND conversation_id = $3
		ORDER BY created_at ASC`, orgID, userID, conversationID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var entries []*search.SearchHistoryEntry
	for rows.Next() {
		entry := &search.SearchHistoryEntry{ConversationID: conversationID}
		if err := rows.Scan(
			&entry.ID, &entry.Question, &entry.Answer, &entry.Confidence, &entry.SearchMode, &entry.PromptVersion,
			&entry.ModelVersion, &entry.RetrievalVersion, &entry.ProcessingTimeMs, &entry.RetrievedChunkCount,
			&entry.RetrievedEntityCount, &entry.RetrievedDocs, &entry.RetrievedEntities, &entry.Feedback, &entry.TokensUsed, &entry.CreatedAt,
		); err != nil {
			return nil, err
		}
		entries = append(entries, entry)
	}
	return entries, rows.Err()
}

func (r *PostgresSearchRepository) UpdateFeedback(ctx context.Context, orgID string, historyID string, feedback string) error {
	query := `UPDATE search_history SET feedback = $1 WHERE id = $2 AND org_id = $3`
	_, err := r.client.Pool.Exec(ctx, query, feedback, historyID, orgID)
	if err != nil {
		return fmt.Errorf("failed to update search feedback: %w", err)
	}
	return nil
}
