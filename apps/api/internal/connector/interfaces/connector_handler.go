package interfaces

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"time"

	"company-brain/api/internal/connector/application"
	"company-brain/api/internal/connector/domain"
	"company-brain/api/internal/connector/infrastructure"
	connOAuth "company-brain/api/internal/connector/oauth"
	"company-brain/api/internal/connector/webhooks"
	"company-brain/api/internal/shared/types"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

// ConnectorHandler exposes all connector REST endpoints.
type ConnectorHandler struct {
	repo       domain.ConnectorRepository
	engine     *application.SyncEngine
	registry   *application.ConnectorRegistry
	webhookCtl *webhooks.WebhookController
	log        *slog.Logger
	items      ConnectionItems // optional — settles a removed connection's items

	// oauth is optional — nil until SetOAuth is called (e.g. no OAuth apps
	// configured in this deployment yet). Manual token/key entry keeps
	// working independently of it.
	oauth       *connOAuth.Registry
	stateSigner *connOAuth.StateSigner
	// webAppURL is where the browser gets redirected after an OAuth
	// callback completes (success or failure) — the connectors settings
	// page in the product, not an API response.
	webAppURL string
}

// NewConnectorHandler constructs the connector HTTP handler.
func NewConnectorHandler(
	repo domain.ConnectorRepository,
	engine *application.SyncEngine,
	registry *application.ConnectorRegistry,
	webhookCtl *webhooks.WebhookController,
	log *slog.Logger,
) *ConnectorHandler {
	return &ConnectorHandler{
		repo:       repo,
		engine:     engine,
		registry:   registry,
		webhookCtl: webhookCtl,
		log:        log,
	}
}

// SetOAuth wires the "Connect via <Provider>" login flow. Called from
// bootstrap once the state signer (needs JWT_SECRET) and OAuth registry
// (needs the deployment's public origin) exist; left unset in a deployment
// with no client id/secret configured for any provider.
func (h *ConnectorHandler) SetOAuth(registry *connOAuth.Registry, signer *connOAuth.StateSigner, webAppURL string) {
	h.oauth = registry
	h.stateSigner = signer
	h.webAppURL = webAppURL
}

// ─── Helpers ──────────────────────────────────────────────────────────────────

func writeJSON(w http.ResponseWriter, status int, body interface{}) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}

func writeError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]interface{}{"success": false, "error": msg})
}

// orgIDFromRequest resolves the tenant scope from the authenticated identity
// installed by the auth middleware. Every connector route is behind
// Authenticate, so a missing identity means the request somehow bypassed auth —
// fail closed (ok=false) rather than fall back to a shared header/default that
// would silently write another tenant's data or a non-UUID org that the
// database rejects.
func orgIDFromRequest(r *http.Request) (string, bool) {
	reqCtx := types.FromContext(r.Context())
	if reqCtx == nil || reqCtx.Identity == nil {
		return "", false
	}
	return reqCtx.Identity.OrganizationID.String(), true
}

// ─── GET /api/v1/connectors ───────────────────────────────────────────────────

func (h *ConnectorHandler) ListConnectors(w http.ResponseWriter, r *http.Request) {
	orgID, ok := orgIDFromRequest(r)
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthenticated request")
		return
	}
	connectors, err := h.repo.ListConnectors(r.Context(), orgID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{"success": true, "data": connectors})
}

// ─── GET /api/v1/connectors/catalog ──────────────────────────────────────────

func (h *ConnectorHandler) GetCatalog(w http.ResponseWriter, r *http.Request) {
	// Each manifest carries connects / ingests / ingest_kinds / deletion_sync,
	// so the UI never claims a source brings knowledge in when it doesn't.
	writeJSON(w, http.StatusOK, map[string]interface{}{"success": true, "data": h.registry.ListCatalog()})
}

// ─── POST /api/v1/connectors ─────────────────────────────────────────────────

func (h *ConnectorHandler) CreateConnector(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Name         string                 `json:"name"`
		ProviderName string                 `json:"provider_name"`
		SyncPolicy   string                 `json:"sync_policy"`
		Config       map[string]interface{} `json:"config,omitempty"`
		Credential   *struct {
			AuthType string          `json:"auth_type"` // "pat", "api_key", "oauth", "service_account"
			Token    string          `json:"token,omitempty"`
			Payload  json.RawMessage `json:"payload,omitempty"` // raw provider payload (e.g. a service-account JSON key)
		} `json:"credential,omitempty"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if !h.registry.IsRegistered(req.ProviderName) {
		writeError(w, http.StatusBadRequest, "unknown provider: "+req.ProviderName)
		return
	}

	orgID, ok := orgIDFromRequest(r)
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthenticated request")
		return
	}

	now := time.Now()
	connector := &domain.Connector{
		ID:           uuid.NewString(),
		OrgID:        orgID,
		Name:         req.Name,
		ProviderName: req.ProviderName,
		State:        domain.StateDisconnected,
		SyncPolicy:   domain.SyncPolicy(req.SyncPolicy),
		Enabled:      true,
		CreatedAt:    now,
		UpdatedAt:    now,
	}

	if err := h.repo.CreateConnector(r.Context(), connector); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}

	// Persist provider settings so the engine can Initialize() at sync time.
	if len(req.Config) > 0 {
		cfg := &domain.ConnectorConfiguration{
			ConnectorID: connector.ID,
			Config:      req.Config,
			CreatedAt:   now,
			UpdatedAt:   now,
		}
		if err := h.repo.SaveConfiguration(r.Context(), cfg); err != nil {
			writeError(w, http.StatusInternalServerError, "failed to save configuration: "+err.Error())
			return
		}
	}

	// Persist the credential so the engine can Authenticate() at sync time.
	// The secret is stored server-side only and never echoed back.
	if req.Credential != nil && (req.Credential.Token != "" || len(req.Credential.Payload) > 0) {
		payload := []byte(req.Credential.Payload)
		if len(payload) == 0 {
			payload, _ = json.Marshal(map[string]string{"token": req.Credential.Token})
		}
		cred := &domain.ConnectorCredential{
			ConnectorID:      connector.ID,
			OrgID:            connector.OrgID,
			AuthType:         req.Credential.AuthType,
			EncryptedPayload: payload,
			CreatedAt:        now,
			UpdatedAt:        now,
		}
		cfg, _ := h.repo.GetConfiguration(r.Context(), connector.ID)
		if verr := h.validateCredential(r.Context(), connector.ProviderName, cred, cfg); verr != nil {
			// The connector row stays (Disconnected); the rejected secret is
			// not stored and the caller learns exactly why.
			writeError(w, http.StatusUnprocessableEntity, "credential rejected: "+verr.Error())
			return
		}
		if err := h.repo.SaveCredential(r.Context(), cred); err != nil {
			writeError(w, http.StatusInternalServerError, "failed to save credential: "+err.Error())
			return
		}
		connector.State = domain.StateConnected
		_ = h.repo.UpdateConnectorState(r.Context(), connector.ID, domain.StateConnected)
	}

	writeJSON(w, http.StatusCreated, map[string]interface{}{"success": true, "data": connector})
}

// ─── PATCH /api/v1/connectors/{id} ───────────────────────────────────────────

func (h *ConnectorHandler) UpdateConnector(w http.ResponseWriter, r *http.Request) {
	connectorID := chi.URLParam(r, "id")
	orgID, ok := orgIDFromRequest(r)
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthenticated request")
		return
	}

	connector, err := h.repo.GetConnector(r.Context(), orgID, connectorID)
	if err != nil {
		writeError(w, http.StatusNotFound, "connector not found")
		return
	}

	var req struct {
		Name       *string `json:"name"`
		SyncPolicy *string `json:"sync_policy"`
		Enabled    *bool   `json:"enabled"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}

	if req.Name != nil {
		connector.Name = *req.Name
	}
	if req.SyncPolicy != nil {
		connector.SyncPolicy = domain.SyncPolicy(*req.SyncPolicy)
	}
	if req.Enabled != nil {
		connector.Enabled = *req.Enabled
	}

	if err := h.repo.UpdateConnector(r.Context(), connector); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{"success": true, "data": connector})
}

// ─── DELETE /api/v1/connectors/{id} ──────────────────────────────────────────

func (h *ConnectorHandler) DeleteConnector(w http.ResponseWriter, r *http.Request) {
	connectorID := chi.URLParam(r, "id")
	orgID, ok := orgIDFromRequest(r)
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthenticated request")
		return
	}
	// DeleteConnector itself isn't org-scoped (bare connector_id in the SQL) —
	// confirm ownership first, same as UpdateConnector above.
	if _, err := h.repo.GetConnector(r.Context(), orgID, connectorID); err != nil {
		writeError(w, http.StatusNotFound, "connector not found")
		return
	}
	keep, ok := keepItemsParam(w, r)
	if !ok {
		return
	}
	if err := h.repo.DeleteConnector(r.Context(), connectorID); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	out := map[string]interface{}{"success": true, "keep_items": keep}
	if h.items != nil {
		n, err := h.items.RemoveConnection(r.Context(), orgID, connectorID, actorIDFromRequest(r), keep)
		if err != nil {
			h.log.Error("connector removed but its items were not settled", "connector_id", connectorID, "keep_items", keep, "error", err)
			writeError(w, http.StatusInternalServerError, "the connector was removed, but its items could not be updated — try again")
			return
		}
		if keep {
			out["items_kept"] = n
		} else {
			out["items_trashed"] = n
		}
	}
	writeJSON(w, http.StatusOK, out)
}

// ConnectionItems settles a removed connection's synced items
// (*provenance.Store): kept as owned knowledge, or moved to the trash.
type ConnectionItems interface {
	RemoveConnection(ctx context.Context, orgID, connectionID, actorID string, keepItems bool) (int, error)
}

// SetConnectionItems enables DELETE /connectors/{id}?keep_items=… .
func (h *ConnectorHandler) SetConnectionItems(c ConnectionItems) { h.items = c }

// keepItemsParam reads ?keep_items=true|false (default true: removing a
// connection never deletes knowledge unless asked to).
func keepItemsParam(w http.ResponseWriter, r *http.Request) (bool, bool) {
	switch v := r.URL.Query().Get("keep_items"); v {
	case "", "true", "1":
		return true, true
	case "false", "0":
		return false, true
	default:
		writeError(w, http.StatusBadRequest, "keep_items must be true or false")
		return false, false
	}
}

func actorIDFromRequest(r *http.Request) string {
	if rc := types.FromContext(r.Context()); rc != nil && rc.Identity != nil {
		return rc.Identity.UserID.String()
	}
	return ""
}

// ─── POST /api/v1/connectors/{id}/sync ───────────────────────────────────────

func (h *ConnectorHandler) TriggerSync(w http.ResponseWriter, r *http.Request) {
	connectorID := chi.URLParam(r, "id")
	orgID, ok := orgIDFromRequest(r)
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthenticated request")
		return
	}

	job, err := h.engine.TriggerSync(r.Context(), orgID, connectorID)
	switch {
	case errors.Is(err, infrastructure.ErrConnectionNotFound):
		writeError(w, http.StatusNotFound, "connector not found")
		return
	case errors.Is(err, infrastructure.ErrConnectionUnusable):
		writeError(w, http.StatusConflict, err.Error())
		return
	case err != nil:
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusAccepted, map[string]interface{}{"success": true, "data": job})
}

// ─── POST /api/v1/connectors/{id}/disconnect ─────────────────────────────────

func (h *ConnectorHandler) Disconnect(w http.ResponseWriter, r *http.Request) {
	connectorID := chi.URLParam(r, "id")
	orgID, ok := orgIDFromRequest(r)
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthenticated request")
		return
	}
	if _, err := h.repo.GetConnector(r.Context(), orgID, connectorID); err != nil {
		writeError(w, http.StatusNotFound, "connector not found")
		return
	}
	if err := h.repo.DeleteCredential(r.Context(), connectorID); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	_ = h.repo.UpdateConnectorState(r.Context(), connectorID, domain.StateDisconnected)
	writeJSON(w, http.StatusOK, map[string]interface{}{"success": true, "message": "connector disconnected"})
}

// ─── GET /api/v1/connectors/{id}/logs ────────────────────────────────────────

func (h *ConnectorHandler) GetLogs(w http.ResponseWriter, r *http.Request) {
	connectorID := chi.URLParam(r, "id")
	orgID, ok := orgIDFromRequest(r)
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthenticated request")
		return
	}
	if _, err := h.repo.GetConnector(r.Context(), orgID, connectorID); err != nil {
		writeError(w, http.StatusNotFound, "connector not found")
		return
	}
	logs, err := h.repo.ListSyncLogs(r.Context(), connectorID, 100)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{"success": true, "data": logs})
}

// ─── GET /api/v1/connectors/{id}/health ──────────────────────────────────────

func (h *ConnectorHandler) GetHealth(w http.ResponseWriter, r *http.Request) {
	connectorID := chi.URLParam(r, "id")
	orgID, ok := orgIDFromRequest(r)
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthenticated request")
		return
	}
	if _, err := h.repo.GetConnector(r.Context(), orgID, connectorID); err != nil {
		writeError(w, http.StatusNotFound, "connector not found")
		return
	}
	health, err := h.repo.GetHealth(r.Context(), connectorID)
	if err != nil {
		writeError(w, http.StatusNotFound, "health record not found")
		return
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{"success": true, "data": health})
}

// ─── GET /api/v1/connectors/{id}/metrics ─────────────────────────────────────

func (h *ConnectorHandler) GetMetrics(w http.ResponseWriter, r *http.Request) {
	connectorID := chi.URLParam(r, "id")
	orgID, ok := orgIDFromRequest(r)
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthenticated request")
		return
	}
	if _, err := h.repo.GetConnector(r.Context(), orgID, connectorID); err != nil {
		writeError(w, http.StatusNotFound, "connector not found")
		return
	}
	metrics, err := h.repo.GetMetrics(r.Context(), connectorID)
	if err != nil {
		writeError(w, http.StatusNotFound, "metrics not found")
		return
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{"success": true, "data": metrics})
}

// ─── GET /api/v1/connectors/{id}/jobs ────────────────────────────────────────

func (h *ConnectorHandler) GetJobs(w http.ResponseWriter, r *http.Request) {
	connectorID := chi.URLParam(r, "id")
	orgID, ok := orgIDFromRequest(r)
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthenticated request")
		return
	}
	if _, err := h.repo.GetConnector(r.Context(), orgID, connectorID); err != nil {
		writeError(w, http.StatusNotFound, "connector not found")
		return
	}
	jobs, err := h.repo.ListSyncJobs(r.Context(), connectorID, 20)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{"success": true, "data": jobs})
}

// ─── POST /api/v1/webhooks/{provider} ────────────────────────────────────────

func (h *ConnectorHandler) HandleWebhook(w http.ResponseWriter, r *http.Request) {
	providerName := chi.URLParam(r, "provider")

	rawBody, err := io.ReadAll(io.LimitReader(r.Body, 5<<20))
	if err != nil {
		writeError(w, http.StatusBadRequest, "failed to read body")
		return
	}

	headers := map[string]string{}
	for k := range r.Header {
		headers[k] = r.Header.Get(k)
	}

	// Verified first — Slack signs its url_verification handshake too, so
	// the challenge is only echoed for a genuine request.
	result, err := h.webhookCtl.HandleWebhookRequest(r.Context(), providerName, headers, rawBody)
	if err != nil {
		h.log.Warn("webhook processing failed", "provider", providerName, "error", err)
		status := http.StatusBadRequest
		if errors.Is(err, webhooks.ErrWebhookRejected) {
			status = http.StatusUnauthorized
		}
		writeError(w, status, err.Error())
		return
	}
	if result.Challenge != "" {
		writeJSON(w, http.StatusOK, map[string]string{"challenge": result.Challenge})
		return
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{"success": true, "data": result})
}

// validateCredential proves a credential against the real provider before it
// is trusted: resolve → Initialize(config) → Authenticate → Validate. Stub
// providers fail here with their not-implemented error, so nothing
// unimplemented can ever reach the Connected state (catalog-honesty rule).
func (h *ConnectorHandler) validateCredential(ctx context.Context, providerName string, cred *domain.ConnectorCredential, cfg *domain.ConnectorConfiguration) error {
	provider, err := h.registry.Resolve(providerName)
	if err != nil {
		return fmt.Errorf("provider not registered: %s", providerName)
	}
	if !provider.Manifest().Implemented {
		return fmt.Errorf("the %s connector is not yet implemented — coming soon", providerName)
	}
	if cfg == nil {
		cfg = &domain.ConnectorConfiguration{Config: map[string]interface{}{}}
	}
	if err := provider.Initialize(ctx, cfg); err != nil {
		return fmt.Errorf("initialize failed: %w", err)
	}
	if err := provider.Authenticate(ctx, cred); err != nil {
		return fmt.Errorf("authentication failed: %w", err)
	}
	if err := provider.Validate(ctx); err != nil {
		return fmt.Errorf("validation failed: %w", err)
	}
	return nil
}

// ─── POST /api/v1/connectors/{id}/test ───────────────────────────────────────

func (h *ConnectorHandler) TestConnection(w http.ResponseWriter, r *http.Request) {
	connectorID := chi.URLParam(r, "id")
	orgID, ok := orgIDFromRequest(r)
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthenticated request")
		return
	}

	connector, err := h.repo.GetConnector(r.Context(), orgID, connectorID)
	if err != nil {
		writeError(w, http.StatusNotFound, "connector not found")
		return
	}

	provider, err := h.registry.Resolve(connector.ProviderName)
	if err != nil {
		writeError(w, http.StatusBadRequest, "provider not registered")
		return
	}

	cred, _ := h.repo.GetCredential(r.Context(), connectorID)
	cfg, _ := h.repo.GetConfiguration(r.Context(), connectorID)
	if cfg == nil {
		cfg = &domain.ConnectorConfiguration{ConnectorID: connectorID, Config: map[string]interface{}{}}
	}

	// A test must exercise the real path, not the base stub's fabricated
	// "sandbox connection test passed". No credential = an honest failure.
	_ = provider
	if cred == nil {
		writeJSON(w, http.StatusOK, map[string]interface{}{"success": true, "data": &domain.TestResult{Success: false, Message: "no credentials saved — connect this provider first"}})
		return
	}
	if verr := h.validateCredential(r.Context(), connector.ProviderName, cred, cfg); verr != nil {
		writeJSON(w, http.StatusOK, map[string]interface{}{"success": true, "data": &domain.TestResult{Success: false, Message: verr.Error()}})
		return
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{"success": true, "data": &domain.TestResult{Success: true, Message: "credential accepted by " + connector.ProviderName}})
}

// ─── POST /api/v1/connectors/{id}/credentials ────────────────────────────────

func (h *ConnectorHandler) SaveCredential(w http.ResponseWriter, r *http.Request) {
	connectorID := chi.URLParam(r, "id")
	orgID, ok := orgIDFromRequest(r)
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthenticated request")
		return
	}

	// Validate connector exists and belongs to the org
	_, err := h.repo.GetConnector(r.Context(), orgID, connectorID)
	if err != nil {
		writeError(w, http.StatusNotFound, "connector not found")
		return
	}

	var req struct {
		AuthType string `json:"auth_type"`
		Payload  string `json:"payload"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if req.AuthType == "" || req.Payload == "" {
		writeError(w, http.StatusBadRequest, "auth_type and payload are required")
		return
	}

	now := time.Now()
	cred := &domain.ConnectorCredential{
		ConnectorID:      connectorID,
		OrgID:            orgID,
		AuthType:         req.AuthType,
		EncryptedPayload: []byte(req.Payload),
		CreatedAt:        now,
		UpdatedAt:        now,
	}

	connector, err := h.repo.GetConnector(r.Context(), orgID, connectorID)
	if err != nil {
		writeError(w, http.StatusNotFound, "connector not found")
		return
	}
	cfg, _ := h.repo.GetConfiguration(r.Context(), connectorID)
	if verr := h.validateCredential(r.Context(), connector.ProviderName, cred, cfg); verr != nil {
		writeError(w, http.StatusUnprocessableEntity, "credential rejected: "+verr.Error())
		return
	}

	if err := h.repo.SaveCredential(r.Context(), cred); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}

	// Connected only after the provider accepted the credential.
	_ = h.repo.UpdateConnectorState(r.Context(), connectorID, domain.StateConnected)

	writeJSON(w, http.StatusOK, map[string]interface{}{"success": true, "message": "credentials saved successfully"})
}

// ─── GET/PUT /api/v1/connectors/{id}/config ──────────────────────────────────
//
// Needed specifically for connectors created through the OAuth flow
// (github, microsoft_teams, sharepoint): Authorize/Callback has no form to
// collect object-scoping settings (which repository, which team+channel,
// which site) mid-redirect, so those connectors land Connected with no
// config yet, and this is how the product's follow-up "finish setup" step
// supplies it — same repo methods CreateConnector already uses inline.

func (h *ConnectorHandler) GetConfiguration(w http.ResponseWriter, r *http.Request) {
	connectorID := chi.URLParam(r, "id")
	orgID, ok := orgIDFromRequest(r)
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthenticated request")
		return
	}
	if _, err := h.repo.GetConnector(r.Context(), orgID, connectorID); err != nil {
		writeError(w, http.StatusNotFound, "connector not found")
		return
	}
	cfg, err := h.repo.GetConfiguration(r.Context(), connectorID)
	if err != nil || cfg == nil {
		writeJSON(w, http.StatusOK, map[string]interface{}{"success": true, "data": map[string]interface{}{}})
		return
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{"success": true, "data": cfg.Config})
}

func (h *ConnectorHandler) SaveConfiguration(w http.ResponseWriter, r *http.Request) {
	connectorID := chi.URLParam(r, "id")
	orgID, ok := orgIDFromRequest(r)
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthenticated request")
		return
	}
	connector, err := h.repo.GetConnector(r.Context(), orgID, connectorID)
	if err != nil {
		writeError(w, http.StatusNotFound, "connector not found")
		return
	}

	var req struct {
		Config map[string]interface{} `json:"config"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || len(req.Config) == 0 {
		writeError(w, http.StatusBadRequest, "a non-empty config object is required")
		return
	}

	now := time.Now()
	cfg := &domain.ConnectorConfiguration{ConnectorID: connectorID, Config: req.Config, CreatedAt: now, UpdatedAt: now}

	// Prove the new config actually works against the live provider before
	// keeping it — same standard as saving a credential.
	cred, _ := h.repo.GetCredential(r.Context(), connectorID)
	if cred != nil {
		if verr := h.validateCredential(r.Context(), connector.ProviderName, cred, cfg); verr != nil {
			writeError(w, http.StatusUnprocessableEntity, "configuration rejected: "+verr.Error())
			return
		}
	}

	if err := h.repo.SaveConfiguration(r.Context(), cfg); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{"success": true, "message": "configuration saved successfully"})
}

// ─── OAuth: "Connect via <Provider>" ──────────────────────────────────────────

// redirectToApp sends the browser back to the connectors settings page in
// the product (not a JSON response — this whole flow is a browser
// navigation, started by a link click and ending with a page load).
func (h *ConnectorHandler) redirectToApp(w http.ResponseWriter, r *http.Request, query string) {
	http.Redirect(w, r, h.webAppURL+"/admin/connectors?"+query, http.StatusFound)
}

// Authorize handles GET /api/v1/connectors/oauth/{provider}/authorize —
// starts the login flow by redirecting to the provider's own consent
// screen. The caller never sees or handles a token; that only ever touches
// this server, in Callback below.
//
// {provider} here is the connector's own provider_name (e.g. "onedrive"),
// not necessarily the OAuth app config key — Teams/OneDrive/Outlook/
// SharePoint are four connectors sharing one Entra app ("microsoft"), so
// connOAuth.ConfigKeyForConnector maps between the two. Which specific
// connector was requested rides in the signed state, since the callback
// URL is fixed by whatever's registered with the provider and can only
// ever carry the shared config key back.
//
// An optional ?connector_id=<uuid> marks this as a reconnect of an existing
// connector: after that row is proven to belong to the caller's org it is
// added to the signed state as well, so the callback rebinds that exact row
// (see Callback).
func (h *ConnectorHandler) Authorize(w http.ResponseWriter, r *http.Request) {
	if h.oauth == nil || h.stateSigner == nil {
		writeError(w, http.StatusServiceUnavailable, "OAuth is not configured on this deployment")
		return
	}
	reqCtx := types.FromContext(r.Context())
	if reqCtx == nil || reqCtx.Identity == nil {
		writeError(w, http.StatusUnauthorized, "unauthenticated request")
		return
	}
	providerKey := chi.URLParam(r, "provider")
	cfg, ok := h.oauth.Config(connOAuth.ConfigKeyForConnector(providerKey))
	if !ok {
		writeError(w, http.StatusServiceUnavailable, "OAuth is not configured for provider: "+providerKey)
		return
	}

	// Optional connector_id names the exact row a reconnect is authorized to
	// rebind (the web caller sends it from the connection the user clicked
	// "Reconnect" on). It is signed only after proving the row belongs to the
	// caller's org — a scoped GetConnector is the proof, since it cannot
	// return a row outside that org. An id that doesn't resolve inside the
	// org is dropped and treated as absent rather than rejected: the flow
	// falls back to the legacy (org, provider) match instead of stranding the
	// user, and a connecting attacker still cannot name someone else's row.
	// A connector id that names a different provider than the URL is also
	// dropped — that can only come from a mismatched or forged link.
	var connectorID uuid.UUID
	if raw := r.URL.Query().Get("connector_id"); raw != "" {
		parsed, perr := uuid.Parse(raw)
		if perr != nil {
			writeError(w, http.StatusBadRequest, "connector_id must be a valid UUID")
			return
		}
		if c, cerr := h.repo.GetConnector(r.Context(), reqCtx.Identity.OrganizationID.String(), parsed.String()); cerr == nil && c != nil && c.ProviderName == providerKey {
			connectorID = parsed
		}
	}

	state, err := h.stateSigner.Sign(reqCtx.Identity.OrganizationID, reqCtx.Identity.UserID, providerKey, connectorID)
	if err != nil {
		h.log.Error("failed to sign oauth state", "provider", providerKey, "error", err)
		writeError(w, http.StatusInternalServerError, "failed to start authorization")
		return
	}

	http.Redirect(w, r, cfg.AuthCodeURL(state), http.StatusFound)
}

// Callback handles GET /api/v1/connectors/oauth/{provider}/callback — the
// provider redirects the browser here with a one-time code after the user
// approves. Exchanges it for a real token server-side, proves that token
// against the live provider via the same validateCredential path manual
// entry uses, and only then creates/updates the connector as Connected.
//
// {provider} here is whatever's baked into the redirect_uri registered with
// the external provider — for Teams/OneDrive/Outlook/SharePoint that's
// always the shared "microsoft" key, never the specific connector. The
// specific connector name travels in the signed state instead (see
// Authorize above) and is what everything downstream actually uses.
//
// When the state also carries a connector id (a reconnect), that exact row
// is rebound — after being re-checked against the org — instead of the
// first (org, provider) row being fuzzy-matched, so two connections sharing
// a provider can't be conflated.
func (h *ConnectorHandler) Callback(w http.ResponseWriter, r *http.Request) {
	urlProviderKey := chi.URLParam(r, "provider")

	if h.oauth == nil || h.stateSigner == nil {
		h.redirectToApp(w, r, "oauth_error=not_configured")
		return
	}
	if errParam := r.URL.Query().Get("error"); errParam != "" {
		// The user declined consent, or the provider itself errored.
		h.redirectToApp(w, r, "oauth_error="+url.QueryEscape(errParam))
		return
	}

	orgID, _, providerKey, signedConnectorID, err := h.stateSigner.Verify(r.URL.Query().Get("state"))
	if err != nil {
		h.log.Warn("oauth callback: invalid state", "provider", urlProviderKey, "error", err)
		h.redirectToApp(w, r, "oauth_error=invalid_state")
		return
	}

	cfg, ok := h.oauth.Config(urlProviderKey)
	if !ok {
		h.redirectToApp(w, r, "oauth_error=not_configured")
		return
	}

	token, err := cfg.Exchange(r.Context(), r.URL.Query().Get("code"))
	if err != nil {
		h.log.Warn("oauth callback: code exchange failed", "provider", providerKey, "error", err)
		h.redirectToApp(w, r, "oauth_error=exchange_failed")
		return
	}

	provider, err := h.registry.Resolve(providerKey)
	if err != nil {
		h.redirectToApp(w, r, "oauth_error=unknown_provider")
		return
	}

	payload := map[string]string{"token": token.AccessToken}
	if token.RefreshToken != "" {
		payload["refresh_token"] = token.RefreshToken
	}
	// Salesforce's token response carries a per-org instance_url that every
	// subsequent API call must target instead of the shared login host —
	// harmless to check for on every provider since only Salesforce ever
	// sets it.
	if instanceURL, ok := token.Extra("instance_url").(string); ok && instanceURL != "" {
		payload["instance_url"] = instanceURL
	}
	payloadBytes, _ := json.Marshal(payload)

	orgIDStr := orgID.String()

	// A reconnect state names the exact row it is authorized to rebind. The
	// state is signed, but do not trust the id on its own: the row could have
	// been deleted or moved out of this org during the up-to-ten minutes the
	// user spent on the provider's consent screen. One org-scoped GetConnector
	// is cheap defence in depth, and it also confirms the row's provider
	// matches what the state says. If it does not resolve, fall through to the
	// legacy (org, provider) match below rather than binding credentials to a
	// foreign row or stranding the user — the same behavior as when no id was
	// ever signed.
	var connector *domain.Connector
	if signedConnectorID != uuid.Nil {
		if c, cerr := h.repo.GetConnector(r.Context(), orgIDStr, signedConnectorID.String()); cerr == nil && c != nil && c.ProviderName == providerKey {
			connector = c
		}
	}

	// No named connector (first-time connect, a legacy state, or a named row
	// that no longer resolves): reuse an existing connector for this
	// org+provider rather than creating a duplicate row every time someone
	// re-authorizes (e.g. to refresh scopes, or after manually disconnecting).
	if connector == nil {
		existing, _ := h.repo.ListConnectors(r.Context(), orgIDStr)
		for _, c := range existing {
			if c.ProviderName == providerKey {
				connector = c
				break
			}
		}
	}
	now := time.Now()
	if connector == nil {
		connector = &domain.Connector{
			ID:           uuid.NewString(),
			OrgID:        orgIDStr,
			Name:         provider.Manifest().DisplayName,
			ProviderName: providerKey,
			State:        domain.StateDisconnected,
			SyncPolicy:   domain.SyncPolicyEveryHour,
			Enabled:      true,
			CreatedAt:    now,
			UpdatedAt:    now,
		}
		if err := h.repo.CreateConnector(r.Context(), connector); err != nil {
			h.log.Error("oauth callback: failed to create connector", "provider", providerKey, "error", err)
			h.redirectToApp(w, r, "oauth_error=save_failed")
			return
		}
	}

	cred := &domain.ConnectorCredential{
		ConnectorID:      connector.ID,
		OrgID:            orgIDStr,
		AuthType:         "oauth",
		EncryptedPayload: payloadBytes,
		CreatedAt:        now,
		UpdatedAt:        now,
	}
	cfgRow, _ := h.repo.GetConfiguration(r.Context(), connector.ID)
	if verr := h.validateCredential(r.Context(), providerKey, cred, cfgRow); verr != nil {
		h.log.Warn("oauth callback: credential rejected by provider", "provider", providerKey, "error", verr)
		h.redirectToApp(w, r, "oauth_error="+url.QueryEscape("credential rejected: "+verr.Error()))
		return
	}
	if err := h.repo.SaveCredential(r.Context(), cred); err != nil {
		h.log.Error("oauth callback: failed to save credential", "provider", providerKey, "error", err)
		h.redirectToApp(w, r, "oauth_error=save_failed")
		return
	}
	_ = h.repo.UpdateConnectorState(r.Context(), connector.ID, domain.StateConnected)

	h.redirectToApp(w, r, "oauth_success="+providerKey)
}
