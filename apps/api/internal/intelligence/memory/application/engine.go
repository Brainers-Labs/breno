package application

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"sort"
	"strings"
	"time"

	"company-brain/api/internal/intelligence/memory/domain"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

// ValueEmbedder embeds memory values for semantic recall (039). Narrow port;
// satisfied by the search embedding provider.
type ValueEmbedder interface {
	GenerateEmbedding(ctx context.Context, text string) ([]float64, error)
}

// Summarizer condenses expiring working memories into a durable digest
// (P3.4 compression). Narrow port so this package stays LLM-agnostic;
// satisfied by an adapter over the AI provider in bootstrap.
type Summarizer interface {
	Summarize(ctx context.Context, text string, maxTokens int) (string, error)
}

type MemoryEngine struct {
	repo       domain.Repository
	db         *pgxpool.Pool
	bus        *EventBus
	halfLife   float64
	summarizer Summarizer    // optional — enables compression during consolidation
	embedder   ValueEmbedder // optional — enables semantic recall (039)
}

// SetEmbedder enables semantic memory recall.
func (e *MemoryEngine) SetEmbedder(v ValueEmbedder) { e.embedder = v }

// SetSummarizer enables LLM compression of expiring working memories.
func (e *MemoryEngine) SetSummarizer(s Summarizer) { e.summarizer = s }

func NewMemoryEngine(repo domain.Repository, db *pgxpool.Pool, bus *EventBus, halfLife float64) *MemoryEngine {
	if halfLife <= 0 {
		halfLife = 30.0 // Default 30 days half-life
	}
	return &MemoryEngine{
		repo:     repo,
		db:       db,
		bus:      bus,
		halfLife: halfLife,
	}
}

// ─── Core Memory Verbs ───────────────────────────────────────────────────────

func (e *MemoryEngine) Observe(ctx context.Context, orgID uuid.UUID, layer domain.MemoryLayer, key string, val json.RawMessage, prov domain.Provenance) error {
	return e.ObserveWithEnvelope(ctx, orgID, layer, key, val, prov, domain.Envelope{
		WorkspaceID: orgID,
		Sensitivity: "internal",
		Scope:       "organization",
		Permissions: json.RawMessage(`{}`),
	})
}

// ObserveWithEnvelope is the explicit envelope path (arch §3). Every new write
// should use this so workspace_id/owner/permissions/source/sensitivity/
// provenance are never implicit. Observe (legacy) delegates here with defaults.
func (e *MemoryEngine) ObserveWithEnvelope(ctx context.Context, orgID uuid.UUID, layer domain.MemoryLayer, key string, val json.RawMessage, prov domain.Provenance, env domain.Envelope) error {
	now := time.Now()
	if env.WorkspaceID == uuid.Nil {
		env.WorkspaceID = orgID
	}
	if env.Sensitivity == "" {
		env.Sensitivity = "internal"
	}
	if env.Permissions == nil {
		env.Permissions = json.RawMessage(`{}`)
	}
	if env.Scope == "" {
		env.Scope = "organization"
	}
	rec := &domain.MemoryRecord{
		ID:             uuid.New(),
		OrgID:          orgID,
		WorkspaceID:    env.WorkspaceID,
		OwnerID:        env.OwnerID,
		Source:         env.Source,
		Sensitivity:    env.Sensitivity,
		Permissions:    env.Permissions,
		Scope:          env.Scope,
		Layer:          layer,
		Key:            key,
		Value:          val,
		Status:         domain.StatusObserved,
		Confidence:     1.0,
		Corroboration:  1,
		Freshness:      1.0,
		Authority:      1.0,
		Recency:        1.0,
		UsageCount:     0,
		ConflictScore:  0.0,
		DecayScore:     1.0,
		Provenance:     prov,
		LastAccessedAt: now,
		CreatedAt:      now,
		UpdatedAt:      now,
	}

	// Automatic TTL eviction for Working Memory
	if layer == domain.LayerWorking {
		// Default TTL: 2 hours for Working Memory
		ttl := now.Add(2 * time.Hour)
		rec.ExpiresAt = &ttl
	}

	err := e.repo.SaveRecord(ctx, rec)
	if err != nil {
		return err
	}

	// Semantic recall index (039): non-fatal — substring recall still works.
	if e.embedder != nil && e.db != nil {
		if vec, embErr := e.embedder.GenerateEmbedding(ctx, string(val)); embErr == nil {
			_, _ = e.db.Exec(ctx,
				`UPDATE memory_records SET value_embedding = $2::vector WHERE id = $1`,
				rec.ID, pgVectorLiteral(vec))
		}
	}

	e.bus.Publish(domain.MemoryDomainEvent{
		ID:        uuid.New(),
		OrgID:     orgID,
		Type:      domain.EventMemoryCreated,
		Payload:   rec,
		Timestamp: now,
	})

	return nil
}

func (e *MemoryEngine) Recall(ctx context.Context, orgID uuid.UUID, layer domain.MemoryLayer, query string) ([]*domain.MemoryRecord, error) {
	records, err := e.repo.ListRecords(ctx, orgID, layer)
	if err != nil {
		return nil, err
	}

	now := time.Now()
	var recalled []*domain.MemoryRecord

	// Filter and rank memories based on search query matching keys
	for _, rec := range records {
		// Check expiry
		if rec.ExpiresAt != nil && rec.ExpiresAt.Before(now) {
			_ = e.repo.DeleteRecord(ctx, rec.OrgID, rec.Layer, rec.Key)
			continue
		}

		// Basic match (for G3 foundation phase)
		if query == "" || stringsContainsFold(rec.Key, query) || stringsContainsFold(string(rec.Value), query) {
			// Increment usage count and update last accessed
			rec.UsageCount++
			rec.LastAccessedAt = now

			// Recalculate recency factor (0.0 to 1.0, based on last accessed time)
			hoursSince := now.Sub(rec.LastAccessedAt).Hours()
			rec.Recency = math.Max(0.1, 1.0-(hoursSince/24.0)) // decay factor within 24h

			_ = e.repo.SaveRecord(ctx, rec)

			recalled = append(recalled, rec)
		}
	}

	// Recall Ranking: Score = confidence * freshness * corroboration * authority * usage * recency
	sort.Slice(recalled, func(i, j int) bool {
		scoreI := recalled[i].Confidence * recalled[i].Freshness * float64(recalled[i].Corroboration) * recalled[i].Authority * float64(recalled[i].UsageCount) * recalled[i].Recency
		scoreJ := recalled[j].Confidence * recalled[j].Freshness * float64(recalled[j].Corroboration) * recalled[j].Authority * float64(recalled[j].UsageCount) * recalled[j].Recency
		return scoreI > scoreJ
	})

	for _, rec := range recalled {
		e.bus.Publish(domain.MemoryDomainEvent{
			ID:        uuid.New(),
			OrgID:     orgID,
			Type:      domain.EventMemoryRecalled,
			Payload:   rec,
			Timestamp: now,
		})
	}

	return recalled, nil
}

func (e *MemoryEngine) Forget(ctx context.Context, orgID uuid.UUID, layer domain.MemoryLayer, key string) error {
	rec, err := e.repo.GetRecord(ctx, orgID, layer, key)
	if err != nil {
		return err
	}

	// Instead of hard delete, transition to StatusForgotten or StatusArchived
	rec.Status = domain.StatusForgotten
	rec.UpdatedAt = time.Now()

	err = e.repo.SaveRecord(ctx, rec)
	if err != nil {
		return err
	}

	e.bus.Publish(domain.MemoryDomainEvent{
		ID:        uuid.New(),
		OrgID:     orgID,
		Type:      domain.EventMemoryForgotten,
		Payload:   rec,
		Timestamp: time.Now(),
	})

	return nil
}

func (e *MemoryEngine) Reinforce(ctx context.Context, orgID uuid.UUID, entityID uuid.UUID, signalType domain.SignalType, question string, userID *uuid.UUID) error {
	var rawScore float64
	switch signalType {
	case domain.SignalConfirmed:
		rawScore = 1.0
	case domain.SignalRepeated:
		rawScore = 0.5
	case domain.SignalIgnored:
		rawScore = -0.1
	case domain.SignalExpired:
		rawScore = -0.5
	case domain.SignalRejected:
		rawScore = -1.0
	case domain.SignalCorrected:
		rawScore = -2.0
	case domain.SignalEscalated:
		rawScore = -1.5
	default:
		rawScore = 0.0
	}

	sig := &domain.KnowledgeSignal{
		ID:           uuid.New(),
		OrgID:        orgID,
		EntityID:     entityID,
		UserID:       userID,
		SignalType:   signalType,
		Question:     question,
		RawScore:     rawScore,
		DecayedScore: rawScore,
		CreatedAt:    time.Now(),
	}

	err := e.repo.SaveSignal(ctx, sig)
	if err != nil {
		return err
	}

	// Trigger Corroboration / Validation checks on records matching entityID
	rec, errRecord := e.repo.GetRecordByID(ctx, entityID)
	if errRecord == nil {
		// Recalculate corroboration count
		signals, errList := e.repo.ListSignals(ctx, orgID, entityID)
		if errList == nil {
			confirmedCount := 0
			rejectedCount := 0
			netScore := 0.0
			for _, s := range signals {
				if s.SignalType == domain.SignalConfirmed {
					confirmedCount++
				} else if s.SignalType == domain.SignalRejected {
					rejectedCount++
				}
				netScore += s.DecayedScore
			}

			rec.Corroboration = confirmedCount
			rec.Confidence = math.Max(0.0, math.Min(1.0, 1.0+(netScore/10.0))) // simple bounded confidence

			// Transition status based on corroboration count & netScore
			// Observed -> Candidate -> Validated -> Preferred -> Contested -> Superseded -> Archived -> Forgotten
			if rejectedCount > confirmedCount {
				rec.Status = domain.StatusContested
				e.bus.Publish(domain.MemoryDomainEvent{
					ID:        uuid.New(),
					OrgID:     orgID,
					Type:      domain.EventMemoryContested,
					Payload:   rec,
					Timestamp: time.Now(),
				})
			} else if confirmedCount >= 5 {
				rec.Status = domain.StatusPreferred
				e.bus.Publish(domain.MemoryDomainEvent{
					ID:        uuid.New(),
					OrgID:     orgID,
					Type:      domain.EventMemoryValidated,
					Payload:   rec,
					Timestamp: time.Now(),
				})
			} else if confirmedCount >= 2 {
				rec.Status = domain.StatusValidated
			} else if confirmedCount >= 1 {
				rec.Status = domain.StatusCandidate
			}

			_ = e.repo.SaveRecord(ctx, rec)
		}
	}

	return nil
}

// ─── Decisions ────────────────────────────────────────────────────────────────

func (e *MemoryEngine) RecordDecision(ctx context.Context, d *domain.DecisionMemory) error {
	d.UpdatedAt = time.Now()
	err := e.repo.SaveDecision(ctx, d)
	if err != nil {
		return err
	}

	e.bus.Publish(domain.MemoryDomainEvent{
		ID:        uuid.New(),
		OrgID:     d.OrgID,
		Type:      domain.EventDecisionRecorded,
		Payload:   d,
		Timestamp: time.Now(),
	})
	return nil
}

func (e *MemoryEngine) GetDecision(ctx context.Context, orgID uuid.UUID, id uuid.UUID) (*domain.DecisionMemory, error) {
	return e.repo.GetDecision(ctx, orgID, id)
}

func (e *MemoryEngine) ListDecisions(ctx context.Context, orgID uuid.UUID) ([]*domain.DecisionMemory, error) {
	return e.repo.ListDecisions(ctx, orgID)
}

// ─── Executions ──────────────────────────────────────────────────────────────

func (e *MemoryEngine) RecordExecution(ctx context.Context, ex *domain.ExecutionMemory) error {
	return e.repo.SaveExecution(ctx, ex)
}

func (e *MemoryEngine) ListExecutions(ctx context.Context, orgID uuid.UUID, agentName string) ([]*domain.ExecutionMemory, error) {
	return e.repo.ListExecutions(ctx, orgID, agentName)
}

// ─── Conversations ───────────────────────────────────────────────────────────

func (e *MemoryEngine) GetConversation(ctx context.Context, orgID uuid.UUID, sessionID uuid.UUID) (*domain.ConversationMemory, error) {
	return e.repo.GetConversation(ctx, orgID, sessionID)
}

func (e *MemoryEngine) SaveConversation(ctx context.Context, c *domain.ConversationMemory) error {
	c.UpdatedAt = time.Now()
	err := e.repo.SaveConversation(ctx, c)
	if err == nil {
		e.bus.Publish(domain.MemoryDomainEvent{
			ID:        uuid.New(),
			OrgID:     c.OrgID,
			Type:      domain.EventConversationSummarized,
			Payload:   c,
			Timestamp: time.Now(),
		})
	}
	return err
}

func (e *MemoryEngine) GetRecordByID(ctx context.Context, id uuid.UUID) (*domain.MemoryRecord, error) {
	return e.repo.GetRecordByID(ctx, id)
}

// ListOrgIDs returns every org that currently has memory records, so
// background workers can process each tenant rather than a single org.
func (e *MemoryEngine) ListOrgIDs(ctx context.Context) ([]uuid.UUID, error) {
	return e.repo.ListOrgIDs(ctx)
}

// ─── Decayer ───────────────────────────────────────────────────────────────

func (e *MemoryEngine) Decay(ctx context.Context) error {
	return e.repo.ApplyTimeDecay(ctx, e.halfLife)
}

// Metrics returns real per-org memory health rollups (record counts by
// layer/status, confidence and decay averages) — replacing the hardcoded
// numbers the learning dashboard used to receive.
func (e *MemoryEngine) Metrics(ctx context.Context, orgID uuid.UUID) (map[string]interface{}, error) {
	if e.db == nil {
		return map[string]interface{}{}, nil
	}

	var total, active int
	var avgConfidence, avgDecay float64
	err := e.db.QueryRow(ctx, `
		SELECT COUNT(*)::int,
		       COUNT(*) FILTER (WHERE status = 'active')::int,
		       COALESCE(AVG(confidence), 0)::float,
		       COALESCE(AVG(decay_score), 0)::float
		FROM memory_records WHERE org_id = $1`, orgID).
		Scan(&total, &active, &avgConfidence, &avgDecay)
	if err != nil {
		return nil, err
	}

	byLayer := map[string]int{}
	rows, err := e.db.Query(ctx, `
		SELECT layer, COUNT(*)::int FROM memory_records
		WHERE org_id = $1 GROUP BY layer`, orgID)
	if err == nil {
		defer rows.Close()
		for rows.Next() {
			var layer string
			var n int
			if rows.Scan(&layer, &n) == nil {
				byLayer[layer] = n
			}
		}
	}

	return map[string]interface{}{
		"total_records":  total,
		"active_records": active,
		"avg_confidence": avgConfidence,
		"avg_decay":      avgDecay,
		"by_layer":       byLayer,
	}, nil
}

func stringsContainsFold(s, substr string) bool {
	return strings.Contains(strings.ToLower(s), strings.ToLower(substr))
}

// RecallSemantic recalls memories by meaning (039): cosine similarity over
// value embeddings, org+layer scoped, expired rows excluded. Falls back to
// nothing (caller uses substring Recall) when the embedder is absent.
func (e *MemoryEngine) RecallSemantic(ctx context.Context, orgID uuid.UUID, layer domain.MemoryLayer, query string, limit int) ([]*domain.MemoryRecord, error) {
	if e.embedder == nil || e.db == nil {
		return nil, nil
	}
	qvec, err := e.embedder.GenerateEmbedding(ctx, query)
	if err != nil {
		return nil, fmt.Errorf("semantic recall: query embedding: %w", err)
	}
	rows, err := e.db.Query(ctx, `
		SELECT id FROM memory_records
		WHERE org_id = $1 AND layer = $2
		  AND value_embedding IS NOT NULL
		  AND (expires_at IS NULL OR expires_at > now())
		  AND 1 - (value_embedding <=> $3::vector) >= 0.45
		ORDER BY value_embedding <=> $3::vector
		LIMIT $4`, orgID, layer, pgVectorLiteral(qvec), limit)
	if err != nil {
		return nil, fmt.Errorf("semantic recall: %w", err)
	}
	defer rows.Close()
	var ids []uuid.UUID
	for rows.Next() {
		var id uuid.UUID
		if rows.Scan(&id) == nil {
			ids = append(ids, id)
		}
	}
	var out []*domain.MemoryRecord
	for _, id := range ids {
		if rec, err := e.repo.GetRecordByID(ctx, id); err == nil {
			out = append(out, rec)
		}
	}
	return out, nil
}

// pgVectorLiteral renders a pgvector literal.
func pgVectorLiteral(v []float64) string {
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
