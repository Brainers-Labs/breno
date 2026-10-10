package infrastructure

import (
	"company-brain/api/internal/infrastructure/database/postgres"
	"context"
	"encoding/json"
	"fmt"
	"time"

	"company-brain/api/internal/intelligence/memory/domain"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

// visibleClause returns the SQL condition limiting memory_records to rows the
// caller may see (private rows only for their owner), bound to placeholder
// $argPos. Background maintenance marked with domain.AsSystem sees every row.
func visibleClause(ctx context.Context, argPos int) (string, []any) {
	if domain.IsSystem(ctx) {
		return "", nil
	}
	return fmt.Sprintf(" AND (scope <> 'private' OR owner_id = $%d)", argPos), []any{domain.ViewerFrom(ctx)}
}

// normalizeScope maps pre-075 scope values written by older call sites.
func normalizeScope(rec *domain.MemoryRecord) {
	switch rec.Scope {
	case domain.ScopePrivate, domain.ScopeWorkspace:
	case "personal":
		if rec.OwnerID != nil && *rec.OwnerID != uuid.Nil {
			rec.Scope = domain.ScopePrivate
		} else {
			rec.Scope = domain.ScopeWorkspace
		}
	default:
		rec.Scope = domain.ScopeWorkspace
	}
}

type PostgresMemoryRepository struct {
	db *pgxpool.Pool
}

func NewPostgresMemoryRepository(db *pgxpool.Pool) *PostgresMemoryRepository {
	return &PostgresMemoryRepository{db: db}
}

// ─── Memory Records ──────────────────────────────────────────────────────────

func (r *PostgresMemoryRepository) SaveRecord(ctx context.Context, rec *domain.MemoryRecord) error {
	ctx = postgres.ScopeToOrg(ctx, rec.OrgID)
	args, err := recordArgs(rec)
	if err != nil {
		return err
	}
	tag, err := r.db.Exec(ctx, recordUpsertSQL, args...)
	if err != nil {
		return fmt.Errorf("failed to save memory record: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return domain.ErrNotVisible
	}
	return nil
}

// recordUpsertSQL inserts a record or updates the one holding its key.
// The conflict update never lets one user overwrite (or take over) a
// private memory belonging to someone else: it applies only when the owner
// is unchanged, or when neither the stored nor the incoming row is private.
const recordUpsertSQL = `
		INSERT INTO memory_records (
			id, org_id, workspace_id, owner_id, source, sensitivity, permissions, scope, category,
			layer, key, value, status, confidence, corroboration, 
			freshness, authority, recency, usage_count, conflict_score, decay_score, 
			provenance, expires_at, last_accessed_at, created_at, updated_at,
			valid_from, valid_until, observed_at, supersedes, verification
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17, $18, $19, $20, $21, $22, $23, $24, $25, $26,
			$27, $28, $29, $30, $31)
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
			valid_until = EXCLUDED.valid_until,
			verification = EXCLUDED.verification,
			updated_at = NOW()
		WHERE memory_records.owner_id IS NOT DISTINCT FROM EXCLUDED.owner_id
		   OR (memory_records.scope <> 'private' AND EXCLUDED.scope <> 'private')`

// recordArgs fills envelope defaults on rec and returns recordUpsertSQL's arguments.
func recordArgs(rec *domain.MemoryRecord) ([]any, error) {
	provBytes, err := json.Marshal(rec.Provenance)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal provenance: %w", err)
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
	normalizeScope(rec)
	if rec.Category == "" {
		rec.Category = domain.CategoryWhatIKnow
	}
	now := time.Now()
	validFrom, observedAt := rec.ValidFrom, rec.ObservedAt
	if validFrom.IsZero() {
		validFrom = now
	}
	if observedAt.IsZero() {
		observedAt = now
	}
	verification := rec.Verification
	if verification == "" {
		verification = domain.VerificationUnverified
	}
	rec.ValidFrom, rec.ObservedAt, rec.Verification = validFrom, observedAt, verification

	return []any{
		rec.ID, rec.OrgID, rec.WorkspaceID, rec.OwnerID, rec.Source, rec.Sensitivity, rec.Permissions, rec.Scope, rec.Category,
		rec.Layer, rec.Key, rec.Value, rec.Status, rec.Confidence, rec.Corroboration,
		rec.Freshness, rec.Authority, rec.Recency, rec.UsageCount, rec.ConflictScore, rec.DecayScore,
		provBytes, rec.ExpiresAt, rec.LastAccessedAt, rec.CreatedAt, rec.UpdatedAt,
		validFrom, rec.ValidUntil, observedAt, rec.Supersedes, verification,
	}, nil
}

func (r *PostgresMemoryRepository) GetRecord(ctx context.Context, orgID uuid.UUID, layer domain.MemoryLayer, key string) (*domain.MemoryRecord, error) {
	ctx = postgres.ScopeToOrg(ctx, orgID)
	vis, visArgs := visibleClause(ctx, 4)
	row := r.db.QueryRow(ctx, `
		SELECT id, org_id, workspace_id, owner_id, source, sensitivity, permissions, scope, COALESCE(category, 'what_i_know'),
		       layer, key, value, status, confidence, corroboration, 
		       freshness, authority, recency, usage_count, conflict_score, decay_score, 
		       provenance, expires_at, last_accessed_at, created_at, updated_at,
		       COALESCE(valid_from, created_at), valid_until, COALESCE(observed_at, created_at), supersedes, superseded_by, verification
		FROM memory_records
		WHERE org_id = $1 AND layer = $2 AND key = $3`+vis, append([]any{orgID, layer, key}, visArgs...)...)

	var rec domain.MemoryRecord
	var provBytes []byte
	err := row.Scan(
		&rec.ID, &rec.OrgID, &rec.WorkspaceID, &rec.OwnerID, &rec.Source, &rec.Sensitivity, &rec.Permissions, &rec.Scope, &rec.Category,
		&rec.Layer, &rec.Key, &rec.Value, &rec.Status, &rec.Confidence, &rec.Corroboration,
		&rec.Freshness, &rec.Authority, &rec.Recency, &rec.UsageCount, &rec.ConflictScore, &rec.DecayScore,
		&provBytes, &rec.ExpiresAt, &rec.LastAccessedAt, &rec.CreatedAt, &rec.UpdatedAt,
		&rec.ValidFrom, &rec.ValidUntil, &rec.ObservedAt, &rec.Supersedes, &rec.SupersededBy, &rec.Verification,
	)
	if err != nil {
		return nil, err
	}

	if errUnmarshal := json.Unmarshal(provBytes, &rec.Provenance); errUnmarshal != nil {
		return nil, fmt.Errorf("failed to unmarshal provenance: %w", errUnmarshal)
	}

	return &rec, nil
}

func (r *PostgresMemoryRepository) GetRecordByID(ctx context.Context, orgID uuid.UUID, id uuid.UUID) (*domain.MemoryRecord, error) {
	ctx = postgres.ScopeToOrg(ctx, orgID)
	vis, visArgs := visibleClause(ctx, 3)
	row := r.db.QueryRow(ctx, `
		SELECT id, org_id, workspace_id, owner_id, source, sensitivity, permissions, scope, COALESCE(category, 'what_i_know'),
		       layer, key, value, status, confidence, corroboration,
		       freshness, authority, recency, usage_count, conflict_score, decay_score,
		       provenance, expires_at, last_accessed_at, created_at, updated_at,
		       COALESCE(valid_from, created_at), valid_until, COALESCE(observed_at, created_at), supersedes, superseded_by, verification
		FROM memory_records
		WHERE org_id = $1 AND id = $2`+vis, append([]any{orgID, id}, visArgs...)...)

	var rec domain.MemoryRecord
	var provBytes []byte
	err := row.Scan(
		&rec.ID, &rec.OrgID, &rec.WorkspaceID, &rec.OwnerID, &rec.Source, &rec.Sensitivity, &rec.Permissions, &rec.Scope, &rec.Category,
		&rec.Layer, &rec.Key, &rec.Value, &rec.Status, &rec.Confidence, &rec.Corroboration,
		&rec.Freshness, &rec.Authority, &rec.Recency, &rec.UsageCount, &rec.ConflictScore, &rec.DecayScore,
		&provBytes, &rec.ExpiresAt, &rec.LastAccessedAt, &rec.CreatedAt, &rec.UpdatedAt,
		&rec.ValidFrom, &rec.ValidUntil, &rec.ObservedAt, &rec.Supersedes, &rec.SupersededBy, &rec.Verification,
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
	ctx = postgres.ScopeToOrg(ctx, orgID)
	vis, visArgs := visibleClause(ctx, 4)
	_, err := r.db.Exec(ctx, "DELETE FROM memory_records WHERE org_id = $1 AND layer = $2 AND key = $3"+vis, append([]any{orgID, layer, key}, visArgs...)...)
	return err
}

func (r *PostgresMemoryRepository) ListRecords(ctx context.Context, orgID uuid.UUID, layer domain.MemoryLayer) ([]*domain.MemoryRecord, error) {
	ctx = postgres.ScopeToOrg(ctx, orgID)
	vis, visArgs := visibleClause(ctx, 3)
	rows, err := r.db.Query(ctx, `
		SELECT id, org_id, workspace_id, owner_id, source, sensitivity, permissions, scope, COALESCE(category, 'what_i_know'),
		       layer, key, value, status, confidence, corroboration, 
		       freshness, authority, recency, usage_count, conflict_score, decay_score, 
		       provenance, expires_at, last_accessed_at, created_at, updated_at,
		       COALESCE(valid_from, created_at), valid_until, COALESCE(observed_at, created_at), supersedes, superseded_by, verification
		FROM memory_records
		WHERE org_id = $1 AND layer = $2`+vis, append([]any{orgID, layer}, visArgs...)...)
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
			&rec.ValidFrom, &rec.ValidUntil, &rec.ObservedAt, &rec.Supersedes, &rec.SupersededBy, &rec.Verification,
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
	ctx = postgres.ScopeToOrg(ctx, orgID)
	if len(allowedSensitivities) == 0 {
		return r.ListRecords(ctx, orgID, layer)
	}
	vis, visArgs := visibleClause(ctx, 4)
	rows, err := r.db.Query(ctx, `
		SELECT id, org_id, workspace_id, owner_id, source, sensitivity, permissions, scope, COALESCE(category, 'what_i_know'),
		       layer, key, value, status, confidence, corroboration, 
		       freshness, authority, recency, usage_count, conflict_score, decay_score, 
		       provenance, expires_at, last_accessed_at, created_at, updated_at,
		       COALESCE(valid_from, created_at), valid_until, COALESCE(observed_at, created_at), supersedes, superseded_by, verification
		FROM memory_records
		WHERE org_id = $1 AND layer = $2 AND sensitivity = ANY($3)`+vis, append([]any{orgID, layer, allowedSensitivities}, visArgs...)...)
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
			&rec.ValidFrom, &rec.ValidUntil, &rec.ObservedAt, &rec.Supersedes, &rec.SupersededBy, &rec.Verification,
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
	ctx = postgres.ScopeToOrg(ctx, workspaceID)
	if limit <= 0 || limit > 100 {
		limit = 50
	}
	vis, visArgs := visibleClause(ctx, 4)
	rows, err := r.db.Query(ctx, `
		SELECT id, org_id, workspace_id, owner_id, source, sensitivity, permissions, scope, COALESCE(category, 'what_i_know'),
		       layer, key, value, status, confidence, corroboration, 
		       freshness, authority, recency, usage_count, conflict_score, decay_score, 
		       provenance, expires_at, last_accessed_at, created_at, updated_at,
		       COALESCE(valid_from, created_at), valid_until, COALESCE(observed_at, created_at), supersedes, superseded_by, verification
		FROM memory_records
		WHERE workspace_id = $1 AND category = $2 AND status != 'Forgotten'`+vis+`
		ORDER BY updated_at DESC
		LIMIT $3`, append([]any{workspaceID, category, limit}, visArgs...)...)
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
			&rec.ValidFrom, &rec.ValidUntil, &rec.ObservedAt, &rec.Supersedes, &rec.SupersededBy, &rec.Verification,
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
	ctx = postgres.ScopeToOrg(ctx, workspaceID)
	vis, visArgs := visibleClause(ctx, 2)
	rows, err := r.db.Query(ctx, `
		SELECT COALESCE(category, 'what_i_know'), COUNT(*)::int
		FROM memory_records
		WHERE workspace_id = $1 AND status != 'Forgotten'`+vis+`
		GROUP BY category`, append([]any{workspaceID}, visArgs...)...)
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
	// Enumerate from organizations (not under RLS): memory_records itself is
	// only visible org by org.
	rows, err := r.db.Query(ctx, "SELECT id FROM organizations WHERE deleted_at IS NULL")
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
	ctx = postgres.ScopeToOrg(ctx, d.OrgID)
	altBytes, _ := json.Marshal(d.Alternatives)
	rejBytes, _ := json.Marshal(d.RejectedAlternatives)
	evBytes, _ := json.Marshal(d.EvidenceRefs)
	if d.DecidedAt.IsZero() {
		d.DecidedAt = d.CreatedAt
	}
	if d.Status == "" {
		d.Status = "active"
	}
	if d.SourceType == "" {
		d.SourceType = "user"
	}
	// A decision taken from a source (a meeting) is recorded once per source:
	// rebuilding the recap updates it rather than duplicating it.
	conflict := `ON CONFLICT (id) DO UPDATE SET`
	if d.SourceID != "" {
		conflict = `ON CONFLICT (org_id, source_type, source_id, decision_name) WHERE source_id <> '' DO UPDATE SET`
	}
	return r.db.QueryRow(ctx, `
		INSERT INTO decision_memory (
			id, org_id, decision_name, description, decided_by, rationale,
			alternatives, rejected_alternatives, tradeoffs, expected_outcome,
			actual_outcome, review_date, evidence_refs, created_at, updated_at,
			decided_at, status, supersedes, superseded_by, source_type, source_id
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17, $18, $19, $20, $21)
		`+conflict+`
			description = EXCLUDED.description,
			rationale = EXCLUDED.rationale,
			alternatives = EXCLUDED.alternatives,
			rejected_alternatives = EXCLUDED.rejected_alternatives,
			tradeoffs = EXCLUDED.tradeoffs,
			expected_outcome = EXCLUDED.expected_outcome,
			actual_outcome = EXCLUDED.actual_outcome,
			review_date = EXCLUDED.review_date,
			evidence_refs = EXCLUDED.evidence_refs,
			decided_at = EXCLUDED.decided_at,
			status = EXCLUDED.status,
			superseded_by = EXCLUDED.superseded_by,
			updated_at = NOW()
		RETURNING id`,
		d.ID, d.OrgID, d.DecisionName, d.Description, d.DecidedBy, d.Rationale,
		altBytes, rejBytes, d.Tradeoffs, d.ExpectedOutcome, d.ActualOutcome, d.ReviewDate, evBytes,
		d.CreatedAt, d.UpdatedAt,
		d.DecidedAt, d.Status, d.Supersedes, d.SupersededBy, d.SourceType, d.SourceID,
	).Scan(&d.ID)
}

func (r *PostgresMemoryRepository) GetDecision(ctx context.Context, orgID uuid.UUID, id uuid.UUID) (*domain.DecisionMemory, error) {
	ctx = postgres.ScopeToOrg(ctx, orgID)
	row := r.db.QueryRow(ctx, `
		SELECT id, org_id, decision_name, description, decided_by, rationale,
		       alternatives, rejected_alternatives, tradeoffs, expected_outcome,
		       actual_outcome, review_date, evidence_refs, created_at, updated_at,
		       COALESCE(decided_at, created_at), status, supersedes, superseded_by, source_type, source_id
		FROM decision_memory
		WHERE org_id = $1 AND id = $2`, orgID, id)

	var d domain.DecisionMemory
	var altBytes, rejBytes, evBytes []byte
	err := row.Scan(
		&d.ID, &d.OrgID, &d.DecisionName, &d.Description, &d.DecidedBy, &d.Rationale,
		&altBytes, &rejBytes, &d.Tradeoffs, &d.ExpectedOutcome, &d.ActualOutcome, &d.ReviewDate, &evBytes,
		&d.CreatedAt, &d.UpdatedAt,
		&d.DecidedAt, &d.Status, &d.Supersedes, &d.SupersededBy, &d.SourceType, &d.SourceID,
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
	ctx = postgres.ScopeToOrg(ctx, orgID)
	rows, err := r.db.Query(ctx, `
		SELECT id, org_id, decision_name, description, decided_by, rationale,
		       alternatives, rejected_alternatives, tradeoffs, expected_outcome,
		       actual_outcome, review_date, evidence_refs, created_at, updated_at,
		       COALESCE(decided_at, created_at), status, supersedes, superseded_by, source_type, source_id
		FROM decision_memory
		WHERE org_id = $1
		ORDER BY COALESCE(decided_at, created_at) DESC`, orgID)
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
			&d.DecidedAt, &d.Status, &d.Supersedes, &d.SupersededBy, &d.SourceType, &d.SourceID,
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
	ctx = postgres.ScopeToOrg(ctx, e.OrgID)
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
	ctx = postgres.ScopeToOrg(ctx, orgID)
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
	ctx = postgres.ScopeToOrg(ctx, c.OrgID)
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
	ctx = postgres.ScopeToOrg(ctx, orgID)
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
	ctx = postgres.ScopeToOrg(ctx, s.OrgID)
	_, err := r.db.Exec(ctx, `
		INSERT INTO knowledge_signals (
			id, org_id, entity_id, user_id, signal_type, question, raw_score, decayed_score, created_at
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)`,
		s.ID, s.OrgID, s.EntityID, s.UserID, s.SignalType, s.Question, s.RawScore, s.DecayedScore, s.CreatedAt,
	)
	return err
}

func (r *PostgresMemoryRepository) ListSignals(ctx context.Context, orgID uuid.UUID, entityID uuid.UUID) ([]*domain.KnowledgeSignal, error) {
	ctx = postgres.ScopeToOrg(ctx, orgID)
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
	// memory_records is under RLS, so decay runs org by org.
	orgIDs, err := r.ListOrgIDs(ctx)
	if err != nil {
		return err
	}
	for _, orgID := range orgIDs {
		if _, err := r.db.Exec(postgres.WithOrgID(ctx, orgID), `
			UPDATE memory_records
			SET decay_score = decay_score * power(2.0, - (extract(epoch from (now() - last_accessed_at)) / 86400.0) / $1)
			WHERE layer = 'long_term' AND org_id = $2`,
			halfLifeDays, orgID,
		); err != nil {
			return err
		}
	}
	return nil
}
