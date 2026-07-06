package postgres

import (
	"context"
	"errors"
	"fmt"
	"time"

	"company-brain/api/internal/domain/entities"
	"company-brain/api/internal/domain/repositories"
	appErrors "company-brain/api/internal/shared/errors"
	"github.com/jackc/pgx/v5"
)

const (
	aiAnalysisUpsert = `
		INSERT INTO ai_analysis_results
		  (id, doc_id, job_id, summary, entity_count, relationship_count, evidence_count,
		   confidence_score, model_provider, prompt_version, tokens_used, processing_ms, raw_output, created_at, updated_at)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15)
		ON CONFLICT (doc_id) DO UPDATE SET
		  job_id = EXCLUDED.job_id,
		  summary = EXCLUDED.summary,
		  entity_count = EXCLUDED.entity_count,
		  relationship_count = EXCLUDED.relationship_count,
		  evidence_count = EXCLUDED.evidence_count,
		  confidence_score = EXCLUDED.confidence_score,
		  model_provider = EXCLUDED.model_provider,
		  prompt_version = EXCLUDED.prompt_version,
		  tokens_used = EXCLUDED.tokens_used,
		  processing_ms = EXCLUDED.processing_ms,
		  raw_output = EXCLUDED.raw_output,
		  updated_at = NOW();
	`
	aiAnalysisGetByDoc = `
		SELECT id, doc_id, job_id, summary, entity_count, relationship_count, evidence_count,
		       confidence_score, model_provider, prompt_version, tokens_used, processing_ms,
		       raw_output::text, created_at, updated_at
		FROM ai_analysis_results WHERE doc_id = $1;
	`
)

type AIAnalysisResultRepositoryImpl struct {
	client *Client
}

func NewAIAnalysisResultRepository(client *Client) repositories.AIAnalysisResultRepository {
	return &AIAnalysisResultRepositoryImpl{client: client}
}

func (r *AIAnalysisResultRepositoryImpl) Upsert(ctx context.Context, res *entities.AIAnalysisResult) error {
	now := time.Now()
	_, err := r.client.Pool.Exec(ctx, aiAnalysisUpsert,
		res.ID, res.DocID, res.JobID, res.Summary, res.EntityCount, res.RelationshipCount,
		res.EvidenceCount, res.ConfidenceScore, res.ModelProvider, res.PromptVersion,
		res.TokensUsed, res.ProcessingMs, res.RawOutput, now, now,
	)
	if err != nil {
		return fmt.Errorf("failed to upsert ai_analysis_result: %w", err)
	}
	return nil
}

func (r *AIAnalysisResultRepositoryImpl) GetByDocument(ctx context.Context, docID string) (*entities.AIAnalysisResult, error) {
	var res entities.AIAnalysisResult
	err := r.client.Pool.QueryRow(ctx, aiAnalysisGetByDoc, docID).Scan(
		&res.ID, &res.DocID, &res.JobID, &res.Summary, &res.EntityCount, &res.RelationshipCount,
		&res.EvidenceCount, &res.ConfidenceScore, &res.ModelProvider, &res.PromptVersion,
		&res.TokensUsed, &res.ProcessingMs, &res.RawOutput, &res.CreatedAt, &res.UpdatedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, appErrors.ErrNotFound
		}
		return nil, fmt.Errorf("failed to get ai_analysis_result: %w", err)
	}
	return &res, nil
}
