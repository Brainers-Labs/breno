package infrastructure

import (
	"context"
	"encoding/json"
	"fmt"

	"company-brain/api/internal/intelligence/memory/domain"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

type PostgresMemoryRepository struct {
	db *pgxpool.Pool
}

func NewPostgresMemoryRepository(db *pgxpool.Pool) *PostgresMemoryRepository {
	return &PostgresMemoryRepository{db: db}
}

// ─── Memory Records ──────────────────────────────────────────────────────────

func (r *PostgresMemoryRepository) SaveRecord(ctx context.Context, rec *domain.MemoryRecord) error {
	provBytes, err := json.Marshal(rec.Provenance)
	if err != nil {
		return fmt.Errorf("failed to marshal provenance: %w", err)
	}
	// Ensure envelope has sane defaults (arch §3 mandatory).
	if rec.WorkspaceID == uuid.Nil {
		rec.WorkspaceID = rec.OrgID
	}
	if rec.Sensitivity == "" {
		rec.Sensitivity = "internal"
	}
	if rec.Permissions == nil {
		rec.Permissions = json.RawMessage(`{}`)
	}
	if rec.Scope == "" {
		rec.Scope = "organization"
	}
	if rec.Category == "" {
		rec.Category = domain.CategoryWhatIKnow
	}

	_, err = r.db.Exec(ctx, `
		INSERT INTO memory_records (
			id, org_id, workspace_id, owner_id, source, sensitivity, permissions, scope, category,
			layer, key, value, status, confidence, corroboration, 
			freshness, authority, recency, usage_count, conflict_score, decay_score, 
			provenance, expires_at, last_accessed_at, created_at, updated_at
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17, $18, $19, $20, $21, $22, $23, $24, $25, $26)
		ON CONFLICT (org_id, layer, key) DO UPDATE SET
			workspace_id = EXCLUDED.workspace_id,
			owner_id = EXCLUDED.owner_id,
			source = EXCLUDED.source,
			sensitivity = EXCLUDED.sensitivity,
			permissions = EXCLUDED.permissions,
			scope = EXCLUDED.scope,
			category = EXCLUDED.category,
			value = EXCLUDED.value,
			status = EXCLUDED.status,
			confidence = EXCLUDED.confidence,
			corroboration = EXCLUDED.corroboration,
			freshness = EXCLUDED.freshness,
			authority = EXCLUDED.authority,
			recency = EXCLUDED.recency,
			usage_count = EXCLUDED.usage_count,
			conflict_score = EXCLUDED.conflict_score,
			decay_score = EXCLUDED.decay_score,
			provenance = EXCLUDED.provenance,
			expires_at = EXCLUDED.expires_at,
			last_accessed_at = EXCLUDED.last_accessed_at,
			updated_at = NOW()`,
		rec.ID, rec.OrgID, rec.WorkspaceID, rec.OwnerID, rec.Source, rec.Sensitivity, rec.Permissions, rec.Scope, rec.Category,
		rec.Layer, rec.Key, rec.Value, rec.Status, rec.Confidence, rec.Corroboration,
		rec.Freshness, rec.Authority, rec.Recency, rec.UsageCount, rec.ConflictScore, rec.DecayScore,
		provBytes, rec.ExpiresAt, rec.LastAccessedAt, rec.CreatedAt, rec.UpdatedAt,
	)
	if err != nil {
		return fmt.Errorf("failed to save memory record: %w", err)
	}
	return nil
}

func (r *PostgresMemoryRepository) GetRecord(ctx context.Context, orgID uuid.UUID, layer domain.MemoryLayer, key string) (*domain.MemoryRecord, error) {
	row := r.db.QueryRow(ctx, `
		SELECT id, org_id, workspace_id, owner_id, source, sensitivity, permissions, scope, COALESCE(category, 'what_i_know'),
		       layer, key, value, status, confidence, corroboration, 
		       freshness, authority, recency, usage_count, conflict_score, decay_score, 
		       provenance, expires_at, last_accessed_at, created_at, updated_at
		FROM memory_records
		WHERE org_id = $1 AND layer = $2 AND key = $3`, orgID, layer, key)

	var rec domain.MemoryRecord
	var provBytes []byte
	err := row.Scan(
		&rec.ID, &rec.OrgID, &rec.WorkspaceID, &rec.OwnerID, &rec.Source, &rec.Sensitivity, &rec.Permissions, &rec.Scope, &rec.Category,
		&rec.Layer, &rec.Key, &rec.Value, &rec.Status, &rec.Confidence, &rec.Corroboration,
		&rec.Freshness, &rec.Authority, &rec.Recency, &rec.UsageCount, &rec.ConflictScore, &rec.DecayScore,
		&provBytes, &rec.ExpiresAt, &rec.LastAccessedAt, &rec.CreatedAt, &rec.UpdatedAt,
	)
	if err != nil {
		return nil, err
	}

	if errUnmarshal := json.Unmarshal(provBytes, &rec.Provenance); errUnmarshal != nil {
		return nil, fmt.Errorf("failed to unmarshal provenance: %w", errUnmarshal)
	}

	return &rec, nil
}

func (r *PostgresMemoryRepository) GetRecordByID(ctx context.Context, id uuid.UUID) (*domain.MemoryRecord, error) {
	row := r.db.QueryRow(ctx, `
		SELECT id, org_id, workspace_id, owner_id, source, sensitivity, permissions, scope, COALESCE(category, 'what_i_know'),
		       layer, key, value, status, confidence, corroboration, 
		       freshness, authority, recency, usage_count, conflict_score, decay_score, 
		       provenance, expires_at, last_accessed_at, created_at, updated_at
		FROM memory_records
		WHERE id = $1`, id)

	var rec domain.MemoryRecord
	var provBytes []byte
	err := row.Scan(
		&rec.ID, &rec.OrgID, &rec.WorkspaceID, &rec.OwnerID, &rec.Source, &rec.Sensitivity, &rec.Permissions, &rec.Scope, &rec.Category,
		&rec.Layer, &rec.Key, &rec.Value, &rec.Status, &rec.Confidence, &rec.Corroboration,
		&rec.Freshness, &rec.Authority, &rec.Recency, &rec.UsageCount, &rec.ConflictScore, &rec.DecayScore,
		&provBytes, &rec.ExpiresAt, &rec.LastAccessedAt, &rec.CreatedAt, &rec.UpdatedAt,
	)
	if err != nil {
		return nil, err
	}

	if errUnmarshal := json.Unmarshal(provBytes, &rec.Provenance); errUnmarshal != nil {
		return nil, fmt.Errorf("failed to unmarshal provenance: %w", errUnmarshal)
	}

	return &rec, nil
}

func (r *PostgresMemoryRepository) DeleteRecord(ctx context.Context, orgID uuid.UUID, layer domain.MemoryLayer, key string) error {
	_, err := r.db.Exec(ctx, "DELETE FROM memory_records WHERE org_id = $1 AND layer = $2 AND key = $3", orgID, layer, key)
	return err
}

func (r *PostgresMemoryRepository) ListRecords(ctx context.Context, orgID uuid.UUID, layer domain.MemoryLayer) ([]*domain.MemoryRecord, error) {
	rows, err := r.db.Query(ctx, `
		SELECT id, org_id, workspace_id, owner_id, source, sensitivity, permissions, scope, COALESCE(category, 'what_i_know'),
		       layer, key, value, status, confidence, corroboration, 
		       freshness, authority, recency, usage_count, conflict_score, decay_score, 
		       provenance, expires_at, last_accessed_at, created_at, updated_at
		FROM memory_records
		WHERE org_id = $1 AND layer = $2`, orgID, layer)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var records []*domain.MemoryRecord
	for rows.Next() {
		var rec domain.MemoryRecord
		var provBytes []byte
		errScan := rows.Scan(
			&rec.ID, &rec.OrgID, &rec.WorkspaceID, &rec.OwnerID, &rec.Source, &rec.Sensitivity, &rec.Permissions, &rec.Scope, &rec.Category,
			&rec.Layer, &rec.Key, &rec.Value, &rec.Status, &rec.Confidence, &rec.Corroboration,
			&rec.Freshness, &rec.Authority, &rec.Recency, &rec.UsageCount, &rec.ConflictScore, &rec.DecayScore,
			&provBytes, &rec.ExpiresAt, &rec.LastAccessedAt, &rec.CreatedAt, &rec.UpdatedAt,
		)
		if errScan != nil {
			return nil, errScan
		}
		_ = json.Unmarshal(provBytes, &rec.Provenance)
		records = append(records, &rec)
	}
	return records, nil
}

func (r *PostgresMemoryRepository) ListRecordsFiltered(ctx context.Context, orgID uuid.UUID, layer domain.MemoryLayer, allowedSensitivities []string) ([]*domain.MemoryRecord, error) {
	if len(allowedSensitivities) == 0 {
		return r.ListRecords(ctx, orgID, layer)
	}
	rows, err := r.db.Query(ctx, `
		SELECT id, org_id, workspace_id, owner_id, source, sensitivity, permissions, scope, COALESCE(category, 'what_i_know'),
		       layer, key, value, status, confidence, corroboration, 
		       freshness, authority, recency, usage_count, conflict_score, decay_score, 
		       provenance, expires_at, last_accessed_at, created_at, updated_at
		FROM memory_records
		WHERE org_id = $1 AND layer = $2 AND sensitivity = ANY($3)`, orgID, layer, allowedSensitivities)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var records []*domain.MemoryRecord
	for rows.Next() {
		var rec domain.MemoryRecord
		var provBytes []byte
		errScan := rows.Scan(
			&rec.ID, &rec.OrgID, &rec.WorkspaceID, &rec.OwnerID, &rec.Source, &rec.Sensitivity, &rec.Permissions, &rec.Scope, &rec.Category,
			&rec.Layer, &rec.Key, &rec.Value, &rec.Status, &rec.Confidence, &rec.Corroboration,
			&rec.Freshness, &rec.Authority, &rec.Recency, &rec.UsageCount, &rec.ConflictScore, &rec.DecayScore,
			&provBytes, &rec.ExpiresAt, &rec.LastAccessedAt, &rec.CreatedAt, &rec.UpdatedAt,
		)
		if errScan != nil {
			return nil, errScan
		}
		_ = json.Unmarshal(provBytes, &rec.Provenance)
		records = append(records, &rec)
	}
	return records, nil
}

func (r *PostgresMemoryRepository) ListRecordsByCategory(ctx context.Context, workspaceID uuid.UUID, category domain.PersonalCategory, limit int) ([]*domain.MemoryRecord, error) {
	if limit <= 0 || limit > 100 {
		limit = 50
	}
	rows, err := r.db.Query(ctx, `
		SELECT id, org_id, workspace_id, owner_id, source, sensitivity, permissions, scope, COALESCE(category, 'what_i_know'),
		       layer, key, value, status, confidence, corroboration, 
		       freshness, authority, recency, usage_count, conflict_score, decay_score, 
		       provenance, expires_at, last_accessed_at, created_at, updated_at
		FROM memory_records
		WHERE workspace_id = $1 AND category = $2 AND status != 'Forgotten'
		ORDER BY updated_at DESC
		LIMIT $3`, workspaceID, category, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var records []*domain.MemoryRecord
	for rows.Next() {
		var rec domain.MemoryRecord
		var provBytes []byte
		errScan := rows.Scan(
			&rec.ID, &rec.OrgID, &rec.WorkspaceID, &rec.OwnerID, &rec.Source, &rec.Sensitivity, &rec.Permissions, &rec.Scope, &rec.Category,
			&rec.Layer, &rec.Key, &rec.Value, &rec.Status, &rec.Confidence, &rec.Corroboration,
			&rec.Freshness, &rec.Authority, &rec.Recency, &rec.UsageCount, &rec.ConflictScore, &rec.DecayScore,
			&provBytes, &rec.ExpiresAt, &rec.LastAccessedAt, &rec.CreatedAt, &rec.UpdatedAt,
		)
		if errScan != nil {
			return nil, errScan
		}
		_ = json.Unmarshal(provBytes, &rec.Provenance)
		records = append(records, &rec)
	}
	return records, nil
}

func (r *PostgresMemoryRepository) GetTaxonomyCounts(ctx context.Context, workspaceID uuid.UUID) (map[domain.PersonalCategory]int, error) {
	rows, err := r.db.Query(ctx, `
		SELECT COALESCE(category, 'what_i_know'), COUNT(*)::int
		FROM memory_records
		WHERE workspace_id = $1 AND status != 'Forgotten'
		GROUP BY category`, workspaceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	counts := make(map[domain.PersonalCategory]int)
	for _, cat := range domain.AllPersonalCategories {
		counts[cat] = 0
	}

	for rows.Next() {
		var cat domain.PersonalCategory
		var count int
		if errScan := rows.Scan(&cat, &count); errScan != nil {
			return nil, errScan
		}
		counts[cat] = count
	}
	return counts, nil
}

func (r *PostgresMemoryRepository) ListOrgIDs(ctx context.Context) ([]uuid.UUID, error) {
	rows, err := r.db.Query(ctx, "SELECT DISTINCT org_id FROM memory_records")
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var orgIDs []uuid.UUID
	for rows.Next() {
		var orgID uuid.UUID
		if errScan := rows.Scan(&orgID); errScan != nil {
			return nil, errScan
		}
		orgIDs = append(orgIDs, orgID)
	}
	return orgIDs, rows.Err()
}

// ─── Decisions ────────────────────────────────────────────────────────────────

func (r *PostgresMemoryRepository) SaveDecision(ctx context.Context, d *domain.DecisionMemory) error {
	altBytes, _ := json.Marshal(d.Alternatives)
	rejBytes, _ := json.Marshal(d.RejectedAlternatives)
	evBytes, _ := json.Marshal(d.EvidenceRefs)

	_, err := r.db.Exec(ctx, `
		INSERT INTO decision_memory (
			id, org_id, decision_name, description, decided_by, rationale, 
			alternatives, rejected_alternatives, tradeoffs, expected_outcome, 
			actual_outcome, review_date, evidence_refs, created_at, updated_at
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15)
		ON CONFLICT (id) DO UPDATE SET
			decision_name = EXCLUDED.decision_name,
			description = EXCLUDED.description,
			rationale = EXCLUDED.rationale,
			alternatives = EXCLUDED.alternatives,
			rejected_alternatives = EXCLUDED.rejected_alternatives,
			tradeoffs = EXCLUDED.tradeoffs,
			expected_outcome = EXCLUDED.expected_outcome,
			actual_outcome = EXCLUDED.actual_outcome,
			review_date = EXCLUDED.review_date,
			evidence_refs = EXCLUDED.evidence_refs,
			updated_at = NOW()`,
		d.ID, d.OrgID, d.DecisionName, d.Description, d.DecidedBy, d.Rationale,
		altBytes, rejBytes, d.Tradeoffs, d.ExpectedOutcome, d.ActualOutcome, d.ReviewDate, evBytes,
		d.CreatedAt, d.UpdatedAt,
	)
	return err
}

func (r *PostgresMemoryRepository) GetDecision(ctx context.Context, orgID uuid.UUID, id uuid.UUID) (*domain.DecisionMemory, error) {
	row := r.db.QueryRow(ctx, `
		SELECT id, org_id, decision_name, description, decided_by, rationale, 
		       alternatives, rejected_alternatives, tradeoffs, expected_outcome, 
		       actual_outcome, review_date, evidence_refs, created_at, updated_at
		FROM decision_memory
		WHERE org_id = $1 AND id = $2`, orgID, id)

	var d domain.DecisionMemory
	var altBytes, rejBytes, evBytes []byte
	err := row.Scan(
		&d.ID, &d.OrgID, &d.DecisionName, &d.Description, &d.DecidedBy, &d.Rationale,
		&altBytes, &rejBytes, &d.Tradeoffs, &d.ExpectedOutcome, &d.ActualOutcome, &d.ReviewDate, &evBytes,
		&d.CreatedAt, &d.UpdatedAt,
	)
	if err != nil {
		return nil, err
	}

	_ = json.Unmarshal(altBytes, &d.Alternatives)
	_ = json.Unmarshal(rejBytes, &d.RejectedAlternatives)
	_ = json.Unmarshal(evBytes, &d.EvidenceRefs)

	return &d, nil
}

func (r *PostgresMemoryRepository) ListDecisions(ctx context.Context, orgID uuid.UUID) ([]*domain.DecisionMemory, error) {
	rows, err := r.db.Query(ctx, `
		SELECT id, org_id, decision_name, description, decided_by, rationale, 
		       alternatives, rejected_alternatives, tradeoffs, expected_outcome, 
		       actual_outcome, review_date, evidence_refs, created_at, updated_at
		FROM decision_memory
		WHERE org_id = $1`, orgID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var decisions []*domain.DecisionMemory
	for rows.Next() {
		var d domain.DecisionMemory
		var altBytes, rejBytes, evBytes []byte
		errScan := rows.Scan(
			&d.ID, &d.OrgID, &d.DecisionName, &d.Description, &d.DecidedBy, &d.Rationale,
			&altBytes, &rejBytes, &d.Tradeoffs, &d.ExpectedOutcome, &d.ActualOutcome, &d.ReviewDate, &evBytes,
			&d.CreatedAt, &d.UpdatedAt,
		)
		if errScan != nil {
			return nil, errScan
		}
		_ = json.Unmarshal(altBytes, &d.Alternatives)
		_ = json.Unmarshal(rejBytes, &d.RejectedAlternatives)
		_ = json.Unmarshal(evBytes, &d.EvidenceRefs)
		decisions = append(decisions, &d)
	}
	return decisions, nil
}

// ─── Executions ──────────────────────────────────────────────────────────────

func (r *PostgresMemoryRepository) SaveExecution(ctx context.Context, e *domain.ExecutionMemory) error {
	planBytes, _ := json.Marshal(e.Plan)
	actBytes, _ := json.Marshal(e.Actions)
	failBytes, _ := json.Marshal(e.Failures)

	_, err := r.db.Exec(ctx, `
		INSERT INTO execution_memory (
			id, org_id, agent_name, action_taken, status, goal, plan, actions, results, failures, retries, duration_ms, cost, created_at
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14)`,
		e.ID, e.OrgID, e.AgentName, e.ActionTaken, e.Status, e.Goal, planBytes, actBytes, e.Results, failBytes, e.Retries, e.DurationMS, e.Cost, e.CreatedAt,
	)
	return err
}

func (r *PostgresMemoryRepository) ListExecutions(ctx context.Context, orgID uuid.UUID, agentName string) ([]*domain.ExecutionMemory, error) {
	rows, err := r.db.Query(ctx, `
		SELECT id, org_id, agent_name, action_taken, status, goal, plan, actions, results, failures, retries, duration_ms, cost, created_at
		FROM execution_memory
		WHERE org_id = $1 AND agent_name = $2`, orgID, agentName)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var list []*domain.ExecutionMemory
	for rows.Next() {
		var e domain.ExecutionMemory
		var planBytes, actBytes, failBytes []byte
		errScan := rows.Scan(
			&e.ID, &e.OrgID, &e.AgentName, &e.ActionTaken, &e.Status, &e.Goal, &planBytes, &actBytes, &e.Results, &failBytes, &e.Retries, &e.DurationMS, &e.Cost, &e.CreatedAt,
		)
		if errScan != nil {
			return nil, errScan
		}
		_ = json.Unmarshal(planBytes, &e.Plan)
		_ = json.Unmarshal(actBytes, &e.Actions)
		_ = json.Unmarshal(failBytes, &e.Failures)
		list = append(list, &e)
	}
	return list, nil
}

// ─── Conversations ───────────────────────────────────────────────────────────

func (r *PostgresMemoryRepository) SaveConversation(ctx context.Context, c *domain.ConversationMemory) error {
	turnsBytes, _ := json.Marshal(c.Turns)
	topicsBytes, _ := json.Marshal(c.Topics)
	entitiesBytes, _ := json.Marshal(c.ReferencedEntities)

	_, err := r.db.Exec(ctx, `
		INSERT INTO conversation_memory (
			id, org_id, session_id, user_id, messages, turns, summaries, topics, referenced_entities, created_at, updated_at
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11)
		ON CONFLICT (id) DO UPDATE SET
			messages = EXCLUDED.messages,
			turns = EXCLUDED.turns,
			summaries = EXCLUDED.summaries,
			topics = EXCLUDED.topics,
			referenced_entities = EXCLUDED.referenced_entities,
			updated_at = NOW()`,
		c.ID, c.OrgID, c.SessionID, c.UserID, c.Messages, turnsBytes, c.Summaries, topicsBytes, entitiesBytes, c.CreatedAt, c.UpdatedAt,
	)
	return err
}

func (r *PostgresMemoryRepository) GetConversation(ctx context.Context, orgID uuid.UUID, sessionID uuid.UUID) (*domain.ConversationMemory, error) {
	row := r.db.QueryRow(ctx, `
		SELECT id, org_id, session_id, user_id, messages, turns, summaries, topics, referenced_entities, created_at, updated_at
		FROM conversation_memory
		WHERE org_id = $1 AND session_id = $2`, orgID, sessionID)

	var c domain.ConversationMemory
	var turnsBytes, topicsBytes, entitiesBytes []byte
	err := row.Scan(
		&c.ID, &c.OrgID, &c.SessionID, &c.UserID, &c.Messages, &turnsBytes, &c.Summaries, &topicsBytes, &entitiesBytes, &c.CreatedAt, &c.UpdatedAt,
	)
	if err != nil {
		return nil, err
	}

	_ = json.Unmarshal(turnsBytes, &c.Turns)
	_ = json.Unmarshal(topicsBytes, &c.Topics)
	_ = json.Unmarshal(entitiesBytes, &c.ReferencedEntities)

	return &c, nil
}

// ─── Signals ─────────────────────────────────────────────────────────────────

func (r *PostgresMemoryRepository) SaveSignal(ctx context.Context, s *domain.KnowledgeSignal) error {
	_, err := r.db.Exec(ctx, `
		INSERT INTO knowledge_signals (
			id, org_id, entity_id, user_id, signal_type, question, raw_score, decayed_score, created_at
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)`,
		s.ID, s.OrgID, s.EntityID, s.UserID, s.SignalType, s.Question, s.RawScore, s.DecayedScore, s.CreatedAt,
	)
	return err
}

func (r *PostgresMemoryRepository) ListSignals(ctx context.Context, orgID uuid.UUID, entityID uuid.UUID) ([]*domain.KnowledgeSignal, error) {
	rows, err := r.db.Query(ctx, `
		SELECT id, org_id, entity_id, user_id, signal_type, question, raw_score, decayed_score, created_at
		FROM knowledge_signals
		WHERE org_id = $1 AND entity_id = $2`, orgID, entityID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var list []*domain.KnowledgeSignal
	for rows.Next() {
		var s domain.KnowledgeSignal
		errScan := rows.Scan(
			&s.ID, &s.OrgID, &s.EntityID, &s.UserID, &s.SignalType, &s.Question, &s.RawScore, &s.DecayedScore, &s.CreatedAt,
		)
		if errScan != nil {
			return nil, errScan
		}
		list = append(list, &s)
	}
	return list, nil
}

// ─── Time Decayer ────────────────────────────────────────────────────────────

func (r *PostgresMemoryRepository) ApplyTimeDecay(ctx context.Context, halfLifeDays float64) error {
	// 1. Decay the decayed_score parameter in knowledge_signals using exponential math
	// score = raw_score * 2^(-days_since_creation/half_life)
	// In SQL: score * power(2.0, - (extract(epoch from (now() - created_at)) / 86400.0) / half_life)
	_, err := r.db.Exec(ctx, `
		UPDATE knowledge_signals
		SET decayed_score = raw_score * power(2.0, - (extract(epoch from (now() - created_at)) / 86400.0) / $1)`,
		halfLifeDays,
	)
	if err != nil {
		return fmt.Errorf("failed to decay knowledge signals: %w", err)
	}

	// 2. Recalculate trust signals (decay_score) on memory records
	// Based on sum of decayed_score of related signals.
	// For G3, we apply time-decay updates directly to records where last_accessed_at was old.
	_, err = r.db.Exec(ctx, `
		UPDATE memory_records
		SET decay_score = decay_score * power(2.0, - (extract(epoch from (now() - last_accessed_at)) / 86400.0) / $1)
		WHERE layer = 'long_term'`,
		halfLifeDays,
	)
	return err
}
