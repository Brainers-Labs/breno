package trust

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"log/slog"
	"math"
	"regexp"
	"strings"
	"time"

	"company-brain/api/internal/ai/providers"
	domainSearch "company-brain/api/internal/domain/search"
	"company-brain/api/internal/domain/trust"
	"company-brain/api/internal/infrastructure/database/postgres"
)

type TrustEngine struct {
	db            *postgres.Client
	aiProvider    providers.ModelProvider
	auditProvider providers.ModelProvider // independent grader (H3.3)
	log           *slog.Logger
}

func NewTrustEngine(db *postgres.Client, aiProvider providers.ModelProvider, log *slog.Logger) *TrustEngine {
	if log == nil {
		log = slog.Default()
	}
	return &TrustEngine{
		db:            db,
		aiProvider:    aiProvider,
		auditProvider: aiProvider, // defaults to self until an independent one is set
		log:           log,
	}
}

// SetAuditProvider wires an independent model to grade grounding, so the
// auditor differs from the generator (audit AI-2 — self-grading is weak).
func (e *TrustEngine) SetAuditProvider(p providers.ModelProvider) {
	if p != nil {
		e.auditProvider = p
	}
}

// grader returns the provider used to audit grounding — the independent one
// when configured, else the generation provider.
func (e *TrustEngine) grader() providers.ModelProvider {
	if e.auditProvider != nil {
		return e.auditProvider
	}
	return e.aiProvider
}

// orgScope returns the tenant the request/worker context is bound to, as a
// nullable SQL parameter: conflicts and alerts are written with the caller's
// org and listed only within it (migration 032). A context with no org
// yields NULL, which no tenant filter matches — fail closed, same posture as
// the RLS policies.
func orgScope(ctx context.Context) interface{} {
	if org, ok := postgres.OrgIDFromContext(ctx); ok {
		return org
	}
	return nil
}

// 1. Get/Set Trust Scores
func (e *TrustEngine) GetTrustScore(ctx context.Context, entityID, entityType string) (*trust.TrustScore, error) {
	query := `
		SELECT id, entity_id, entity_type, semantic_confidence, retrieval_confidence, grounding_score,
		       freshness_score, authority_score, consensus_score, reasoning_confidence, overall_trust,
		       last_verified, last_seen, last_modified, verification_due, created_at, updated_at
		FROM trust_scores
		WHERE entity_id = $1 AND entity_type = $2`

	row := e.db.Pool.QueryRow(ctx, query, entityID, entityType)
	var s trust.TrustScore
	err := row.Scan(
		&s.ID, &s.EntityID, &s.EntityType, &s.SemanticConfidence, &s.RetrievalConfidence, &s.GroundingScore,
		&s.FreshnessScore, &s.AuthorityScore, &s.ConsensusScore, &s.ReasoningConfidence, &s.OverallTrust,
		&s.LastVerified, &s.LastSeen, &s.LastModified, &s.VerificationDue, &s.CreatedAt, &s.UpdatedAt,
	)
	if err != nil {
		return nil, err
	}
	return &s, nil
}

func (e *TrustEngine) SaveTrustScore(ctx context.Context, s *trust.TrustScore) error {
	query := `
		INSERT INTO trust_scores (
			entity_id, entity_type, semantic_confidence, retrieval_confidence, grounding_score,
			freshness_score, authority_score, consensus_score, reasoning_confidence, overall_trust,
			last_verified, last_seen, last_modified, verification_due, updated_at
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, NOW())
		ON CONFLICT (entity_id, entity_type) DO UPDATE SET
			semantic_confidence = EXCLUDED.semantic_confidence,
			retrieval_confidence = EXCLUDED.retrieval_confidence,
			grounding_score = EXCLUDED.grounding_score,
			freshness_score = EXCLUDED.freshness_score,
			authority_score = EXCLUDED.authority_score,
			consensus_score = EXCLUDED.consensus_score,
			reasoning_confidence = EXCLUDED.reasoning_confidence,
			overall_trust = EXCLUDED.overall_trust,
			last_verified = EXCLUDED.last_verified,
			last_seen = EXCLUDED.last_seen,
			last_modified = EXCLUDED.last_modified,
			verification_due = EXCLUDED.verification_due,
			updated_at = NOW()`

	_, err := e.db.Pool.Exec(ctx, query,
		s.EntityID, s.EntityType, s.SemanticConfidence, s.RetrievalConfidence, s.GroundingScore,
		s.FreshnessScore, s.AuthorityScore, s.ConsensusScore, s.ReasoningConfidence, s.OverallTrust,
		s.LastVerified, s.LastSeen, s.LastModified, s.VerificationDue,
	)
	return err
}

// 2. Source Authority
func (e *TrustEngine) GetSourceAuthority(ctx context.Context, sourceType string) (float64, error) {
	var score float64
	query := `SELECT authority_score FROM source_authority WHERE source_type = $1`
	err := e.db.Pool.QueryRow(ctx, query, strings.ToLower(sourceType)).Scan(&score)
	if err != nil {
		return 0.5, nil // Default fallback
	}
	return score, nil
}

// 3. Grounding Audit
func (e *TrustEngine) AuditGrounding(ctx context.Context, historyID string, answer string, chunks []*domainSearch.RetrievalCandidate) (*trust.GroundingAudit, error) {
	if len(chunks) == 0 || answer == "" {
		return &trust.GroundingAudit{HistoryID: historyID, Score: 0.0}, nil
	}

	var statements []*trust.GroundingStatement
	var overallScore float64

	// Prompt-injection defense (H3.3): if retrieved chunks try to hijack the
	// model, the answer's grounding cannot be trusted even if it looks
	// supported. Count flagged chunks and apply a penalty below.
	injectionPenalty := 1.0
	chunkTexts := make([]string, 0, len(chunks))
	for _, c := range chunks {
		chunkTexts = append(chunkTexts, c.Text)
	}
	if injected := ScanChunksForInjection(chunkTexts); injected > 0 {
		lg := e.log
		if lg == nil {
			lg = slog.Default()
		}
		lg.Warn("prompt injection detected in retrieved context",
			slog.Int("injected_chunks", injected), slog.String("history_id", historyID))
		injectionPenalty = 0.3 // heavy trust penalty
	}

	grader := e.grader()
	if grader != nil {
		// Prepare Context
		var contextBuilder strings.Builder
		for idx, c := range chunks {
			contextBuilder.WriteString(fmt.Sprintf("[Chunk ID: %s] (Doc: %s)\n%s\n\n", c.ChunkID, c.DocumentID, c.Text))
			if idx > 10 {
				break
			}
		}

		prompt := fmt.Sprintf(`Analyze the generated answer against the source context chunks to determine factual grounding.
Split the answer into key factual assertions. For each assertion, determine if it is:
1. GROUNDED: Fully supported by one or more context chunks.
2. PARTIAL: Partially supported or contains minor extrapolation.
3. UNGROUNDED: Not supported at all by the context or contradicts it.

Context:
%s

Answer:
%s

You MUST respond ONLY with a raw JSON array matching this structure:
[
  {"statement": "first key claim", "grounding_status": "GROUNDED", "source_chunk_ids": ["chunk_id_1"], "audit_notes": "notes"},
  {"statement": "second key claim", "grounding_status": "UNGROUNDED", "source_chunk_ids": [], "audit_notes": "notes"}
]`, contextBuilder.String(), answer)

		aiReq := providers.GenerateRequest{
			SystemPrompt: "You are an AI Grounding Auditor. Answer only with valid JSON.",
			UserPrompt:   prompt,
			Temperature:  0.0,
			// A long answer yields one JSON object per claim. At 1024 tokens the array was cut off, failed to
			// parse, and the audit fell back to a word-overlap heuristic that scores cross-language answers
			// as ungrounded, so well-supported answers got the hallucination banner.
			MaxTokens: 4096,
		}

		aiResp, err := grader.Generate(ctx, aiReq)
		if err == nil {
			// Extract JSON block if LLM wrapped in markdown
			content := aiResp.Content
			if idx := strings.Index(content, "["); idx != -1 {
				if endIdx := strings.LastIndex(content, "]"); endIdx != -1 && endIdx > idx {
					content = content[idx : endIdx+1]
				}
			}

			var rawStatements []struct {
				Statement       string   `json:"statement"`
				GroundingStatus string   `json:"grounding_status"`
				SourceChunkIDs  []string `json:"source_chunk_ids"`
				AuditNotes      string   `json:"audit_notes"`
			}
			if jsonErr := json.Unmarshal([]byte(content), &rawStatements); jsonErr == nil {
				var groundedCount float64
				for _, rs := range rawStatements {
					stmt := &trust.GroundingStatement{
						HistoryID:       historyID,
						Statement:       rs.Statement,
						GroundingStatus: rs.GroundingStatus,
						SourceChunkIDs:  rs.SourceChunkIDs,
						AuditNotes:      rs.AuditNotes,
						CreatedAt:       time.Now(),
					}
					statements = append(statements, stmt)

					switch rs.GroundingStatus {
					case "GROUNDED":
						groundedCount += 1.0
					case "PARTIAL":
						groundedCount += 0.5
					}
				}
				if len(rawStatements) > 0 {
					overallScore = groundedCount / float64(len(rawStatements))
				}
			}
		}
	}

	// Fallback/heuristic if AI evaluation failed or wasn't provided
	if len(statements) == 0 {
		// Split answer into sentences
		sentences := strings.Split(answer, ". ")
		var groundedCount float64
		for _, s := range sentences {
			s = strings.TrimSpace(s)
			if len(s) < 10 {
				continue
			}
			// basic heuristic: what fraction of the statement's *significant*
			// words (>4 chars — skips stopwords like "is"/"on"/"it") appear in
			// a chunk. Dividing by significant words, not all words, is what
			// makes a well-supported claim actually score as grounded.
			status := "UNGROUNDED"
			matchedChunks := []string{}
			for _, c := range chunks {
				words := strings.Fields(strings.ToLower(s))
				significant := 0
				matches := 0
				for _, w := range words {
					if len(w) <= 4 {
						continue
					}
					significant++
					if strings.Contains(strings.ToLower(c.Text), w) {
						matches++
					}
				}
				if significant > 0 && float64(matches)/float64(significant) > 0.4 {
					status = "GROUNDED"
					matchedChunks = append(matchedChunks, c.ChunkID)
					break
				}
			}

			stmt := &trust.GroundingStatement{
				HistoryID:       historyID,
				Statement:       s,
				GroundingStatus: status,
				SourceChunkIDs:  matchedChunks,
				AuditNotes:      "Heuristic match calculation",
				CreatedAt:       time.Now(),
			}
			statements = append(statements, stmt)
			if status == "GROUNDED" {
				groundedCount += 1.0
			}
		}
		if len(statements) > 0 {
			overallScore = groundedCount / float64(len(statements))
		}
	}

	// Apply the prompt-injection penalty: poisoned context caps trust
	// regardless of apparent grounding (H3.3).
	overallScore *= injectionPenalty

	// Persist audit results when a database is available.
	if e.db != nil && e.db.Pool != nil {
		for _, stmt := range statements {
			stmtQuery := `
				INSERT INTO grounding_audits (history_id, statement, grounding_status, source_chunk_ids, audit_notes)
				VALUES ($1, $2, $3, $4, $5)`
			_, _ = e.db.Pool.Exec(ctx, stmtQuery, stmt.HistoryID, stmt.Statement, stmt.GroundingStatus, stmt.SourceChunkIDs, stmt.AuditNotes)
		}

		// Log hallucination alert if grounding score is low
		if overallScore < 0.6 {
			alertQuery := `
				INSERT INTO trust_alerts (alert_type, severity, message, entity_id, entity_type, org_id)
				VALUES ($1, $2, $3, $4, $5, $6)`
			_, _ = e.db.Pool.Exec(ctx, alertQuery, "hallucination", "high", fmt.Sprintf("Potential hallucination detected in query history ID %s (grounding: %.2f)", historyID, overallScore), historyID, "search_history", orgScope(ctx))

			repQuery := `
				INSERT INTO hallucination_reports (history_id, grounding_score, raw_answer)
				VALUES ($1, $2, $3)`
			_, _ = e.db.Pool.Exec(ctx, repQuery, historyID, overallScore, answer)
		}
	}

	return &trust.GroundingAudit{
		HistoryID:  historyID,
		Statements: statements,
		Score:      overallScore,
	}, nil
}

// 4. Provenance
func (e *TrustEngine) RecordSearchProvenance(ctx context.Context, historyID string, chunks []*domainSearch.RetrievalCandidate, answer string) error {
	citationRegex := regexp.MustCompile(`\[Chunk ID: ([a-zA-Z0-9_\-]+)\]`)
	matches := citationRegex.FindAllStringSubmatch(answer, -1)
	citedChunks := make(map[string]bool)
	for _, m := range matches {
		if len(m) > 1 {
			citedChunks[m[1]] = true
		}
	}

	for _, c := range chunks {
		isCited := citedChunks[c.ChunkID]
		query := `
			INSERT INTO search_provenance (history_id, chunk_id, document_id, is_cited)
			VALUES ($1, $2, $3, $4)`
		_, err := e.db.Pool.Exec(ctx, query, historyID, c.ChunkID, c.DocumentID, isCited)
		if err != nil {
			e.log.Error("Failed to record search provenance", slog.Any("error", err))
		}
	}
	return nil
}

func (e *TrustEngine) GetSearchProvenance(ctx context.Context, historyID string) ([]*trust.SearchProvenance, error) {
	query := `SELECT id, history_id, chunk_id, document_id, is_cited, attributions::text, created_at FROM search_provenance WHERE history_id = $1`
	rows, err := e.db.Pool.Query(ctx, query, historyID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var results []*trust.SearchProvenance
	for rows.Next() {
		var sp trust.SearchProvenance
		err := rows.Scan(&sp.ID, &sp.HistoryID, &sp.ChunkID, &sp.DocumentID, &sp.IsCited, &sp.Attributions, &sp.CreatedAt)
		if err != nil {
			return nil, err
		}
		results = append(results, &sp)
	}
	return results, nil
}

func (e *TrustEngine) RecordEntityProvenance(ctx context.Context, prov *trust.EntityProvenance) error {
	query := `
		INSERT INTO entity_provenance (entity_id, entity_type, upstream_id, upstream_type, relation_type)
		VALUES ($1, $2, $3, $4, $5)`
	_, err := e.db.Pool.Exec(ctx, query, prov.EntityID, prov.EntityType, prov.UpstreamID, prov.UpstreamType, prov.RelationType)
	return err
}

func (e *TrustEngine) GetEntityProvenance(ctx context.Context, entityID string) ([]*trust.EntityProvenance, error) {
	query := `SELECT id, entity_id, entity_type, upstream_id, upstream_type, relation_type, created_at FROM entity_provenance WHERE entity_id = $1`
	rows, err := e.db.Pool.Query(ctx, query, entityID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var results []*trust.EntityProvenance
	for rows.Next() {
		var ep trust.EntityProvenance
		err := rows.Scan(&ep.ID, &ep.EntityID, &ep.EntityType, &ep.UpstreamID, &ep.UpstreamType, &ep.RelationType, &ep.CreatedAt)
		if err != nil {
			return nil, err
		}
		results = append(results, &ep)
	}
	return results, nil
}

// 5. Reasoning Traces
func (e *TrustEngine) RecordReasoningTrace(ctx context.Context, t *trust.ReasoningTrace) error {
	query := `
		INSERT INTO reasoning_traces (history_id, step_name, step_description, input_payload, output_payload, confidence_bounds)
		VALUES ($1, $2, $3, $4, $5, $6)`
	_, err := e.db.Pool.Exec(ctx, query, t.HistoryID, t.StepName, t.StepDescription, t.InputPayload, t.OutputPayload, t.ConfidenceBounds)
	return err
}

func (e *TrustEngine) GetReasoningTraces(ctx context.Context, historyID string) ([]*trust.ReasoningTrace, error) {
	query := `SELECT id, history_id, step_name, step_description, input_payload::text, output_payload::text, confidence_bounds, created_at FROM reasoning_traces WHERE history_id = $1`
	rows, err := e.db.Pool.Query(ctx, query, historyID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var results []*trust.ReasoningTrace
	for rows.Next() {
		var t trust.ReasoningTrace
		err := rows.Scan(&t.ID, &t.HistoryID, &t.StepName, &t.StepDescription, &t.InputPayload, &t.OutputPayload, &t.ConfidenceBounds, &t.CreatedAt)
		if err != nil {
			return nil, err
		}
		results = append(results, &t)
	}
	return results, nil
}

// 6. Conflict Detection
// DB exposes the engine's Postgres client for collaboration reads/writes
// that share the trust surface (comments on conflicts, P6.2).
func (e *TrustEngine) DB() *postgres.Client { return e.db }

func (e *TrustEngine) DetectAndLogConflict(ctx context.Context, entityID, entityType, propName, valA, srcAID, srcAType, valB, srcBID, srcBType string) error {
	if valA == valB {
		return nil
	}

	// Log Conflict in database
	query := `
		INSERT INTO knowledge_conflicts (entity_id, entity_type, property_name, val_a, source_a_id, source_a_type, val_b, source_b_id, source_b_type, status, org_id)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, 'pending_review', $10)`
	_, err := e.db.Pool.Exec(ctx, query, entityID, entityType, propName, valA, srcAID, srcAType, valB, srcBID, srcBType, orgScope(ctx))
	if err != nil {
		return err
	}

	// Trigger alert
	alertQuery := `
		INSERT INTO trust_alerts (alert_type, severity, message, entity_id, entity_type, org_id)
		VALUES ($1, $2, $3, $4, $5, $6)`
	_, _ = e.db.Pool.Exec(ctx, alertQuery, "conflict", "medium", fmt.Sprintf("Knowledge Conflict detected on %s.%s: '%s' vs '%s'", entityType, propName, valA, valB), entityID, entityType, orgScope(ctx))

	// Reduce overall trust score for this entity
	overall := 0.5
	freshness := 0.5
	score := &trust.TrustScore{
		EntityID:            entityID,
		EntityType:          entityType,
		SemanticConfidence:  0.8,
		RetrievalConfidence: 0.8,
		GroundingScore:      0.8,
		FreshnessScore:      freshness,
		AuthorityScore:      0.8,
		ConsensusScore:      0.4, // lowered due to conflict
		ReasoningConfidence: 0.8,
		OverallTrust:        overall,
		LastSeen:            time.Now(),
		LastModified:        time.Now(),
	}
	_ = e.SaveTrustScore(ctx, score)

	return nil
}

func (e *TrustEngine) GetConflicts(ctx context.Context) ([]*trust.KnowledgeConflict, error) {
	query := `SELECT id, entity_id, entity_type, property_name, val_a, source_a_id, source_a_type, val_b, source_b_id, source_b_type, status, resolution_notes, resolved_by, resolved_at, created_at FROM knowledge_conflicts WHERE org_id = $1 ORDER BY created_at DESC`
	rows, err := e.db.Pool.Query(ctx, query, orgScope(ctx))
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var results []*trust.KnowledgeConflict
	for rows.Next() {
		var kc trust.KnowledgeConflict
		// resolution_notes and resolved_by are NULL until a conflict is
		// resolved; scan through nullable holders so a pending conflict does
		// not fail the whole listing.
		var resolutionNotes, resolvedBy sql.NullString
		err := rows.Scan(&kc.ID, &kc.EntityID, &kc.EntityType, &kc.PropertyName, &kc.ValA, &kc.SourceAID, &kc.SourceAType, &kc.ValB, &kc.SourceBID, &kc.SourceBType, &kc.Status, &resolutionNotes, &resolvedBy, &kc.ResolvedAt, &kc.CreatedAt)
		if err != nil {
			return nil, err
		}
		kc.ResolutionNotes = resolutionNotes.String
		kc.ResolvedBy = resolvedBy.String
		results = append(results, &kc)
	}
	return results, nil
}

func (e *TrustEngine) ResolveConflict(ctx context.Context, conflictID, notes, resolvedBy string) error {
	query := `
		UPDATE knowledge_conflicts
		SET status = 'resolved', resolution_notes = $1, resolved_by = $2, resolved_at = NOW()
		WHERE id = $3 AND org_id = $4`
	tag, err := e.db.Pool.Exec(ctx, query, notes, resolvedBy, conflictID, orgScope(ctx))
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return fmt.Errorf("conflict %s not found in this organization", conflictID)
	}
	return nil
}

// 7. General Alerts & Metrics
func (e *TrustEngine) GetAlerts(ctx context.Context) ([]*trust.TrustAlert, error) {
	query := `SELECT id, alert_type, severity, message, entity_id, entity_type, metadata::text, resolved, created_at FROM trust_alerts WHERE org_id = $1 ORDER BY created_at DESC`
	rows, err := e.db.Pool.Query(ctx, query, orgScope(ctx))
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var results []*trust.TrustAlert
	for rows.Next() {
		var ta trust.TrustAlert
		err := rows.Scan(&ta.ID, &ta.AlertType, &ta.Severity, &ta.Message, &ta.EntityID, &ta.EntityType, &ta.Metadata, &ta.Resolved, &ta.CreatedAt)
		if err != nil {
			return nil, err
		}
		results = append(results, &ta)
	}
	return results, nil
}

func (e *TrustEngine) SaveAIMetrics(ctx context.Context, m *trust.AIMetrics) error {
	query := `
		INSERT INTO ai_metrics (
			history_id, model, latency_ms, prompt_tokens, completion_tokens, cache_hit_ratio,
			retrieval_latency_ms, graph_latency_ms, reasoning_latency_ms, workflow_duration_ms,
			connector_latency_ms, memory_retrieval_time_ms, hallucination_rate, retry_count, fallback_count
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15)`
	_, err := e.db.Pool.Exec(ctx, query,
		m.HistoryID, m.Model, m.LatencyMS, m.PromptTokens, m.CompletionTokens, m.CacheHitRatio,
		m.RetrievalLatencyMS, m.GraphLatencyMS, m.ReasoningLatencyMS, m.WorkflowDurationMS,
		m.ConnectorLatencyMS, m.MemoryRetrievalTimeMS, m.HallucinationRate, m.RetryCount, m.FallbackCount,
	)
	return err
}

func (e *TrustEngine) GetAIMetrics(ctx context.Context, historyID string) (*trust.AIMetrics, error) {
	query := `
		SELECT id, history_id, model, latency_ms, prompt_tokens, completion_tokens, cache_hit_ratio,
		       retrieval_latency_ms, graph_latency_ms, reasoning_latency_ms, workflow_duration_ms,
		       connector_latency_ms, memory_retrieval_time_ms, hallucination_rate, retry_count, fallback_count, created_at
		FROM ai_metrics
		WHERE history_id = $1`

	row := e.db.Pool.QueryRow(ctx, query, historyID)
	var m trust.AIMetrics
	err := row.Scan(
		&m.ID, &m.HistoryID, &m.Model, &m.LatencyMS, &m.PromptTokens, &m.CompletionTokens, &m.CacheHitRatio,
		&m.RetrievalLatencyMS, &m.GraphLatencyMS, &m.ReasoningLatencyMS, &m.WorkflowDurationMS,
		&m.ConnectorLatencyMS, &m.MemoryRetrievalTimeMS, &m.HallucinationRate, &m.RetryCount, &m.FallbackCount, &m.CreatedAt,
	)
	if err != nil {
		return nil, err
	}
	return &m, nil
}

// OrgDecisionConfidence returns the org's average answer/decision confidence
// (0..1), computed as 1 - avg(hallucination_rate) over the org's answered
// queries. ai_metrics has no org column, so it is scoped through search_history
// (same join as GetMetricsSummary). An org with no measured queries returns 0
// — an honest "not yet measured" rather than a fabricated high value. Feeds the
// graph health score's decision_confidence sub-metric.
func (e *TrustEngine) OrgDecisionConfidence(ctx context.Context) (float64, error) {
	query := `
		SELECT COALESCE(AVG(am.hallucination_rate), 0)::float, COUNT(*)::int
		FROM ai_metrics am
		JOIN search_history sh ON sh.id = am.history_id
		WHERE sh.org_id = $1`

	var avgHal float64
	var total int
	if err := e.db.Pool.QueryRow(ctx, query, orgScope(ctx)).Scan(&avgHal, &total); err != nil {
		return 0, err
	}
	if total == 0 {
		return 0, nil
	}
	conf := 1.0 - avgHal
	if conf < 0 {
		conf = 0
	}
	if conf > 1 {
		conf = 1
	}
	return conf, nil
}

// 8. Dynamic multi-dimensional score logic
func (e *TrustEngine) EvaluateConfidence(ctx context.Context, cand *domainSearch.RetrievalCandidate, grounding float64) *trust.TrustScore {
	authority, _ := e.GetSourceAuthority(ctx, cand.Method)

	overall := (cand.SemanticScore * 0.25) + (cand.KeywordScore * 0.10) + (cand.GraphScore * 0.15) + (grounding * 0.30) + (authority * 0.20)
	if math.IsNaN(overall) {
		overall = 0.5
	}

	return &trust.TrustScore{
		EntityID:            cand.ChunkID,
		EntityType:          "chunk",
		SemanticConfidence:  cand.SemanticScore,
		RetrievalConfidence: cand.ConfidenceScore,
		GroundingScore:      grounding,
		FreshnessScore:      cand.FreshnessScore,
		AuthorityScore:      authority,
		ConsensusScore:      0.8,
		ReasoningConfidence: 0.9,
		OverallTrust:        overall,
		LastSeen:            time.Now(),
		LastModified:        time.Now(),
	}
}

func (e *TrustEngine) GetMetricsSummary(ctx context.Context) (map[string]interface{}, error) {
	// ai_metrics has no org column; scope through search_history, which does.
	query := `
		SELECT
			COALESCE(AVG(am.latency_ms), 0)::float,
			COALESCE(AVG(am.prompt_tokens + am.completion_tokens), 0)::float,
			COALESCE(AVG(am.hallucination_rate), 0)::float,
			COUNT(*)::int
		FROM ai_metrics am
		JOIN search_history sh ON sh.id = am.history_id
		WHERE sh.org_id = $1`

	var avgLat, avgTokens, avgHal float64
	var totalQ int
	err := e.db.Pool.QueryRow(ctx, query, orgScope(ctx)).Scan(&avgLat, &avgTokens, &avgHal, &totalQ)
	if err != nil {
		return nil, err
	}

	var conflictCount int
	_ = e.db.Pool.QueryRow(ctx, `SELECT COUNT(*)::int FROM knowledge_conflicts WHERE status = 'pending_review' AND org_id = $1`, orgScope(ctx)).Scan(&conflictCount)

	var alertCount int
	_ = e.db.Pool.QueryRow(ctx, `SELECT COUNT(*)::int FROM trust_alerts WHERE resolved = FALSE AND org_id = $1`, orgScope(ctx)).Scan(&alertCount)

	return map[string]interface{}{
		"avg_latency_ms":         avgLat,
		"avg_tokens":             avgTokens,
		"avg_hallucination_rate": avgHal,
		"total_queries":          totalQ,
		"conflict_count":         conflictCount,
		"alert_count":            alertCount,
	}, nil
}
