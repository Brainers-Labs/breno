package integrations

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"

	"company-brain/api/internal/connector/application"
	"company-brain/api/internal/connector/domain"
	"company-brain/api/internal/connector/nango"
	"company-brain/api/internal/connector/providers"
	"company-brain/api/internal/infrastructure/database/postgres"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// Syncing a Nango connection into the workspace's knowledge (ADR-015 §3):
// the native provider that knows the API does the reading, through Nango's
// proxy, on Breno's scheduler and ingestion pipeline.

// syncProviders maps a Nango provider to the native provider that syncs it.
// Whether that sync ingests is derived (Capability), not assumed.
var syncProviders = map[string]string{
	"github": "github", "github-app": "github", "github-app-oauth": "github", "github-pat": "github",
	"slack":        "slack",
	"google-drive": "google_drive",
	"google-mail":  "gmail",
	"notion":       "notion",
	"linear":       "linear",
	"jira":         "jira",
}

// NativeSyncProviders returns a copy of the Nango provider → native sync
// provider map.
func NativeSyncProviders() map[string]string {
	out := make(map[string]string, len(syncProviders))
	for k, v := range syncProviders {
		out[k] = v
	}
	return out
}

// SyncSetting is one setting a provider's sync needs.
type SyncSetting struct {
	Key      string `json:"key"`
	Label    string `json:"label"`
	Help     string `json:"help"`
	Required bool   `json:"required"`
	List     bool   `json:"list,omitempty"` // comma-separated in the UI, a list in config
}

// syncSettings are the configuration keys each native provider reads.
var syncSettings = map[string][]SyncSetting{
	"github":       {{Key: "repository", Label: "Repository", Help: "owner/name, e.g. acme/api", Required: true}},
	"slack":        {{Key: "channels", Label: "Channel IDs", Help: "Comma-separated, e.g. C0123,C0456. Leave empty for all channels the app can read.", List: true}},
	"google_drive": {{Key: "folder_id", Label: "Folder ID", Help: "Leave empty for everything the account can read."}},
	"jira":         {{Key: "project_key", Label: "Project key", Help: "e.g. ENG. Leave empty for all projects."}},
	"gmail": {{Key: "query", Label: "Search filter", Required: true,
		Help: `Only matching mail becomes workspace knowledge, e.g. "label:team-decisions". Needs the Gmail read permission.`}},
	"notion": {},
	"linear": {},
}

// SyncPolicies a person can choose for a connection.
var syncPolicies = map[string]bool{
	string(domain.SyncPolicyManualOnly): true,
	string(domain.SyncPolicyEveryHour):  true,
	string(domain.SyncPolicyEveryDay):   true,
}

// LastSync is a connection's most recent sync job.
type LastSync struct {
	State          string     `json:"state"`
	ItemsProcessed int        `json:"items_processed"`
	ItemsFailed    int        `json:"items_failed"`
	Error          string     `json:"error,omitempty"`
	StartedAt      *time.Time `json:"started_at,omitempty"`
	FinishedAt     *time.Time `json:"finished_at,omitempty"`
}

// SyncInfo describes whether and how a connection syncs.
type SyncInfo struct {
	Syncable bool           `json:"syncable"`
	Policy   string         `json:"policy"`
	Config   map[string]any `json:"config"`
	Settings []SyncSetting  `json:"settings"`
	Last     *LastSync      `json:"last,omitempty"`
}

// SyncTrigger starts a sync (the connector sync engine).
type SyncTrigger interface {
	TriggerSync(ctx context.Context, orgID, connectorID string) (*domain.SyncJob, error)
}

// SetSyncTrigger wires the sync engine.
func (s *Service) SetSyncTrigger(t SyncTrigger) { s.syncer = t }

// ErrNotSyncable: this connection's app can't be synced into knowledge yet.
var ErrNotSyncable = errors.New("this app's content can't be synced into Breno yet")

// syncInfo loads a connection's sync state.
func (r *Repository) SyncInfo(ctx context.Context, c *Connection) (*SyncInfo, error) {
	native, ok := syncNative(c.Provider)
	info := &SyncInfo{Syncable: ok, Config: map[string]any{}, Settings: []SyncSetting{}}
	if ok {
		info.Settings = syncSettings[native]
	}
	var raw []byte
	var last LastSync
	var state, errMsg *string
	var processed, failed *int
	err := r.pool.QueryRow(ctx, `
		SELECT c.sync_policy, COALESCE(cc.config, '{}'::jsonb),
		       j.state, j.items_processed, j.items_failed, j.error_message, j.started_at, j.finished_at
		FROM connectors c
		LEFT JOIN connector_configurations cc ON cc.connector_id = c.id
		LEFT JOIN LATERAL (SELECT * FROM sync_jobs WHERE connector_id = c.id ORDER BY created_at DESC LIMIT 1) j ON TRUE
		WHERE c.id = $1 AND c.org_id = $2`, c.ID, c.orgID).Scan(&info.Policy, &raw, &state, &processed, &failed, &errMsg, &last.StartedAt, &last.FinishedAt)
	if err != nil {
		return nil, err
	}
	_ = json.Unmarshal(raw, &info.Config)
	if state != nil {
		last.State = *state
		if processed != nil {
			last.ItemsProcessed = *processed
		}
		if failed != nil {
			last.ItemsFailed = *failed
		}
		if errMsg != nil {
			last.Error = *errMsg
		}
		info.Last = &last
	}
	return info, nil
}

// SetSync stores a connection's sync policy and settings.
func (r *Repository) SetSync(ctx context.Context, orgID, id uuid.UUID, policy string, config map[string]any) error {
	body, _ := json.Marshal(config)
	tag, err := r.pool.Exec(ctx, `UPDATE connectors SET sync_policy = $3, updated_at = NOW()
		WHERE org_id = $1 AND id = $2 AND auth_backend = 'nango'`, orgID, id, policy)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	_, err = r.pool.Exec(ctx, `INSERT INTO connector_configurations (connector_id, config, created_at, updated_at)
		VALUES ($1, $2, NOW(), NOW()) ON CONFLICT (connector_id) DO UPDATE SET config = $2, updated_at = NOW()`, id, body)
	return err
}

// SyncInput is a connection's sync policy and settings.
type SyncInput struct {
	Policy string         `json:"policy"`
	Config map[string]any `json:"config"`
}

var repoPattern = regexp.MustCompile(`^[A-Za-z0-9_.-]+/[A-Za-z0-9_.-]+$`)

// cleanConfig keeps only the provider's settings, normalized.
func cleanConfig(native string, in map[string]any) (map[string]any, error) {
	out := map[string]any{}
	for _, st := range syncSettings[native] {
		v, _ := in[st.Key].(string)
		v = strings.TrimSpace(v)
		if st.List {
			var items []any
			switch raw := in[st.Key].(type) {
			case []any:
				items = raw
			case string:
				for _, part := range strings.Split(raw, ",") {
					if p := strings.TrimSpace(part); p != "" {
						items = append(items, p)
					}
				}
			}
			if len(items) > 0 {
				out[st.Key] = items
			} else if st.Required {
				return nil, fmt.Errorf("%s is required", st.Label)
			}
			continue
		}
		if v == "" {
			if st.Required {
				return nil, fmt.Errorf("%s is required", st.Label)
			}
			continue
		}
		if st.Key == "repository" && !repoPattern.MatchString(v) {
			return nil, fmt.Errorf("repository must be owner/name")
		}
		out[st.Key] = v
	}
	return out, nil
}

// SetSync changes whether and how a connection syncs (owners and admins).
func (s *Service) SetSync(ctx context.Context, a Actor, id uuid.UUID, in SyncInput) (*SyncInfo, error) {
	if !canManage(a.Role) {
		return nil, ErrForbidden
	}
	c, err := s.store.Get(ctx, a.OrgID, id)
	if err != nil {
		return nil, err
	}
	native, ok := syncNative(c.Provider)
	if !ok {
		return nil, ErrNotSyncable
	}
	if !syncPolicies[in.Policy] {
		return nil, fmt.Errorf("%w: policy must be ManualOnly, EveryHour or EveryDay", ErrInvalid)
	}
	cfg, err := cleanConfig(native, in.Config)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrInvalid, err)
	}
	if err := s.store.SetSync(ctx, a.OrgID, id, in.Policy, cfg); err != nil {
		return nil, err
	}
	s.write(ctx, a, "integration.sync_configured", id.String(), map[string]any{"policy": in.Policy, "config": cfg})
	c.orgID = a.OrgID
	return s.store.SyncInfo(ctx, c)
}

// SyncNow starts a sync of one connection (owners and admins).
func (s *Service) SyncNow(ctx context.Context, a Actor, id uuid.UUID) (*domain.SyncJob, error) {
	if !canManage(a.Role) {
		return nil, ErrForbidden
	}
	c, err := s.store.Get(ctx, a.OrgID, id)
	if err != nil {
		return nil, err
	}
	if _, ok := syncNative(c.Provider); !ok {
		return nil, ErrNotSyncable
	}
	if s.syncer == nil {
		return nil, errors.New("syncing isn't available on this server")
	}
	job, err := s.syncer.TriggerSync(ctx, a.OrgID.String(), id.String())
	if err != nil {
		return nil, fmt.Errorf("%w: %s", ErrSyncNotStarted, strings.TrimPrefix(err.Error(), "engine: "))
	}
	s.write(ctx, a, "integration.sync_started", id.String(), map[string]any{"job_id": job.ID})
	return job, nil
}

// ErrSyncNotStarted: the sync engine refused to start (the reason follows).
var ErrSyncNotStarted = errors.New("the sync didn't start")

// ErrInvalid: invalid sync settings.
var ErrInvalid = errors.New("invalid request")

// SyncBinder lets the sync engine run native providers over Nango
// connections (application.ProxyBinder).
type SyncBinder struct {
	store *Repository
	nango *nango.Client
}

func NewSyncBinder(store *Repository, n *nango.Client) *SyncBinder {
	return &SyncBinder{store: store, nango: n}
}

// Bind resolves a Nango-backed connection. It returns (nil, nil) for
// anything that isn't one, so the engine reports the connector as unknown.
func (b *SyncBinder) Bind(ctx context.Context, orgID, connectorID string) (*application.ProxyBinding, error) {
	org, err1 := uuid.Parse(orgID)
	id, err2 := uuid.Parse(connectorID)
	if err1 != nil || err2 != nil || b == nil || b.nango == nil {
		return nil, nil
	}
	ctx = postgres.ScopeToOrg(ctx, org)
	c, err := b.store.Get(ctx, org, id)
	if errors.Is(err, ErrNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	native, ok := syncNative(c.Provider)
	if !ok {
		return nil, ErrNotSyncable
	}
	if c.State == "Disconnected" {
		return nil, ErrConnectionUnusable
	}
	conn, err := b.nango.GetConnection(ctx, c.ConnectionID, c.Integration)
	if err != nil {
		return nil, fmt.Errorf("load the connection from Nango: %w", err)
	}
	client, err := b.nango.ProxyClient(ctx, c.ConnectionID, c.Integration, c.Provider, conn.ConnectionConfig)
	if err != nil {
		return nil, err
	}
	opts := map[string]string{}
	defaults := map[string]interface{}{}
	if cloud, _ := conn.ConnectionConfig["cloudId"].(string); cloud != "" {
		opts["cloudId"] = cloud
		defaults["base_url"] = providers.JiraProxyBase(cloud) // Jira's Initialize requires it
	}
	var connectedBy *string
	if c.ConnectedBy != nil && *c.ConnectedBy != uuid.Nil {
		v := c.ConnectedBy.String()
		connectedBy = &v
	}
	return &application.ProxyBinding{
		Connector: &domain.Connector{
			ID: c.ID.String(), OrgID: orgID, Name: c.Name, ProviderName: native,
			State: domain.ConnectorState(c.State), Enabled: true,
			// Synced items are owned by whoever connected the app.
			CreatedBy: connectedBy,
		},
		Client: client, Options: opts, Defaults: defaults,
	}, nil
}

// SyncJob is one sync run, as the activity drawer shows it. State is the
// engine's own: Queued, Running, Completed, PartiallyFailed (some object
// kinds or items failed — errors_by_kind and items_failed say which),
// Failed or Cancelled.
type SyncJob struct {
	ID             string     `json:"id"`
	State          string     `json:"state"`
	Trigger        string     `json:"trigger"`
	ItemsProcessed int        `json:"items_processed"`
	ItemsFailed    int        `json:"items_failed"`
	RetryCount     int        `json:"retry_count"`
	Attempts       int        `json:"attempts"`
	Batches        int        `json:"batches"`
	Error          string     `json:"error,omitempty"`
	StartedAt      *time.Time `json:"started_at,omitempty"`
	FinishedAt     *time.Time `json:"finished_at,omitempty"`
	CreatedAt      time.Time  `json:"created_at"`
	// NextAttemptAt is when a queued job runs (debounce, backoff,
	// Retry-After).
	NextAttemptAt *time.Time `json:"next_attempt_at,omitempty"`
	// Kinds is the per-object-kind progress; ErrorsByKind the failed
	// kinds' errors.
	Kinds        map[string]*domain.KindProgress `json:"kinds,omitempty"`
	ErrorsByKind map[string]string               `json:"errors_by_kind,omitempty"`
}

// SyncLogLine is one line of a sync run's log.
type SyncLogLine struct {
	JobID     *string   `json:"job_id,omitempty"`
	Level     string    `json:"level"`
	Message   string    `json:"message"`
	CreatedAt time.Time `json:"created_at"`
}

// SyncHealth is a connection's sync health summary.
type SyncHealth struct {
	LastSuccessSync   *time.Time `json:"last_success_sync,omitempty"`
	LastFailedSync    *time.Time `json:"last_failed_sync,omitempty"`
	AverageDurationMS int        `json:"average_duration_ms"`
}

// Activity is a connection's recent sync jobs, log lines and health.
type Activity struct {
	State  string        `json:"state"`
	Jobs   []SyncJob     `json:"jobs"`
	Logs   []SyncLogLine `json:"logs"`
	Health *SyncHealth   `json:"health,omitempty"`
}

// Activity loads a Nango-backed connection's last 20 jobs, last 100 log
// lines and health record.
func (r *Repository) Activity(ctx context.Context, orgID, id uuid.UUID) (*Activity, error) {
	ctx = postgres.ScopeToOrg(ctx, orgID)
	out := &Activity{Jobs: []SyncJob{}, Logs: []SyncLogLine{}}
	if err := r.pool.QueryRow(ctx, `SELECT state::text FROM connectors
		WHERE org_id = $1 AND id = $2 AND auth_backend = 'nango' AND deleted_at IS NULL`, orgID, id).Scan(&out.State); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	rows, err := r.pool.Query(ctx, `SELECT id::text, state::text, triggered_by, items_processed, items_failed, retry_count,
		attempts, batches, COALESCE(error_message, ''), started_at, finished_at, created_at,
		CASE WHEN state IN ('Queued', 'Running') THEN next_attempt_at END, progress
		FROM sync_jobs WHERE connector_id = $1 AND org_id = $2 ORDER BY created_at DESC LIMIT 20`, id, orgID)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var j SyncJob
		var progress []byte
		if err := rows.Scan(&j.ID, &j.State, &j.Trigger, &j.ItemsProcessed, &j.ItemsFailed, &j.RetryCount, &j.Attempts, &j.Batches,
			&j.Error, &j.StartedAt, &j.FinishedAt, &j.CreatedAt, &j.NextAttemptAt, &progress); err != nil {
			rows.Close()
			return nil, err
		}
		if len(progress) > 2 {
			_ = json.Unmarshal(progress, &j.Kinds)
			for kind, p := range j.Kinds {
				if p != nil && p.Error != "" {
					if j.ErrorsByKind == nil {
						j.ErrorsByKind = map[string]string{}
					}
					j.ErrorsByKind[kind] = p.Error
				}
			}
		}
		out.Jobs = append(out.Jobs, j)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	rows, err = r.pool.Query(ctx, `SELECT job_id::text, log_level, message, created_at
		FROM sync_logs WHERE connector_id = $1 ORDER BY created_at DESC LIMIT 100`, id)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var l SyncLogLine
		if err := rows.Scan(&l.JobID, &l.Level, &l.Message, &l.CreatedAt); err != nil {
			rows.Close()
			return nil, err
		}
		out.Logs = append(out.Logs, l)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	var h SyncHealth
	err = r.pool.QueryRow(ctx, `SELECT last_success_sync, last_failed_sync, average_duration_ms
		FROM connector_health WHERE connector_id = $1`, id).Scan(&h.LastSuccessSync, &h.LastFailedSync, &h.AverageDurationMS)
	if err == nil {
		out.Health = &h
	} else if !errors.Is(err, pgx.ErrNoRows) {
		return nil, err
	}
	return out, nil
}
