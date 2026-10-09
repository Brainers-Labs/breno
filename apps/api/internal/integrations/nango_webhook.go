package integrations

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"strings"

	"company-brain/api/internal/connector/application"
	"company-brain/api/internal/connector/domain"
	"company-brain/api/internal/connector/infrastructure"
	"company-brain/api/internal/infrastructure/database/postgres"
	"company-brain/api/internal/observability/metrics"
	"company-brain/api/internal/shared/response"

	"github.com/google/uuid"
)

// NangoWebhookHandler receives Nango's auth webhooks: the moment an OAuth flow
// finishes (or a token refresh fails) Nango tells us, and this endpoint records
// the connection's state and enqueues its first sync immediately.
//
// It exists because the alternative is polling. Nango keeps the tokens and
// knows a connection is live the instant the user finishes the consent screen;
// Breno only finds out when the connection is reconciled, which is now an
// hourly safety net. Until then the workspace shows a connection it just made
// as missing, or a dead one as healthy. The webhook closes that window.
type NangoWebhookHandler struct {
	log *slog.Logger
	// routes maps the connection named by the delivery to the workspace that
	// owns it. It reads connector_webhook_routes, the one table a cross-tenant
	// lookup by an opaque external key is legitimate for.
	routes  RouteFinder
	state   ConnectorStateSetter
	enqueue SyncEnqueuer
}

// RouteFinder resolves an external key to the connections it belongs to
// (the sync queue's route index).
type RouteFinder interface {
	Routes(ctx context.Context, provider string, keys []string) ([]infrastructure.Route, error)
}

// ConnectorStateSetter moves a connection to a state without a full update —
// StateConnected when Nango reports a good authorization, StateExpired when it
// reports a failed one.
type ConnectorStateSetter interface {
	UpdateConnectorState(ctx context.Context, connectorID string, state domain.ConnectorState) error
}

// SyncEnqueuer queues a sync job (the connector queue).
type SyncEnqueuer interface {
	Enqueue(ctx context.Context, req application.EnqueueRequest) (*domain.SyncJob, error)
}

// ErrNangoRejected reports a delivery that was not accepted: a bad signature, a
// body that is not a Nango webhook, or a webhook endpoint with no secret
// configured. It is always answered with a 4xx — Nango retries a delivery it
// believes failed, and a delivery we cannot trust must not be replayed at us
// until it succeeds.
var ErrNangoRejected = errors.New("nango webhook: rejected")

func NewNangoWebhookHandler(log *slog.Logger) *NangoWebhookHandler {
	return &NangoWebhookHandler{log: log}
}

// SetRouting wires what the handler acts on. It is separate from the
// constructor because the queue and the connector engine are built after the
// handler in bootstrap.
func (h *NangoWebhookHandler) SetRouting(routes RouteFinder, state ConnectorStateSetter, enqueue SyncEnqueuer) {
	h.routes, h.state, h.enqueue = routes, state, enqueue
}

// nangoAuthEvent is the body of a Nango webhook, restricted to the fields this
// endpoint acts on. Nango sends three kinds — sync, auth and forward — and only
// auth concerns it, so everything else about a delivery is deliberately not
// decoded: nothing here interprets provider data.
type nangoAuthEvent struct {
	Type              string `json:"type"`
	ConnectionID      string `json:"connectionId"`
	ProviderConfigKey string `json:"providerConfigKey"`
	Provider          string `json:"provider"`
	Environment       string `json:"environment"`
	Success           bool   `json:"success"`
	Operation         string `json:"operation"`
	Error             string `json:"error"`
}

// Webhook handles POST /api/v1/integrations/nango/webhook.
func (h *NangoWebhookHandler) Webhook(w http.ResponseWriter, r *http.Request) {
	body, err := io.ReadAll(io.LimitReader(r.Body, 1<<20))
	if err != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_BODY", "could not read the request body", nil)
		return
	}
	if err := verifyNangoSignature(nangoWebhookSecret(), r.Header, body); err != nil {
		metrics.CountWebhook("nango", "rejected")
		// The reason stays in the log: telling an unauthenticated caller which
		// part of its signature was wrong helps only someone probing.
		h.log.Warn("nango webhook: rejected", "error", err)
		response.Error(w, http.StatusUnauthorized, "INVALID_SIGNATURE", "the webhook signature is not valid", nil)
		return
	}

	var ev nangoAuthEvent
	if err := json.Unmarshal(body, &ev); err != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_BODY", "the webhook body is not valid JSON", nil)
		return
	}
	// A sync or forward delivery is not this endpoint's business, but it is a
	// valid delivery: acknowledge it so Nango does not retry it forever.
	if ev.Type != "auth" {
		response.JSON(w, http.StatusOK, map[string]any{
			"acknowledged": true, "event_type": ev.Type, "ignored": true,
		}, nil)
		return
	}
	if ev.ConnectionID == "" || ev.ProviderConfigKey == "" {
		response.Error(w, http.StatusBadRequest, "INVALID_BODY", "an auth webhook must name a connection", nil)
		return
	}

	res := &nangoWebhookResult{Acknowledged: true, Operation: ev.Operation, Provider: ev.Provider, Success: ev.Success}
	if h.routes == nil || h.state == nil || h.enqueue == nil {
		// Wired but incomplete: say so instead of acknowledging work that will
		// not happen, so it is visible in Nango's delivery log.
		h.log.Error("nango webhook: no routing configured")
		response.Error(w, http.StatusServiceUnavailable, "NOT_CONFIGURED", "connections are not configured on this server", nil)
		return
	}

	ctx := r.Context()
	conns, err := h.routes.Routes(ctx, "nango", []string{NangoRouteKey(ev.ProviderConfigKey, ev.ConnectionID)})
	if err != nil {
		h.log.Error("nango webhook: route lookup failed", "error", err, "connection_id", ev.ConnectionID)
		response.Error(w, http.StatusInternalServerError, "INTERNAL_ERROR", "could not resolve the connection", nil)
		return
	}
	res.Connections = len(conns)
	// A delivery that maps to nothing is acknowledged, not failed: the route is
	// written by the connect flow, so an unmapped event is either not ours or
	// arrived before our own record of it — and the hourly reconcile is the
	// backstop for that race. Failing it would only make Nango retry a delivery
	// whose outcome will not change.
	if len(conns) == 0 {
		h.log.Warn("nango webhook: no workspace owns this connection",
			"connection_id", ev.ConnectionID, "integration", ev.ProviderConfigKey, "operation", ev.Operation)
		metrics.CountWebhook("nango", "unmapped")
		response.JSON(w, http.StatusOK, res, nil)
		return
	}

	for _, c := range conns {
		orgID, err := uuid.Parse(c.OrgID)
		if err != nil {
			h.log.Warn("nango webhook: bad workspace id on a route", "org_id", c.OrgID, "error", err)
			continue
		}
		// The route table is not tenant-scoped; everything it points at is.
		cctx := postgres.ScopeToOrg(ctx, orgID)
		state := domain.StateConnected
		if !ev.Success {
			state = domain.StateExpired
		}
		if err := h.state.UpdateConnectorState(cctx, c.ConnectorID, state); err != nil {
			h.log.Warn("nango webhook: connection state not updated",
				"connector_id", c.ConnectorID, "state", state, "error", err)
			continue
		}
		res.StateUpdated++
		if !ev.Success {
			continue
		}
		// The first sync of a connection that has just been authorized: no
		// delay, because nothing is debouncing here.
		if _, err := h.enqueue.Enqueue(cctx, application.EnqueueRequest{
			OrgID: c.OrgID, ConnectorID: c.ConnectorID, Trigger: domain.TriggerWebhook,
		}); err != nil {
			h.log.Warn("nango webhook: first sync not queued", "connector_id", c.ConnectorID, "error", err)
			continue
		}
		res.SyncsQueued++
	}
	if res.StateUpdated == 0 {
		metrics.CountWebhook("nango", "unmapped")
	} else {
		metrics.CountWebhook("nango", "accepted")
		metrics.CountSyncEnqueued(string(domain.TriggerWebhook), res.SyncsQueued)
	}
	if !ev.Success {
		h.log.Info("nango webhook: authorization failed", "connection_id", ev.ConnectionID,
			"integration", ev.ProviderConfigKey, "operation", ev.Operation, "error", ev.Error)
	}
	response.JSON(w, http.StatusOK, res, nil)
}

// nangoWebhookResult is what the endpoint reports about a delivery. It counts
// only what happened, so a delivery that resolved to a workspace but changed
// nothing reads as such.
type nangoWebhookResult struct {
	Acknowledged bool   `json:"acknowledged"`
	Operation    string `json:"operation,omitempty"`
	Provider     string `json:"provider,omitempty"`
	Success      bool   `json:"success"`
	Connections  int    `json:"connections"`
	StateUpdated int    `json:"state_updated"`
	SyncsQueued  int    `json:"syncs_queued"`
}

// nangoWebhookSecret is the key Nango signs a webhook with: the environment's
// secret key, unless a separate webhook secret was configured.
func nangoWebhookSecret() string {
	if v := os.Getenv("NANGO_WEBHOOK_SECRET"); v != "" {
		return v
	}
	return os.Getenv("NANGO_SECRET_KEY")
}

// verifyNangoSignature checks the signature Nango puts on a delivery.
//
// Nango has signed two ways across releases and both are still in the wild:
// HMAC-SHA256 of the body keyed by the secret (X-Nango-Hmac-Sha256), and a
// plain SHA-256 of the secret followed by the body (X-Nango-Signature). Both
// are verified here, because which one arrives depends on the Nango version
// rather than on anything the operator chose — and a rejected delivery is a
// connection that stays wrong until the hourly reconcile.
//
// The plain-hash form is a secret-prefix construction, which a length-extension
// attack can append to; that is not exploitable here because a body with
// anything appended after the JSON object fails to parse as JSON below, and the
// parsed body — not the raw one — is what acts.
func verifyNangoSignature(secret string, headers http.Header, body []byte) error {
	if secret == "" {
		return fmt.Errorf("%w: no secret configured (NANGO_WEBHOOK_SECRET or NANGO_SECRET_KEY)", ErrNangoRejected)
	}
	sig := headers.Get("X-Nango-Hmac-Sha256")
	if sig == "" {
		sig = headers.Get("X-Nango-Signature")
	}
	if sig == "" {
		return fmt.Errorf("%w: no signature header", ErrNangoRejected)
	}
	sig = strings.TrimPrefix(strings.TrimSpace(sig), "sha256=")

	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write(body)
	if hmac.Equal([]byte(sig), []byte(hex.EncodeToString(mac.Sum(nil)))) {
		return nil
	}
	// The legacy form: sha256(secret || body), hex.
	sum := sha256.Sum256(append([]byte(secret), body...))
	if hmac.Equal([]byte(sig), []byte(hex.EncodeToString(sum[:]))) {
		return nil
	}
	return fmt.Errorf("%w: signature mismatch", ErrNangoRejected)
}
