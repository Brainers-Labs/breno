// Package aiaccounts is Settings → "Your AI accounts": the workspace brings
// its own Claude, ChatGPT or OpenAI-compatible API keys. Agents try them in
// the order set here; when one hits a limit or fails they use the next, and
// only then workspace credits. A run served entirely by the workspace's own
// accounts isn't charged credits (usage bills to the provider). Keys are
// encrypted at rest and never returned; only a short hint is shown.
package aiaccounts

import (
	"context"
	"errors"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"company-brain/api/internal/ai/providers"
	"company-brain/api/internal/ai/providers/anthropic"
	"company-brain/api/internal/ai/providers/openai"
	"company-brain/api/internal/infrastructure/database/postgres"
	"company-brain/api/internal/security"
	"company-brain/api/internal/shared/httpx"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// Providers.
const (
	ProviderAnthropic = "anthropic"
	ProviderOpenAI    = "openai"
	ProviderCompat    = "openai_compatible"
)

// Account is one connected key (never carries the key).
type Account struct {
	ID          uuid.UUID  `json:"id"`
	Provider    string     `json:"provider"`
	Label       string     `json:"label"`
	BaseURL     string     `json:"base_url"`
	Model       string     `json:"model"`
	KeyHint     string     `json:"key_hint"`
	Position    int        `json:"position"`
	Enabled     bool       `json:"enabled"`
	LastUsedAt  *time.Time `json:"last_used_at,omitempty"`
	LastError   string     `json:"last_error,omitempty"`
	LastErrorAt *time.Time `json:"last_error_at,omitempty"`
	CreatedAt   time.Time  `json:"created_at"`
}

// Input connects an account.
type Input struct {
	Provider string `json:"provider"`
	Label    string `json:"label"`
	APIKey   string `json:"api_key"`
	BaseURL  string `json:"base_url"`
	Model    string `json:"model"`
}

// Service manages accounts and builds the per-workspace model chain.
type Service struct {
	pool   httpx.Pool
	cipher *security.Cipher
	audit  *httpx.Audit

	mu    sync.Mutex
	cache map[string]providers.ModelProvider // account id + updated_at → client
}

func NewService(pool httpx.Pool, cipher *security.Cipher) *Service {
	return &Service{pool: pool, cipher: cipher, audit: httpx.NewAudit(pool), cache: map[string]providers.ModelProvider{}}
}

func hint(key string) string {
	key = strings.TrimSpace(key)
	if len(key) <= 8 {
		return "…"
	}
	return key[:min(7, len(key)-4)] + "…" + key[len(key)-4:]
}

func build(provider, key, base, model string) providers.ModelProvider {
	switch provider {
	case ProviderAnthropic:
		return anthropic.New(anthropic.Config{APIKey: key, Model: model})
	case ProviderOpenAI:
		return openai.New(openai.Config{APIKey: key, Model: model})
	default:
		return openai.New(openai.Config{APIKey: key, BaseURL: base, Model: model})
	}
}

func (in *Input) normalize() error {
	in.Provider = strings.TrimSpace(in.Provider)
	in.Label = strings.TrimSpace(in.Label)
	in.APIKey = strings.TrimSpace(in.APIKey)
	in.BaseURL = strings.TrimRight(strings.TrimSpace(in.BaseURL), "/")
	in.Model = strings.TrimSpace(in.Model)
	switch in.Provider {
	case ProviderAnthropic, ProviderOpenAI:
		in.BaseURL = ""
	case ProviderCompat:
		if !strings.HasPrefix(in.BaseURL, "https://") {
			return httpx.Invalid("an OpenAI-compatible account needs an https:// base URL")
		}
		if in.Model == "" {
			return httpx.Invalid("an OpenAI-compatible account needs a model ID")
		}
	default:
		return httpx.Invalid("provider must be anthropic, openai or openai_compatible")
	}
	if in.APIKey == "" || len(in.APIKey) > 500 {
		return httpx.Invalid("paste the API key")
	}
	if in.Label == "" {
		in.Label = map[string]string{ProviderAnthropic: "Claude", ProviderOpenAI: "ChatGPT", ProviderCompat: "API key"}[in.Provider]
	}
	if utf8.RuneCountInString(in.Label) > 60 {
		return httpx.Invalid("label must be at most 60 characters")
	}
	return nil
}

func (s *Service) guard(a httpx.Actor) error {
	if !a.IsManager() {
		return httpx.Forbidden("only owners, super admins and admins can manage the workspace's AI accounts")
	}
	if s.cipher == nil {
		return httpx.Unavailable("AI accounts need CREDENTIAL_ENCRYPTION_KEY to be configured on the server")
	}
	return nil
}

const cols = `id, provider, label, base_url, model, key_hint, position, enabled, last_used_at, last_error, last_error_at, created_at`

func scan(row pgx.Row) (*Account, error) {
	var x Account
	err := row.Scan(&x.ID, &x.Provider, &x.Label, &x.BaseURL, &x.Model, &x.KeyHint, &x.Position, &x.Enabled,
		&x.LastUsedAt, &x.LastError, &x.LastErrorAt, &x.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, httpx.NotFound("AI account")
	}
	return &x, err
}

// List returns accounts in the order agents try them.
func (s *Service) List(ctx context.Context, orgID uuid.UUID) ([]*Account, error) {
	ctx = postgres.ScopeToOrg(ctx, orgID)
	rows, err := s.pool.Query(ctx, `SELECT `+cols+` FROM ai_accounts WHERE org_id = $1 ORDER BY position, created_at`, orgID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []*Account{}
	for rows.Next() {
		x, err := scan(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, x)
	}
	return out, rows.Err()
}

// Create tests the key with a tiny request, then appends it to the order.
func (s *Service) Create(ctx context.Context, a httpx.Actor, in Input) (*Account, error) {
	if err := s.guard(a); err != nil {
		return nil, err
	}
	if err := in.normalize(); err != nil {
		return nil, err
	}
	p := build(in.Provider, in.APIKey, in.BaseURL, in.Model)
	tctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	err := p.Health(tctx)
	cancel()
	if err != nil {
		return nil, httpx.Invalid("the key didn't work: %v", err)
	}
	enc, err := s.cipher.EncryptString(in.APIKey)
	if err != nil {
		return nil, err
	}
	ctx = postgres.ScopeToOrg(ctx, a.OrgID)
	var id uuid.UUID
	err = s.pool.QueryRow(ctx, `INSERT INTO ai_accounts (org_id, provider, label, base_url, model, api_key_enc, key_hint, position, created_by)
		VALUES ($1, $2, $3, $4, $5, $6, $7, COALESCE((SELECT MAX(position) + 1 FROM ai_accounts WHERE org_id = $1), 0), $8)
		RETURNING id`, a.OrgID, in.Provider, in.Label, in.BaseURL, in.Model, enc, hint(in.APIKey), a.UserID).Scan(&id)
	if err != nil {
		return nil, err
	}
	s.audit.Write(ctx, a.OrgID, a.UserID, "ai_account.connected", "ai_account", id.String(), map[string]any{"provider": in.Provider, "label": in.Label})
	return scan(s.pool.QueryRow(ctx, `SELECT `+cols+` FROM ai_accounts WHERE org_id = $1 AND id = $2`, a.OrgID, id))
}

// Reorder sets the try order to ids (every account must be listed).
func (s *Service) Reorder(ctx context.Context, a httpx.Actor, ids []uuid.UUID) ([]*Account, error) {
	if err := s.guard(a); err != nil {
		return nil, err
	}
	cur, err := s.List(ctx, a.OrgID)
	if err != nil {
		return nil, err
	}
	if len(ids) != len(cur) {
		return nil, httpx.Invalid("list every account once")
	}
	known := map[uuid.UUID]bool{}
	for _, x := range cur {
		known[x.ID] = true
	}
	ctx = postgres.ScopeToOrg(ctx, a.OrgID)
	for i, id := range ids {
		if !known[id] {
			return nil, httpx.Invalid("unknown account %s", id)
		}
		delete(known, id)
		if _, err := s.pool.Exec(ctx, `UPDATE ai_accounts SET position = $3, updated_at = NOW() WHERE org_id = $1 AND id = $2`, a.OrgID, id, i); err != nil {
			return nil, err
		}
	}
	s.audit.Write(ctx, a.OrgID, a.UserID, "ai_account.reordered", "ai_account", "", nil)
	return s.List(ctx, a.OrgID)
}

// SetEnabled pauses or resumes an account.
func (s *Service) SetEnabled(ctx context.Context, a httpx.Actor, id uuid.UUID, on bool) (*Account, error) {
	if err := s.guard(a); err != nil {
		return nil, err
	}
	ctx = postgres.ScopeToOrg(ctx, a.OrgID)
	if _, err := s.pool.Exec(ctx, `UPDATE ai_accounts SET enabled = $3, updated_at = NOW() WHERE org_id = $1 AND id = $2`, a.OrgID, id, on); err != nil {
		return nil, err
	}
	return scan(s.pool.QueryRow(ctx, `SELECT `+cols+` FROM ai_accounts WHERE org_id = $1 AND id = $2`, a.OrgID, id))
}

// Delete removes an account and its stored key.
func (s *Service) Delete(ctx context.Context, a httpx.Actor, id uuid.UUID) error {
	if !a.IsManager() {
		return httpx.Forbidden("only owners, super admins and admins can manage the workspace's AI accounts")
	}
	ctx = postgres.ScopeToOrg(ctx, a.OrgID)
	tag, err := s.pool.Exec(ctx, `DELETE FROM ai_accounts WHERE org_id = $1 AND id = $2`, a.OrgID, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return httpx.NotFound("AI account")
	}
	s.audit.Write(ctx, a.OrgID, a.UserID, "ai_account.removed", "ai_account", id.String(), nil)
	return nil
}

// Chain returns the workspace's enabled accounts as model providers, in
// order (llmrouter fronts credits with them). Empty when none.
func (s *Service) Chain(ctx context.Context, orgID uuid.UUID) []providers.Account {
	if s.cipher == nil {
		return nil
	}
	sctx := postgres.ScopeToOrg(ctx, orgID)
	rows, err := s.pool.Query(sctx, `SELECT id, provider, label, base_url, model, api_key_enc, updated_at FROM ai_accounts
		WHERE org_id = $1 AND enabled ORDER BY position, created_at`, orgID)
	if err != nil {
		return nil
	}
	type row struct {
		id                         uuid.UUID
		provider, label, base, mdl string
		enc                        []byte
		updated                    time.Time
	}
	var list []row
	for rows.Next() {
		var r row
		if rows.Scan(&r.id, &r.provider, &r.label, &r.base, &r.mdl, &r.enc, &r.updated) == nil {
			list = append(list, r)
		}
	}
	rows.Close()
	out := make([]providers.Account, 0, len(list))
	for _, r := range list {
		key := r.id.String() + "|" + r.updated.String()
		s.mu.Lock()
		p, ok := s.cache[key]
		s.mu.Unlock()
		if !ok {
			plain, err := s.cipher.DecryptString(r.enc)
			if err != nil {
				continue
			}
			p = build(r.provider, plain, r.base, r.mdl)
			s.mu.Lock()
			s.cache[key] = p
			s.mu.Unlock()
		}
		id := r.id
		out = append(out, providers.Account{Label: r.label, Provider: p, OnResult: func(err error) { s.record(orgID, id, err) }})
	}
	return out
}

// record notes the outcome of a call for the settings page.
func (s *Service) record(orgID, id uuid.UUID, err error) {
	ctx, cancel := context.WithTimeout(postgres.WithOrgID(context.Background(), orgID), 5*time.Second)
	defer cancel()
	if err == nil {
		_, _ = s.pool.Exec(ctx, `UPDATE ai_accounts SET last_used_at = NOW() WHERE org_id = $1 AND id = $2`, orgID, id)
		return
	}
	msg := err.Error()
	if len(msg) > 300 {
		msg = msg[:300]
	}
	_, _ = s.pool.Exec(ctx, `UPDATE ai_accounts SET last_error = $3, last_error_at = NOW() WHERE org_id = $1 AND id = $2`, orgID, id, msg)
}
