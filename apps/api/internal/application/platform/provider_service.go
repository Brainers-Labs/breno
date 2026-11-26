package platform

import (
	"context"

	"company-brain/api/internal/infrastructure/database/postgres"
	"company-brain/api/internal/security"
	"github.com/google/uuid"
)

type ProviderService struct {
	pg     *postgres.Client
	cipher *security.Cipher // encrypts provider API keys at rest; may be nil
}

func NewProviderService(pg *postgres.Client, cipher *security.Cipher) *ProviderService {
	return &ProviderService{pg: pg, cipher: cipher}
}

type ProviderDTO struct {
	ID                 uuid.UUID `json:"id"`
	ProviderName       string    `json:"provider_name"`
	Endpoint           string    `json:"endpoint"`
	ModelName          string    `json:"model_name"`
	EmbeddingModelName string    `json:"embedding_model_name"`
	Temperature        float64   `json:"temperature"`
	MaxTokens          int       `json:"max_tokens"`
	Enabled            bool      `json:"enabled"`
	Priority           int       `json:"priority"`
	IsDefault          bool      `json:"is_default"`
	APIKey             string    `json:"api_key,omitempty"` // write-only; blank on read
	APIKeySet          bool      `json:"api_key_set"`       // read: whether a key is stored
}

// AgentBinding maps an agent role to a provider (and optional model override).
type AgentBinding struct {
	AgentName     string `json:"agent_name"`
	ProviderName  string `json:"provider_name"`
	ModelOverride string `json:"model_override"`
}

func (s *ProviderService) ListProviders(ctx context.Context, orgID uuid.UUID) ([]*ProviderDTO, error) {
	rows, err := s.pg.Pool.Query(ctx, `
		SELECT id, provider_name, COALESCE(endpoint,''), model_name, COALESCE(embedding_model_name,''),
		       temperature, max_tokens, enabled, priority, is_default,
		       (api_key_encrypted IS NOT NULL)
		FROM provider_settings
		WHERE org_id = $1 AND deleted_at IS NULL
		ORDER BY priority ASC`, orgID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	providers := []*ProviderDTO{}
	for rows.Next() {
		var p ProviderDTO
		if err := rows.Scan(&p.ID, &p.ProviderName, &p.Endpoint, &p.ModelName, &p.EmbeddingModelName,
			&p.Temperature, &p.MaxTokens, &p.Enabled, &p.Priority, &p.IsDefault, &p.APIKeySet); err == nil {
			p.APIKey = "" // never leak the key on read
			providers = append(providers, &p)
		}
	}
	return providers, nil
}

// UpsertProvider creates or updates a provider. A non-empty APIKey is encrypted
// and stored; a blank APIKey preserves the existing key (so metadata edits don't
// wipe the credential). Setting IsDefault demotes any other default first.
func (s *ProviderService) UpsertProvider(ctx context.Context, orgID uuid.UUID, dto *ProviderDTO) error {
	var encKey []byte
	if dto.APIKey != "" && s.cipher != nil {
		enc, err := s.cipher.EncryptString(dto.APIKey)
		if err != nil {
			return err
		}
		encKey = enc
	}

	if dto.IsDefault {
		if _, err := s.pg.Pool.Exec(ctx,
			`UPDATE provider_settings SET is_default = FALSE WHERE org_id=$1 AND provider_name <> $2`,
			orgID, dto.ProviderName); err != nil {
			return err
		}
	}

	// COALESCE keeps the stored key when encKey is nil (blank input).
	_, err := s.pg.Pool.Exec(ctx, `
		INSERT INTO provider_settings (org_id, provider_name, endpoint, model_name, embedding_model_name, temperature, max_tokens, enabled, priority, is_default, api_key_encrypted)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11)
		ON CONFLICT (org_id, provider_name) DO UPDATE SET
			endpoint = EXCLUDED.endpoint,
			model_name = EXCLUDED.model_name,
			embedding_model_name = EXCLUDED.embedding_model_name,
			temperature = EXCLUDED.temperature,
			max_tokens = EXCLUDED.max_tokens,
			enabled = EXCLUDED.enabled,
			priority = EXCLUDED.priority,
			is_default = EXCLUDED.is_default,
			api_key_encrypted = COALESCE(EXCLUDED.api_key_encrypted, provider_settings.api_key_encrypted),
			deleted_at = NULL,
			updated_at = NOW()`,
		orgID, dto.ProviderName, dto.Endpoint, dto.ModelName, dto.EmbeddingModelName,
		dto.Temperature, dto.MaxTokens, dto.Enabled, dto.Priority, dto.IsDefault, encKey)
	return err
}

// UpdateProvider is retained for the legacy admin handler (no key handling).
func (s *ProviderService) UpdateProvider(ctx context.Context, orgID uuid.UUID, dto *ProviderDTO) error {
	return s.UpsertProvider(ctx, orgID, dto)
}

// DeleteProvider soft-deletes a provider.
func (s *ProviderService) DeleteProvider(ctx context.Context, orgID uuid.UUID, name string) error {
	_, err := s.pg.Pool.Exec(ctx,
		`UPDATE provider_settings SET deleted_at = NOW(), is_default = FALSE WHERE org_id=$1 AND provider_name=$2`,
		orgID, name)
	return err
}

// ProviderKey returns the decrypted key for a provider (server-side only, e.g.
// for a live connection test). Never expose the result over the API.
func (s *ProviderService) ProviderKey(ctx context.Context, orgID uuid.UUID, name string) (endpoint, model, key string, err error) {
	var enc []byte
	err = s.pg.Pool.QueryRow(ctx,
		`SELECT COALESCE(endpoint,''), model_name, api_key_encrypted FROM provider_settings
		 WHERE org_id=$1 AND provider_name=$2 AND deleted_at IS NULL`, orgID, name).Scan(&endpoint, &model, &enc)
	if err != nil {
		return "", "", "", err
	}
	if len(enc) > 0 && s.cipher != nil {
		key, _ = s.cipher.DecryptString(enc)
	}
	return endpoint, model, key, nil
}

// ListBindings returns the per-agent provider bindings for an org.
func (s *ProviderService) ListBindings(ctx context.Context, orgID uuid.UUID) ([]*AgentBinding, error) {
	rows, err := s.pg.Pool.Query(ctx,
		`SELECT agent_name, provider_name, COALESCE(model_override,'') FROM agent_model_bindings WHERE org_id=$1 ORDER BY agent_name`, orgID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []*AgentBinding{}
	for rows.Next() {
		var b AgentBinding
		if err := rows.Scan(&b.AgentName, &b.ProviderName, &b.ModelOverride); err == nil {
			out = append(out, &b)
		}
	}
	return out, nil
}

// SetBinding upserts (or clears, when ProviderName is blank) an agent binding.
func (s *ProviderService) SetBinding(ctx context.Context, orgID uuid.UUID, b *AgentBinding) error {
	if b.ProviderName == "" {
		_, err := s.pg.Pool.Exec(ctx, `DELETE FROM agent_model_bindings WHERE org_id=$1 AND agent_name=$2`, orgID, b.AgentName)
		return err
	}
	_, err := s.pg.Pool.Exec(ctx, `
		INSERT INTO agent_model_bindings (org_id, agent_name, provider_name, model_override)
		VALUES ($1, $2, $3, NULLIF($4,''))
		ON CONFLICT (org_id, agent_name) DO UPDATE SET
			provider_name = EXCLUDED.provider_name,
			model_override = EXCLUDED.model_override,
			updated_at = NOW()`,
		orgID, b.AgentName, b.ProviderName, b.ModelOverride)
	return err
}
