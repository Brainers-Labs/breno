package platformadmin

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"time"

	"github.com/google/uuid"
)

// Rows are returned as generic maps: this is an internal monitoring tool whose
// screens change often, and every column comes from a view in migration 102
// that already limits it to metadata and aggregates. Identifiers are cast to
// text in SQL, so what leaves here is JSON-native.
type row = map[string]any

func (s *Service) maps(ctx context.Context, sql string, args ...any) ([]row, error) {
	rows, err := s.pool.Query(ctx, sql, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	cols := rows.FieldDescriptions()
	out := []row{}
	for rows.Next() {
		vals, err := rows.Values()
		if err != nil {
			return nil, err
		}
		m := make(row, len(cols))
		for i, c := range cols {
			v := vals[i]
			if b, ok := v.([16]byte); ok {
				v = uuid.UUID(b).String()
			}
			m[c.Name] = v
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

func (s *Service) one(ctx context.Context, sql string, args ...any) (row, error) {
	r, err := s.maps(ctx, sql, args...)
	if err != nil || len(r) == 0 {
		return nil, err
	}
	return r[0], nil
}

// ---------------------------------------------------------------------------
// overview
// ---------------------------------------------------------------------------

// Alert is something the team should look at, derived from the numbers.
type Alert struct {
	Severity string `json:"severity"` // critical | warning
	Title    string `json:"title"`
	Detail   string `json:"detail"`
	Where    string `json:"where,omitempty"` // the portal page that explains it
}

// Overview is the first screen: is it up, is it healthy, what changed.
type Overview struct {
	Health   map[string]any     `json:"health"`
	HTTP     HTTPStats          `json:"http"`
	Series   []SeriesPoint      `json:"series"`
	RAG      map[string]float64 `json:"rag"`
	Totals   row                `json:"totals"`
	Queues   row                `json:"queues"`
	Alerts   []Alert            `json:"alerts"`
	Sampling string             `json:"sampling"`
}

// Overview gathers the headline numbers. Each part fails soft: a monitor that
// goes blank because one query failed is worse than one that says what it could not read.
func (s *Service) Overview(ctx context.Context) Overview {
	o := Overview{
		Health: s.health(ctx), HTTP: s.sampler.Stats(), Series: s.sampler.Series(), RAG: s.sampler.RAG(),
		Sampling: "Request and latency figures are counted in this API process since it last started, one sample a minute.",
	}
	if o.Series == nil {
		o.Series = []SeriesPoint{}
	}
	var err error
	if o.Totals, err = s.one(ctx, `
		SELECT (SELECT count(*) FROM platform_workspaces_v)::bigint AS workspaces,
		       (SELECT count(*) FROM platform_workspaces_v WHERE status = 'suspended')::bigint AS suspended,
		       (SELECT count(*) FROM platform_workspaces_v WHERE created_at > now() - interval '7 days')::bigint AS workspaces_new_7d,
		       (SELECT count(*) FROM platform_users_v)::bigint AS users,
		       (SELECT count(*) FROM platform_users_v WHERE created_at > now() - interval '7 days')::bigint AS users_new_7d,
		       (SELECT count(*) FROM platform_users_v WHERE last_login > now() - interval '7 days')::bigint AS users_active_7d,
		       COALESCE((SELECT sum(quantity) FROM platform_usage_v WHERE metric = 'rag_query' AND created_at > now() - interval '24 hours'), 0)::bigint AS questions_24h,
		       (SELECT count(*) FROM platform_workspaces_v WHERE last_active_at > now() - interval '7 days')::bigint AS workspaces_active_7d`); err != nil {
		s.log.Warn("platform overview: totals", "error", err)
	}
	if o.Queues, err = s.one(ctx, `
		SELECT (SELECT count(*) FROM platform_processing_v WHERE status NOT IN ('completed','failed'))::bigint AS processing_open,
		       (SELECT count(*) FROM platform_processing_v WHERE status NOT IN ('completed','failed') AND updated_at < now() - interval '1 hour')::bigint AS processing_stuck,
		       (SELECT count(*) FROM platform_processing_v WHERE status = 'failed' AND updated_at > now() - interval '24 hours')::bigint AS processing_failed_24h,
		       (SELECT count(*) FROM platform_sync_jobs_v WHERE state IN ('queued','pending'))::bigint AS sync_queued,
		       (SELECT count(*) FROM platform_sync_jobs_v WHERE state = 'failed' AND created_at > now() - interval '24 hours')::bigint AS sync_failed_24h,
		       (SELECT count(*) FROM platform_dlq_v WHERE failed_at > now() - interval '24 hours')::bigint AS dlq_24h`); err != nil {
		s.log.Warn("platform overview: queues", "error", err)
	}
	o.Alerts = alertsFrom(o)
	return o
}

func num(r row, k string) int64 {
	switch v := r[k].(type) {
	case int64:
		return v
	case int32:
		return int64(v)
	case float64:
		return int64(v)
	}
	return 0
}

func alertsFrom(o Overview) []Alert {
	var a []Alert
	// A dependency is fine when it says "up", including notes such as "up (GDS missing)";
	// the API's own overall word is not repeated as a second alert.
	if deps, ok := o.Health["dependencies"].(map[string]any); ok {
		for name, d := range deps {
			if m, ok := d.(map[string]any); ok {
				if st, _ := m["status"].(string); !strings.HasPrefix(st, "up") {
					a = append(a, Alert{"critical", fmt.Sprintf("%s is down", name), "The API cannot reach it right now.", "overview"})
				}
			}
		}
	}
	// the last fifteen minutes of traffic
	var req, errs float64
	for _, p := range o.Series {
		if time.Since(p.T) <= 15*time.Minute {
			req += p.Requests
			errs += p.Errors
		}
	}
	if req >= 50 && errs/req > 0.02 {
		a = append(a, Alert{"critical", fmt.Sprintf("%.1f%% of requests failed in the last 15 minutes", 100*errs/req), fmt.Sprintf("%.0f of %.0f requests returned a 5xx.", errs, req), "overview"})
	}
	if n := num(o.Queues, "processing_stuck"); n > 0 {
		a = append(a, Alert{"warning", fmt.Sprintf("%d document jobs have not moved for an hour", n), "They are neither finished nor failed.", "ingestion"})
	}
	if n := num(o.Queues, "dlq_24h"); n > 0 {
		a = append(a, Alert{"warning", fmt.Sprintf("%d events landed in the dead-letter queue today", n), "Something failed all its retries.", "ingestion"})
	}
	if n := num(o.Queues, "sync_failed_24h"); n >= 5 {
		a = append(a, Alert{"warning", fmt.Sprintf("%d source syncs failed in the last 24 hours", n), "Check which sources and why.", "ingestion"})
	}
	return a
}

// health asks the API's own health handler, in process, what its dependencies say.
func (s *Service) health(ctx context.Context) map[string]any {
	if s.Health == nil {
		return map[string]any{"status": "unknown"}
	}
	rec := httptest.NewRecorder()
	s.Health.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/health/deep", nil).WithContext(ctx))
	var env struct {
		Data map[string]any `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &env); err != nil || env.Data == nil {
		return map[string]any{"status": "unknown"}
	}
	return env.Data
}

// ---------------------------------------------------------------------------
// workspaces and users
// ---------------------------------------------------------------------------

var workspaceSorts = map[string]string{
	"created": "created_at", "active": "last_active_at", "documents": "documents", "members": "members",
	"questions": "questions_30d", "balance": "coin_balance", "name": "name",
}

// Workspaces lists workspaces with their headline numbers.
func (s *Service) Workspaces(ctx context.Context, q, status, sort string, limit, offset int) ([]row, error) {
	limit, offset = page(limit, offset)
	col, ok := workspaceSorts[sort]
	if !ok {
		col = "created_at"
	}
	return s.maps(ctx, `SELECT id::text, name, account_type, plan, status, suspended_reason, created_at, members, documents,
			sources, coin_balance, coins_purchased, questions_30d, last_active_at
		FROM platform_workspaces_v
		WHERE ($1 = '' OR name ILIKE '%'||$1||'%') AND ($2 = '' OR status = $2)
		ORDER BY `+col+` DESC NULLS LAST LIMIT $3 OFFSET $4`, strings.TrimSpace(q), status, limit, offset)
}

// Workspace is one workspace in full: who is in it, what it holds, what it spent, what is failing.
func (s *Service) Workspace(ctx context.Context, id uuid.UUID) (row, error) {
	w, err := s.one(ctx, `SELECT id::text, name, account_type, plan, status, suspended_at, suspended_reason, deletion_scheduled_for,
			created_at, members, documents, sources, coin_balance, coins_purchased, questions_30d, last_active_at
		FROM platform_workspaces_v WHERE id = $1`, id)
	if err != nil || w == nil {
		return nil, err
	}
	w["member_list"], _ = s.maps(ctx, `SELECT user_id::text AS user_id, email, name, role, created_at FROM platform_members_v WHERE org_id = $1 ORDER BY created_at`, id)
	w["ledger"], _ = s.maps(ctx, `SELECT id::text, kind, amount, provider, currency, charged_minor, reason, created_at
		FROM platform_ledger_v WHERE org_id = $1 ORDER BY created_at DESC LIMIT 25`, id)
	w["connectors"], _ = s.maps(ctx, `SELECT id::text, provider_name, name, state, enabled, last_sync_at, sync_failures, last_failed_sync
		FROM platform_connectors_v WHERE org_id = $1 ORDER BY created_at`, id)
	w["sync_jobs"], _ = s.maps(ctx, `SELECT id::text, provider, state, items_processed, items_failed, left(error_message, 300) AS error, created_at
		FROM platform_sync_jobs_v WHERE org_id = $1 ORDER BY created_at DESC LIMIT 15`, id)
	w["usage"], _ = s.maps(ctx, `SELECT created_at::date AS day, metric, sum(quantity)::bigint AS quantity
		FROM platform_usage_v WHERE org_id = $1 AND created_at > now() - interval '14 days' GROUP BY 1, 2 ORDER BY 1`, id)
	return w, nil
}

// Users lists accounts. The list holds email addresses, so a request for it is audited by the caller.
func (s *Service) Users(ctx context.Context, q string, limit, offset int) ([]row, error) {
	limit, offset = page(limit, offset)
	return s.maps(ctx, `SELECT id::text, email, name, status, created_at, last_login, login_count, mfa_enabled, email_verified, workspaces
		FROM platform_users_v WHERE ($1 = '' OR email ILIKE '%'||$1||'%' OR name ILIKE '%'||$1||'%')
		ORDER BY created_at DESC LIMIT $2 OFFSET $3`, strings.TrimSpace(q), limit, offset)
}

// ---------------------------------------------------------------------------
// billing
// ---------------------------------------------------------------------------

// Billing is the money and coin picture of the last 30 days.
func (s *Service) Billing(ctx context.Context) (row, error) {
	out := row{}
	var err error
	if out["revenue_by_day"], err = s.maps(ctx, `SELECT created_at::date AS day, currency, sum(charged_minor)::bigint AS minor, count(*)::bigint AS payments
		FROM platform_ledger_v WHERE kind = 'purchase' AND currency IS NOT NULL AND created_at > now() - interval '30 days'
		GROUP BY 1, 2 ORDER BY 1`); err != nil {
		return nil, err
	}
	out["revenue_30d"], _ = s.maps(ctx, `SELECT currency, sum(charged_minor)::bigint AS minor, count(*)::bigint AS payments, sum(amount)::bigint AS coins
		FROM platform_ledger_v WHERE kind = 'purchase' AND currency IS NOT NULL AND created_at > now() - interval '30 days' GROUP BY 1 ORDER BY 2 DESC`)
	out["coins_30d"], _ = s.one(ctx, `SELECT
		COALESCE(sum(amount) FILTER (WHERE kind = 'purchase'), 0)::bigint AS purchased,
		COALESCE(-sum(amount) FILTER (WHERE kind = 'usage'), 0)::bigint AS spent,
		COALESCE(sum(amount) FILTER (WHERE kind = 'grant'), 0)::bigint AS granted,
		COALESCE(sum(amount) FILTER (WHERE kind IN ('refund','reversal')), 0)::bigint AS refunded
		FROM platform_ledger_v WHERE created_at > now() - interval '30 days'`)
	out["wallets"], _ = s.one(ctx, `SELECT count(*)::bigint AS paying_workspaces,
		count(*) FILTER (WHERE coin_balance <= 0)::bigint AS empty,
		count(*) FILTER (WHERE coin_balance > 0 AND coin_balance < 50)::bigint AS low
		FROM platform_workspaces_v WHERE coins_purchased > 0`)
	return out, nil
}

// Ledger lists coin movements across workspaces.
func (s *Service) Ledger(ctx context.Context, orgID, kind string, limit, offset int) ([]row, error) {
	limit, offset = page(limit, offset)
	return s.maps(ctx, `SELECT id::text, org_id::text AS org_id, org_name, kind, amount, provider, currency, charged_minor, reason, idempotency_key, created_at
		FROM platform_ledger_v WHERE ($1 = '' OR org_id::text = $1) AND ($2 = '' OR kind = $2)
		ORDER BY created_at DESC LIMIT $3 OFFSET $4`, orgID, kind, limit, offset)
}

// ---------------------------------------------------------------------------
// ingestion, usage, security
// ---------------------------------------------------------------------------

// Ingestion shows what is failing or stuck between a source and a stored item.
func (s *Service) Ingestion(ctx context.Context) (row, error) {
	out := row{}
	var err error
	if out["unhealthy_connectors"], err = s.maps(ctx, `SELECT id::text, org_id::text AS org_id, org_name, provider_name, name, state, auth_backend, last_sync_at, sync_failures, last_failed_sync
		FROM platform_connectors_v
		WHERE enabled AND (sync_failures > 0 OR last_sync_at IS NULL OR last_sync_at < now() - interval '48 hours')
		ORDER BY sync_failures DESC, last_sync_at NULLS FIRST LIMIT 100`); err != nil {
		return nil, err
	}
	out["by_provider"], _ = s.maps(ctx, `SELECT provider_name, count(*)::bigint AS connections,
		count(*) FILTER (WHERE enabled AND sync_failures = 0 AND last_sync_at > now() - interval '48 hours')::bigint AS healthy,
		count(*) FILTER (WHERE sync_failures > 0)::bigint AS failing
		FROM platform_connectors_v GROUP BY 1 ORDER BY 2 DESC`)
	out["failed_syncs"], _ = s.maps(ctx, `SELECT id::text, org_id::text AS org_id, provider, state, items_processed, items_failed, attempts, left(error_message, 300) AS error, created_at
		FROM platform_sync_jobs_v WHERE state = 'failed' AND created_at > now() - interval '24 hours' ORDER BY created_at DESC LIMIT 50`)
	out["stuck_processing"], _ = s.maps(ctx, `SELECT id::text, org_id::text AS org_id, status, attempts, left(error_message, 300) AS error, created_at, updated_at
		FROM platform_processing_v WHERE status NOT IN ('completed','failed') AND updated_at < now() - interval '1 hour' ORDER BY updated_at LIMIT 50`)
	out["failed_processing"], _ = s.maps(ctx, `SELECT id::text, org_id::text AS org_id, attempts, left(error_message, 300) AS error, updated_at
		FROM platform_processing_v WHERE status = 'failed' AND updated_at > now() - interval '24 hours' ORDER BY updated_at DESC LIMIT 50`)
	out["dead_letters"], _ = s.maps(ctx, `SELECT event_type, count(*)::bigint AS count, max(failed_at) AS latest, max(left(error_message, 200)) AS sample
		FROM platform_dlq_v WHERE failed_at > now() - interval '7 days' GROUP BY 1 ORDER BY 2 DESC LIMIT 25`)
	out["failed_exports"], _ = s.maps(ctx, `SELECT id::text, org_id::text AS org_id, scope, status, left(error, 300) AS error, attempts, created_at
		FROM platform_exports_v WHERE status = 'failed' AND created_at > now() - interval '7 days' ORDER BY created_at DESC LIMIT 25`)
	return out, nil
}

// Usage is what workspaces use the product for, day by day.
func (s *Service) Usage(ctx context.Context) (row, error) {
	out := row{}
	var err error
	if out["daily"], err = s.maps(ctx, `SELECT created_at::date AS day, metric, sum(quantity)::bigint AS quantity
		FROM platform_usage_v WHERE created_at > now() - interval '30 days' GROUP BY 1, 2 ORDER BY 1`); err != nil {
		return nil, err
	}
	out["top_questions_7d"], _ = s.maps(ctx, `SELECT u.org_id::text AS org_id, w.name, sum(u.quantity)::bigint AS quantity
		FROM platform_usage_v u JOIN platform_workspaces_v w ON w.id = u.org_id
		WHERE u.metric = 'rag_query' AND u.created_at > now() - interval '7 days' GROUP BY 1, 2 ORDER BY 3 DESC LIMIT 10`)
	out["top_tokens_7d"], _ = s.maps(ctx, `SELECT u.org_id::text AS org_id, w.name, sum(u.quantity)::bigint AS quantity
		FROM platform_usage_v u JOIN platform_workspaces_v w ON w.id = u.org_id
		WHERE u.metric = 'llm_tokens' AND u.created_at > now() - interval '7 days' GROUP BY 1, 2 ORDER BY 3 DESC LIMIT 10`)
	out["signups_by_day"], _ = s.maps(ctx, `SELECT created_at::date AS day, count(*)::bigint AS signups
		FROM platform_users_v WHERE created_at > now() - interval '30 days' GROUP BY 1 ORDER BY 1`)
	out["note"] = "Tokens are what models consumed; the portal does not yet price them, so cost per answer is not shown."
	return out, nil
}

// Security shows sign-in failures and where they come from.
func (s *Service) Security(ctx context.Context) (row, error) {
	out := row{}
	var err error
	if out["failures_by_day"], err = s.maps(ctx, `SELECT created_at::date AS day, count(*)::bigint AS failures
		FROM platform_auth_events_v WHERE event_type ILIKE 'Login Failure%' AND created_at > now() - interval '14 days' GROUP BY 1 ORDER BY 1`); err != nil {
		return nil, err
	}
	out["successes_by_day"], _ = s.maps(ctx, `SELECT created_at::date AS day, count(*)::bigint AS successes
		FROM platform_auth_events_v WHERE event_type = 'Login Success' AND created_at > now() - interval '14 days' GROUP BY 1 ORDER BY 1`)
	out["recent_failures"], _ = s.maps(ctx, `SELECT email, ip_address, event_type, device_details, created_at
		FROM platform_auth_events_v WHERE event_type ILIKE 'Login Failure%' ORDER BY created_at DESC LIMIT 50`)
	out["noisy_ips"], _ = s.maps(ctx, `SELECT ip_address, count(*)::bigint AS failures, count(DISTINCT email)::bigint AS accounts, max(created_at) AS latest
		FROM platform_auth_events_v WHERE event_type ILIKE 'Login Failure%' AND created_at > now() - interval '24 hours'
		GROUP BY 1 HAVING count(*) >= 3 ORDER BY 2 DESC LIMIT 20`)
	return out, nil
}

// ---------------------------------------------------------------------------
// inbox
// ---------------------------------------------------------------------------

// Inbox lists contact-form messages, unhandled first.
func (s *Service) Inbox(ctx context.Context, limit, offset int) ([]row, error) {
	limit, offset = page(limit, offset)
	return s.maps(ctx, `SELECT id::text, name, email, topic, message, created_at, handled_at, handled_by
		FROM contact_messages ORDER BY (handled_at IS NULL) DESC, created_at DESC LIMIT $1 OFFSET $2`, limit, offset)
}

// MarkHandled records that someone dealt with a message.
func (s *Service) MarkHandled(ctx context.Context, id uuid.UUID, by string) (bool, error) {
	tag, err := s.pool.Exec(ctx, `UPDATE contact_messages SET handled_at = now(), handled_by = $2 WHERE id = $1 AND handled_at IS NULL`, id, by)
	return tag.RowsAffected() > 0, err
}

// SaveContact stores a message from the public contact form.
func (s *Service) SaveContact(ctx context.Context, name, email, topic, message, ip string) error {
	pool := s.main
	if pool == nil {
		pool = s.pool
	}
	_, err := pool.Exec(ctx, `INSERT INTO contact_messages (name, email, topic, message, ip) VALUES ($1,$2,$3,$4,$5)`,
		trunc(name, 200), trunc(email, 320), trunc(topic, 120), trunc(message, 8000), ip)
	return err
}

func trunc(s string, n int) string {
	s = strings.TrimSpace(s)
	if len(s) > n {
		return s[:n]
	}
	return s
}
