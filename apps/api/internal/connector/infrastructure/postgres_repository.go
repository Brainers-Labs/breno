package infrastructure

import (
	"company-brain/api/internal/infrastructure/database/postgres"
	"context"
	"encoding/json"
	"fmt"
	"github.com/google/uuid"
	"time"

	"company-brain/api/internal/connector/domain"
	"company-brain/api/internal/connector/scheduler"
	"github.com/jackc/pgx/v5/pgxpool"
)

// PostgresConnectorRepository implements domain.ConnectorRepository using PostgreSQL.
type PostgresConnectorRepository struct {
	db     *pgxpool.Pool
	cipher CredentialCipher
}

// SetCredentialCipher enables encryption of connector credentials at rest.
// Without it, credentials are stored as supplied (development only).
func (r *PostgresConnectorRepository) SetCredentialCipher(c CredentialCipher) { r.cipher = c }

// NewPostgresConnectorRepository creates a new Postgres-backed repository.
func NewPostgresConnectorRepository(db *pgxpool.Pool) *PostgresConnectorRepository {
	return &PostgresConnectorRepository{db: db}
}

// ─── Connector CRUD ──────────────────────────────────────────────────────────

func (r *PostgresConnectorRepository) CreateConnector(ctx context.Context, c *domain.Connector) error {
	_, err := r.db.Exec(ctx, `
		INSERT INTO connectors (id, org_id, name, provider_name, state, sync_policy, enabled, created_at, updated_at, created_by, updated_by)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11)`,
		c.ID, c.OrgID, c.Name, c.ProviderName, string(c.State), string(c.SyncPolicy),
		c.Enabled, c.CreatedAt, c.UpdatedAt, c.CreatedBy, c.UpdatedBy,
	)
	return err
}

func (r *PostgresConnectorRepository) GetConnector(ctx context.Context, orgID, connectorID string) (*domain.Connector, error) {
	row := r.db.QueryRow(ctx, `
		SELECT id, org_id, name, provider_name, state, sync_policy, enabled, created_at, updated_at, deleted_at,
		       COALESCE(connected_by, created_by)::text
		FROM connectors WHERE id=$1 AND org_id=$2 AND auth_backend = 'native' AND deleted_at IS NULL`, connectorID, orgID)

	c := &domain.Connector{}
	var state, policy string
	err := row.Scan(&c.ID, &c.OrgID, &c.Name, &c.ProviderName, &state, &policy, &c.Enabled,
		&c.CreatedAt, &c.UpdatedAt, &c.DeletedAt, &c.CreatedBy)
	if err != nil {
		return nil, fmt.Errorf("connector not found: %w", err)
	}
	c.State = domain.ConnectorState(state)
	c.SyncPolicy = domain.SyncPolicy(policy)
	return c, nil
}

func (r *PostgresConnectorRepository) ListConnectors(ctx context.Context, orgID string) ([]*domain.Connector, error) {
	rows, err := r.db.Query(ctx, `
		SELECT id, org_id, name, provider_name, state, sync_policy, enabled, created_at, updated_at
		FROM connectors WHERE org_id=$1 AND auth_backend = 'native' AND deleted_at IS NULL ORDER BY created_at DESC`, orgID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var connectors []*domain.Connector
	for rows.Next() {
		c := &domain.Connector{}
		var state, policy string
		if err := rows.Scan(&c.ID, &c.OrgID, &c.Name, &c.ProviderName, &state, &policy,
			&c.Enabled, &c.CreatedAt, &c.UpdatedAt); err != nil {
			return nil, err
		}
		c.State = domain.ConnectorState(state)
		c.SyncPolicy = domain.SyncPolicy(policy)
		connectors = append(connectors, c)
	}
	return connectors, nil
}

func (r *PostgresConnectorRepository) UpdateConnector(ctx context.Context, c *domain.Connector) error {
	c.UpdatedAt = time.Now()
	_, err := r.db.Exec(ctx, `
		UPDATE connectors SET name=$1, sync_policy=$2, enabled=$3, updated_at=$4, updated_by=$5
		WHERE id=$6 AND org_id=$7`,
		c.Name, string(c.SyncPolicy), c.Enabled, c.UpdatedAt, c.UpdatedBy, c.ID, c.OrgID)
	return err
}

func (r *PostgresConnectorRepository) UpdateConnectorState(ctx context.Context, connectorID string, state domain.ConnectorState) error {
	_, err := r.db.Exec(ctx, `UPDATE connectors SET state=$1, updated_at=$2 WHERE id=$3`,
		string(state), time.Now(), connectorID)
	return err
}

func (r *PostgresConnectorRepository) DeleteConnector(ctx context.Context, connectorID string) error {
	_, err := r.db.Exec(ctx, `UPDATE connectors SET deleted_at=$1 WHERE id=$2`, time.Now(), connectorID)
	return err
}

// ─── Credentials ─────────────────────────────────────────────────────────────

func (r *PostgresConnectorRepository) SaveCredential(ctx context.Context, cred *domain.ConnectorCredential) error {
	if orgID, err := uuid.Parse(cred.OrgID); err == nil {
		ctx = postgres.ScopeToOrg(ctx, orgID)
	}
	sealed, err := sealCredential(r.cipher, cred.EncryptedPayload)
	if err != nil {
		return err
	}
	_, err = r.db.Exec(ctx, `
		INSERT INTO connector_credentials (connector_id, org_id, auth_type, encrypted_payload, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6)
		ON CONFLICT (connector_id) DO UPDATE
		SET auth_type=$3, encrypted_payload=$4, updated_at=$6`,
		cred.ConnectorID, cred.OrgID, cred.AuthType, sealed, cred.CreatedAt, time.Now())
	return err
}

func (r *PostgresConnectorRepository) GetCredential(ctx context.Context, connectorID string) (*domain.ConnectorCredential, error) {
	ctx = r.scopeToConnectorOrg(ctx, connectorID)
	row := r.db.QueryRow(ctx,
		`SELECT connector_id, org_id, auth_type, encrypted_payload, created_at, updated_at
		 FROM connector_credentials WHERE connector_id=$1`, connectorID)
	c := &domain.ConnectorCredential{}
	if err := row.Scan(&c.ConnectorID, &c.OrgID, &c.AuthType, &c.EncryptedPayload, &c.CreatedAt, &c.UpdatedAt); err != nil {
		return c, err
	}
	// Callers (providers) receive the opened payload; sealing is purely a
	// storage concern of this repository.
	opened, err := openCredential(r.cipher, c.EncryptedPayload)
	if err != nil {
		return c, err
	}
	c.EncryptedPayload = opened
	return c, nil
}

func (r *PostgresConnectorRepository) DeleteCredential(ctx context.Context, connectorID string) error {
	ctx = r.scopeToConnectorOrg(ctx, connectorID)
	_, err := r.db.Exec(ctx, `DELETE FROM connector_credentials WHERE connector_id=$1`, connectorID)
	return err
}

// scopeToConnectorOrg scopes background work (sync schedulers, token
// refresh) to the org owning connectorID so row-level security on
// connector_credentials admits its row. A request context keeps its own org,
// so a request can never read another org's credential by connector ID.
func (r *PostgresConnectorRepository) scopeToConnectorOrg(ctx context.Context, connectorID string) context.Context {
	if _, ok := postgres.OrgIDFromContext(ctx); ok {
		return ctx
	}
	var orgID uuid.UUID
	if err := r.db.QueryRow(ctx, `SELECT org_id FROM connectors WHERE id = $1`, connectorID).Scan(&orgID); err != nil {
		return ctx
	}
	return postgres.WithOrgID(ctx, orgID)
}

// ─── Configuration ────────────────────────────────────────────────────────────

func (r *PostgresConnectorRepository) SaveConfiguration(ctx context.Context, cfg *domain.ConnectorConfiguration) error {
	b, _ := json.Marshal(cfg.Config)
	_, err := r.db.Exec(ctx, `
		INSERT INTO connector_configurations (connector_id, config, created_at, updated_at)
		VALUES ($1, $2, $3, $4)
		ON CONFLICT (connector_id) DO UPDATE SET config=$2, updated_at=$4`,
		cfg.ConnectorID, b, cfg.CreatedAt, time.Now())
	return err
}

func (r *PostgresConnectorRepository) GetConfiguration(ctx context.Context, connectorID string) (*domain.ConnectorConfiguration, error) {
	row := r.db.QueryRow(ctx, `SELECT connector_id, config FROM connector_configurations WHERE connector_id=$1`, connectorID)
	cfg := &domain.ConnectorConfiguration{}
	var rawConfig []byte
	if err := row.Scan(&cfg.ConnectorID, &rawConfig); err != nil {
		return nil, err
	}
	cfg.Config = map[string]interface{}{}
	_ = json.Unmarshal(rawConfig, &cfg.Config)
	return cfg, nil
}

// ─── Checkpoints ──────────────────────────────────────────────────────────────

func (r *PostgresConnectorRepository) GetCheckpoint(ctx context.Context, connectorID, objectType string) (*domain.SyncCheckpoint, error) {
	row := r.db.QueryRow(ctx,
		`SELECT connector_id, object_type, checkpoint_value, updated_at
		 FROM sync_checkpoints WHERE connector_id=$1 AND object_type=$2`, connectorID, objectType)
	cp := &domain.SyncCheckpoint{}
	return cp, row.Scan(&cp.ConnectorID, &cp.ObjectType, &cp.CheckpointValue, &cp.UpdatedAt)
}

func (r *PostgresConnectorRepository) SaveCheckpoint(ctx context.Context, cp *domain.SyncCheckpoint) error {
	_, err := r.db.Exec(ctx, `
		INSERT INTO sync_checkpoints (connector_id, object_type, checkpoint_value, updated_at)
		VALUES ($1, $2, $3, $4)
		ON CONFLICT (connector_id, object_type) DO UPDATE SET checkpoint_value=$3, updated_at=$4`,
		cp.ConnectorID, cp.ObjectType, cp.CheckpointValue, time.Now())
	return err
}

// ─── Sync Jobs ────────────────────────────────────────────────────────────────

func (r *PostgresConnectorRepository) CreateSyncJob(ctx context.Context, job *domain.SyncJob) error {
	_, err := r.db.Exec(ctx, `
		INSERT INTO sync_jobs (id, connector_id, org_id, state, items_processed, items_failed,
		bytes_downloaded, api_calls_count, retry_count, created_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)`,
		job.ID, job.ConnectorID, job.OrgID, string(job.State),
		job.ItemsProcessed, job.ItemsFailed, job.BytesDownloaded,
		job.APICallsCount, job.RetryCount, job.CreatedAt)
	return err
}

func (r *PostgresConnectorRepository) UpdateSyncJob(ctx context.Context, job *domain.SyncJob) error {
	_, err := r.db.Exec(ctx, `
		UPDATE sync_jobs SET state=$1, items_processed=$2, items_failed=$3,
		bytes_downloaded=$4, api_calls_count=$5, error_message=$6, retry_count=$7,
		started_at=$8, finished_at=$9 WHERE id=$10`,
		string(job.State), job.ItemsProcessed, job.ItemsFailed, job.BytesDownloaded,
		job.APICallsCount, job.ErrorMessage, job.RetryCount,
		job.StartedAt, job.FinishedAt, job.ID)
	return err
}

func (r *PostgresConnectorRepository) GetSyncJob(ctx context.Context, jobID string) (*domain.SyncJob, error) {
	row := r.db.QueryRow(ctx, `SELECT id, connector_id, org_id, state, items_processed, items_failed,
		bytes_downloaded, api_calls_count, error_message, retry_count, started_at, finished_at, created_at
		FROM sync_jobs WHERE id=$1`, jobID)
	job := &domain.SyncJob{}
	var state string
	err := row.Scan(&job.ID, &job.ConnectorID, &job.OrgID, &state,
		&job.ItemsProcessed, &job.ItemsFailed, &job.BytesDownloaded, &job.APICallsCount,
		&job.ErrorMessage, &job.RetryCount, &job.StartedAt, &job.FinishedAt, &job.CreatedAt)
	job.State = domain.SyncJobState(state)
	return job, err
}

func (r *PostgresConnectorRepository) ListSyncJobs(ctx context.Context, connectorID string, limit int) ([]*domain.SyncJob, error) {
	rows, err := r.db.Query(ctx, `SELECT id, connector_id, org_id, state, items_processed, items_failed,
		retry_count, error_message, started_at, finished_at, created_at FROM sync_jobs
		WHERE connector_id=$1 ORDER BY created_at DESC LIMIT $2`, connectorID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var jobs []*domain.SyncJob
	for rows.Next() {
		j := &domain.SyncJob{}
		var state string
		if err := rows.Scan(&j.ID, &j.ConnectorID, &j.OrgID, &state,
			&j.ItemsProcessed, &j.ItemsFailed, &j.RetryCount, &j.ErrorMessage,
			&j.StartedAt, &j.FinishedAt, &j.CreatedAt); err != nil {
			return nil, err
		}
		j.State = domain.SyncJobState(state)
		jobs = append(jobs, j)
	}
	return jobs, nil
}

// ─── Sync Logs ────────────────────────────────────────────────────────────────

func (r *PostgresConnectorRepository) AppendSyncLog(ctx context.Context, log *domain.SyncLog) error {
	_, err := r.db.Exec(ctx, `
		INSERT INTO sync_logs (id, job_id, connector_id, log_level, message, created_at)
		VALUES ($1, $2, $3, $4, $5, $6)`,
		log.ID, log.JobID, log.ConnectorID, log.LogLevel, log.Message, log.CreatedAt)
	return err
}

func (r *PostgresConnectorRepository) ListSyncLogs(ctx context.Context, connectorID string, limit int) ([]*domain.SyncLog, error) {
	rows, err := r.db.Query(ctx, `SELECT id, job_id, connector_id, log_level, message, created_at
		FROM sync_logs WHERE connector_id=$1 ORDER BY created_at DESC LIMIT $2`, connectorID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var logs []*domain.SyncLog
	for rows.Next() {
		l := &domain.SyncLog{}
		if err := rows.Scan(&l.ID, &l.JobID, &l.ConnectorID, &l.LogLevel, &l.Message, &l.CreatedAt); err != nil {
			return nil, err
		}
		logs = append(logs, l)
	}
	return logs, nil
}

// ─── Webhook Events ───────────────────────────────────────────────────────────

func (r *PostgresConnectorRepository) SaveWebhookEvent(ctx context.Context, event *domain.WebhookEvent) error {
	_, err := r.db.Exec(ctx, `
		INSERT INTO webhook_events (id, provider_name, external_event_id, idempotency_key, processed, payload, created_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7) ON CONFLICT (idempotency_key) DO NOTHING`,
		event.ID, event.ProviderName, event.ExternalEventID,
		event.IdempotencyKey, event.Processed, event.Payload, event.CreatedAt)
	return err
}

func (r *PostgresConnectorRepository) GetWebhookEvent(ctx context.Context, idempotencyKey string) (*domain.WebhookEvent, error) {
	row := r.db.QueryRow(ctx,
		`SELECT id, provider_name, external_event_id, idempotency_key, processed, created_at
		 FROM webhook_events WHERE idempotency_key=$1`, idempotencyKey)
	e := &domain.WebhookEvent{}
	return e, row.Scan(&e.ID, &e.ProviderName, &e.ExternalEventID, &e.IdempotencyKey, &e.Processed, &e.CreatedAt)
}

func (r *PostgresConnectorRepository) MarkWebhookProcessed(ctx context.Context, id string) error {
	_, err := r.db.Exec(ctx, `UPDATE webhook_events SET processed=true WHERE id=$1`, id)
	return err
}

// ─── Health & Metrics ─────────────────────────────────────────────────────────

func (r *PostgresConnectorRepository) SaveHealth(ctx context.Context, h *domain.ConnectorHealth) error {
	_, err := r.db.Exec(ctx, `
		INSERT INTO connector_health (connector_id, last_success_sync, last_failed_sync, average_duration_ms, rate_limit_remaining, rate_limit_reset, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7)
		ON CONFLICT (connector_id) DO UPDATE
		SET last_success_sync=$2, last_failed_sync=$3, average_duration_ms=$4, rate_limit_remaining=$5, rate_limit_reset=$6, updated_at=$7`,
		h.ConnectorID, h.LastSuccessSync, h.LastFailedSync, h.AverageDurationMS,
		h.RateLimitRemaining, h.RateLimitReset, h.UpdatedAt)
	return err
}

func (r *PostgresConnectorRepository) GetHealth(ctx context.Context, connectorID string) (*domain.ConnectorHealth, error) {
	row := r.db.QueryRow(ctx, `SELECT connector_id, last_success_sync, last_failed_sync, average_duration_ms, updated_at
		FROM connector_health WHERE connector_id=$1`, connectorID)
	h := &domain.ConnectorHealth{}
	return h, row.Scan(&h.ConnectorID, &h.LastSuccessSync, &h.LastFailedSync, &h.AverageDurationMS, &h.UpdatedAt)
}

func (r *PostgresConnectorRepository) SaveMetrics(ctx context.Context, m *domain.ConnectorMetrics) error {
	_, err := r.db.Exec(ctx, `
		INSERT INTO connector_metrics (connector_id, total_objects_synced, total_objects_failed, total_bytes_downloaded, total_api_calls, last_success_duration_ms, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7)
		ON CONFLICT (connector_id) DO UPDATE
		SET total_objects_synced=connector_metrics.total_objects_synced+$2,
		    total_objects_failed=connector_metrics.total_objects_failed+$3,
		    total_bytes_downloaded=connector_metrics.total_bytes_downloaded+$4,
		    total_api_calls=connector_metrics.total_api_calls+$5,
		    last_success_duration_ms=$6, updated_at=$7`,
		m.ConnectorID, m.TotalObjectsSynced, m.TotalObjectsFailed,
		m.TotalBytesDownloaded, m.TotalAPICalls, m.LastSuccessDurationMS, time.Now())
	return err
}

func (r *PostgresConnectorRepository) GetMetrics(ctx context.Context, connectorID string) (*domain.ConnectorMetrics, error) {
	row := r.db.QueryRow(ctx, `SELECT connector_id, total_objects_synced, total_objects_failed,
		total_bytes_downloaded, total_api_calls, last_success_duration_ms, updated_at
		FROM connector_metrics WHERE connector_id=$1`, connectorID)
	m := &domain.ConnectorMetrics{}
	return m, row.Scan(&m.ConnectorID, &m.TotalObjectsSynced, &m.TotalObjectsFailed,
		&m.TotalBytesDownloaded, &m.TotalAPICalls, &m.LastSuccessDurationMS, &m.UpdatedAt)
}

// DueForSync lists connectors (native and Nango-backed) whose polling policy
// says they should sync now: enabled and usable, no sync in progress, and no
// sync started within the policy's interval (less a little slack for tick
// jitter). A stuck job stops blocking after two hours.
func (r *PostgresConnectorRepository) DueForSync(ctx context.Context, now time.Time) ([]scheduler.DueConnector, error) {
	rows, err := r.db.Query(ctx, `
		SELECT c.id::text, c.org_id::text FROM connectors c
		WHERE c.enabled AND c.deleted_at IS NULL
		  AND c.sync_policy IN ('Realtime', 'EveryMinute', 'EveryHour', 'EveryDay')
		  AND c.state NOT IN ('Disconnected', 'Disabled', 'Expired')
		  AND NOT EXISTS (SELECT 1 FROM sync_jobs j WHERE j.connector_id = c.id
		        AND j.state IN ('Pending', 'Queued', 'Running', 'Retrying') AND j.created_at > $1::timestamptz - interval '2 hours')
		  AND NOT EXISTS (SELECT 1 FROM sync_jobs j WHERE j.connector_id = c.id
		        AND j.created_at > $1::timestamptz - (CASE c.sync_policy WHEN 'EveryHour' THEN interval '1 hour'
		              WHEN 'EveryDay' THEN interval '1 day' ELSE interval '1 minute' END) + interval '20 seconds')
		ORDER BY c.updated_at LIMIT 200`, now)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []scheduler.DueConnector
	for rows.Next() {
		var d scheduler.DueConnector
		if err := rows.Scan(&d.ID, &d.OrgID); err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	return out, rows.Err()
}
