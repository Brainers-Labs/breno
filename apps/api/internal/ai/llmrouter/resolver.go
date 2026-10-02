// Package llmrouter resolves, per organization and per agent role, which LLM
// provider to use — reading the org's provider registry (provider_settings) and
// per-agent bindings (agent_model_bindings), decrypting the stored API key, and
// building a cached OpenAI-compatible provider. This is what makes custom-LLM
// integration work at runtime: an org brings its own providers/keys and points
// each agent at a specific model, with the env-configured provider as the
// ultimate fallback so a zero-config deployment still works.
package llmrouter

import (
	"context"
	"sync"

	"company-brain/api/internal/ai/providers"
	"company-brain/api/internal/ai/providers/qwen"
	"company-brain/api/internal/infrastructure/database/postgres"
	"company-brain/api/internal/security"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// Resolver builds ModelProviders from the per-org registry, with a cache keyed
// by (org, provider, model) and a global env fallback.
type Resolver struct {
	pg       *postgres.Client
	cipher   *security.Cipher // may be nil if no encryption key configured
	fallback providers.ModelProvider
	accounts AccountSource

	mu    sync.Mutex
	cache map[string]providers.ModelProvider
}

func NewResolver(pg *postgres.Client, cipher *security.Cipher, fallback providers.ModelProvider) *Resolver {
	return &Resolver{pg: pg, cipher: cipher, fallback: fallback, cache: map[string]providers.ModelProvider{}}
}

type resolved struct {
	providerName string
	endpoint     string
	model        string
	apiKey       string
}

// For returns the ModelProvider an agent should use. Resolution order:
// per-agent binding → org default provider → env fallback. The chosen provider
// is fronted by the env fallback (RoutingProvider) for resilience.
func (r *Resolver) For(ctx context.Context, orgID uuid.UUID, agentName string) providers.ModelProvider {
	base := r.forBase(ctx, orgID, agentName)
	// "Your AI accounts": the workspace's own keys are tried first, in
	// order; Breno's resolution (and its credits) only when they all fail.
	if r.accounts != nil {
		if chain := r.accounts.Chain(ctx, orgID); len(chain) > 0 {
			return providers.NewAccountRouter(chain, base)
		}
	}
	return base
}

// AccountSource lists a workspace's own model accounts (aiaccounts).
type AccountSource interface {
	Chain(ctx context.Context, orgID uuid.UUID) []providers.Account
}

// SetAccounts fronts every resolution with the workspace's own accounts.
func (r *Resolver) SetAccounts(src AccountSource) { r.accounts = src }

func (r *Resolver) forBase(ctx context.Context, orgID uuid.UUID, agentName string) providers.ModelProvider {
	res := r.resolve(ctx, orgID, agentName)
	if res == nil || res.apiKey == "" {
		return r.fallback
	}
	key := orgID.String() + "|" + res.providerName + "|" + res.model
	r.mu.Lock()
	defer r.mu.Unlock()
	if p, ok := r.cache[key]; ok {
		return p
	}
	base := qwen.New(qwen.Config{APIKey: res.apiKey, BaseURL: res.endpoint, Model: res.model})
	var p providers.ModelProvider = base
	if r.fallback != nil {
		p = providers.NewRoutingProvider(nil, base, r.fallback)
	}
	r.cache[key] = p
	return p
}

// Invalidate clears the cache (call after any provider/binding change so a new
// key or endpoint takes effect immediately).
func (r *Resolver) Invalidate() {
	r.mu.Lock()
	r.cache = map[string]providers.ModelProvider{}
	r.mu.Unlock()
}

func (r *Resolver) resolve(ctx context.Context, orgID uuid.UUID, agentName string) *resolved {
	// 1. Per-agent binding → provider row (with optional model override).
	var provName, modelOverride string
	err := r.pg.Pool.QueryRow(ctx,
		`SELECT provider_name, COALESCE(model_override, '') FROM agent_model_bindings WHERE org_id=$1 AND agent_name=$2`,
		orgID, agentName).Scan(&provName, &modelOverride)
	if err == nil && provName != "" {
		if row := r.loadProvider(ctx, orgID, provName); row != nil {
			if modelOverride != "" {
				row.model = modelOverride
			}
			return row
		}
	}
	// 2. Org default provider.
	return r.loadDefault(ctx, orgID)
}

func (r *Resolver) loadProvider(ctx context.Context, orgID uuid.UUID, name string) *resolved {
	return r.scanProvider(r.pg.Pool.QueryRow(ctx,
		`SELECT provider_name, COALESCE(endpoint,''), model_name, api_key_encrypted
		 FROM provider_settings
		 WHERE org_id=$1 AND provider_name=$2 AND enabled AND deleted_at IS NULL`, orgID, name))
}

func (r *Resolver) loadDefault(ctx context.Context, orgID uuid.UUID) *resolved {
	return r.scanProvider(r.pg.Pool.QueryRow(ctx,
		`SELECT provider_name, COALESCE(endpoint,''), model_name, api_key_encrypted
		 FROM provider_settings
		 WHERE org_id=$1 AND is_default AND enabled AND deleted_at IS NULL
		 ORDER BY priority ASC LIMIT 1`, orgID))
}

func (r *Resolver) scanProvider(row pgx.Row) *resolved {
	var res resolved
	var enc []byte
	if err := row.Scan(&res.providerName, &res.endpoint, &res.model, &enc); err != nil {
		return nil
	}
	if len(enc) > 0 && r.cipher != nil {
		if plain, err := r.cipher.DecryptString(enc); err == nil {
			res.apiKey = plain
		}
	}
	return &res
}
