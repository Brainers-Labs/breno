package integration

import (
	"context"
	"os"
	"strings"
	"testing"

	"company-brain/api/internal/ai/llmrouter"
	"company-brain/api/internal/ai/providers"
	"company-brain/api/internal/infrastructure/database/postgres"
	"company-brain/api/internal/security"
	"github.com/google/uuid"
)

// fakeFallbackProvider is a minimal ModelProvider whose Name() is
// distinguishable from any real qwen model name, so tests can tell whether
// Resolver.For actually used it or resolved a real per-org provider instead.
type fakeFallbackProvider struct{}

func (fakeFallbackProvider) Generate(ctx context.Context, req providers.GenerateRequest) (providers.GenerateResponse, error) {
	return providers.GenerateResponse{}, nil
}
func (fakeFallbackProvider) Health(ctx context.Context) error { return nil }
func (fakeFallbackProvider) Name() string                     { return "env-fallback" }

// TestResolver_For exercises the real per-org LLM routing rules against a
// live Postgres: no config falls back to the env provider, a configured org
// default is picked up once a cipher can decrypt its stored key, and a
// per-agent binding overrides that default for the one agent it names.
func TestResolver_For_ResolutionOrderAndCaching(t *testing.T) {
	if os.Getenv("TEST_PG_DSN") == "" {
		t.Skip("TEST_PG_DSN not set; skipping integration test")
	}
	pool := testPool(t)
	client := &postgres.Client{Pool: pool}

	cipher, err := security.NewCipher("a-test-encryption-key-at-least-32-bytes!")
	if err != nil {
		t.Fatalf("failed to build test cipher: %v", err)
	}
	fallback := fakeFallbackProvider{}
	resolver := llmrouter.NewResolver(client, cipher, fallback)

	orgID := uuid.New()
	ctx := orgScope(orgID)
	t.Cleanup(func() {
		_, _ = pool.Exec(orgScope(orgID), `DELETE FROM agent_model_bindings WHERE org_id = $1`, orgID)
		_, _ = pool.Exec(orgScope(orgID), `DELETE FROM provider_settings WHERE org_id = $1`, orgID)
		_, _ = pool.Exec(context.Background(), `DELETE FROM organizations WHERE id = $1`, orgID)
	})
	mustExec(t, context.Background(), pool, `INSERT INTO organizations (id, name) VALUES ($1,'LLM Router Org')`, orgID)

	t.Run("no provider configured falls back to the env default", func(t *testing.T) {
		got := resolver.For(ctx, orgID, "planner")
		if got != providers.ModelProvider(fallback) {
			t.Errorf("expected the env fallback when nothing is configured, got Name()=%q", got.Name())
		}
	})

	// Configure an org default provider with a real encrypted key.
	defaultKeyEnc, err := cipher.EncryptString("default-provider-key")
	if err != nil {
		t.Fatalf("encrypt: %v", err)
	}
	mustExec(t, orgScope(orgID), pool, `INSERT INTO provider_settings (org_id, provider_name, model_name, endpoint, api_key_encrypted, enabled, is_default, priority)
		VALUES ($1, 'org-default', 'model-org-default', 'https://example.test/v1', $2, true, true, 1)`, orgID, defaultKeyEnc)

	t.Run("a configured org default is used once its key decrypts", func(t *testing.T) {
		got := resolver.For(ctx, orgID, "unbound-agent")
		if !strings.Contains(got.Name(), "model-org-default") {
			t.Errorf("expected the resolved provider to route through model-org-default, got Name()=%q", got.Name())
		}
	})

	t.Run("the same org+agent pair is cached", func(t *testing.T) {
		a := resolver.For(ctx, orgID, "unbound-agent")
		b := resolver.For(ctx, orgID, "unbound-agent")
		if a != b {
			t.Error("expected two consecutive For() calls for the same org+agent to return the identical cached instance")
		}
	})

	// Bind a second, distinct provider to one specific agent.
	perAgentKeyEnc, err := cipher.EncryptString("per-agent-provider-key")
	if err != nil {
		t.Fatalf("encrypt: %v", err)
	}
	mustExec(t, orgScope(orgID), pool, `INSERT INTO provider_settings (org_id, provider_name, model_name, endpoint, api_key_encrypted, enabled, is_default, priority)
		VALUES ($1, 'per-agent', 'model-per-agent', 'https://example.test/v1', $2, true, false, 2)`, orgID, perAgentKeyEnc)
	mustExec(t, orgScope(orgID), pool, `INSERT INTO agent_model_bindings (org_id, agent_name, provider_name) VALUES ($1, 'planner', 'per-agent')`, orgID)

	t.Run("a per-agent binding overrides the org default for that one agent", func(t *testing.T) {
		bound := resolver.For(ctx, orgID, "planner")
		unbound := resolver.For(ctx, orgID, "unbound-agent")
		if !strings.Contains(bound.Name(), "model-per-agent") {
			t.Errorf("expected the bound agent to route through model-per-agent, got Name()=%q", bound.Name())
		}
		if !strings.Contains(unbound.Name(), "model-org-default") {
			t.Errorf("expected the unbound agent to keep using model-org-default, got Name()=%q", unbound.Name())
		}
	})

	t.Run("Invalidate clears the cache so a subsequent call rebuilds", func(t *testing.T) {
		before := resolver.For(ctx, orgID, "unbound-agent")
		resolver.Invalidate()
		after := resolver.For(ctx, orgID, "unbound-agent")
		if before == after {
			t.Error("expected Invalidate() to force a fresh provider instance, got the same cached one")
		}
	})
}

// TestResolver_For_NoCipherAlwaysFallsBack proves a real operational
// invariant: without CREDENTIAL_ENCRYPTION_KEY configured, stored org
// provider keys can never be decrypted, so every org silently (and safely)
// falls back to the env-configured provider rather than erroring.
func TestResolver_For_NoCipherAlwaysFallsBack(t *testing.T) {
	if os.Getenv("TEST_PG_DSN") == "" {
		t.Skip("TEST_PG_DSN not set; skipping integration test")
	}
	pool := testPool(t)
	client := &postgres.Client{Pool: pool}
	fallback := fakeFallbackProvider{}
	resolver := llmrouter.NewResolver(client, nil, fallback) // no cipher

	orgID := uuid.New()
	ctx := orgScope(orgID)
	t.Cleanup(func() {
		_, _ = pool.Exec(orgScope(orgID), `DELETE FROM provider_settings WHERE org_id = $1`, orgID)
		_, _ = pool.Exec(context.Background(), `DELETE FROM organizations WHERE id = $1`, orgID)
	})
	mustExec(t, context.Background(), pool, `INSERT INTO organizations (id, name) VALUES ($1,'No Cipher Org')`, orgID)
	mustExec(t, orgScope(orgID), pool, `INSERT INTO provider_settings (org_id, provider_name, model_name, endpoint, api_key_encrypted, enabled, is_default, priority)
		VALUES ($1, 'org-default', 'model-org-default', 'https://example.test/v1', $2, true, true, 1)`, orgID, []byte("some-encrypted-bytes"))

	got := resolver.For(ctx, orgID, "any-agent")
	if got != providers.ModelProvider(fallback) {
		t.Errorf("expected a nil cipher to force the env fallback even with a provider configured, got Name()=%q", got.Name())
	}
}
