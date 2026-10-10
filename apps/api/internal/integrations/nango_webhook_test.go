package integrations

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"company-brain/api/internal/connector/application"
	"company-brain/api/internal/connector/domain"
	"company-brain/api/internal/connector/infrastructure"
	"company-brain/api/internal/infrastructure/database/postgres"

	"github.com/google/uuid"
)

type fakeStateSetter struct {
	set []struct {
		connectorID string
		state       domain.ConnectorState
		orgID       uuid.UUID
		scoped      bool
	}
	err error
}

func (f *fakeStateSetter) UpdateConnectorState(ctx context.Context, connectorID string, state domain.ConnectorState) error {
	org, ok := postgres.OrgIDFromContext(ctx)
	f.set = append(f.set, struct {
		connectorID string
		state       domain.ConnectorState
		orgID       uuid.UUID
		scoped      bool
	}{connectorID, state, org, ok})
	return f.err
}

type fakeQueue struct {
	reqs []application.EnqueueRequest
	orgs []uuid.UUID
	err  error
}

func (f *fakeQueue) Enqueue(ctx context.Context, req application.EnqueueRequest) (*domain.SyncJob, error) {
	org, _ := postgres.OrgIDFromContext(ctx)
	f.orgs = append(f.orgs, org)
	f.reqs = append(f.reqs, req)
	return &domain.SyncJob{ID: "j"}, f.err
}

type fakeNangoRoutes struct {
	provider string
	keys     []string
	out      []infrastructure.Route
	err      error
}

func (f *fakeNangoRoutes) Routes(_ context.Context, provider string, keys []string) ([]infrastructure.Route, error) {
	f.provider, f.keys = provider, keys
	return f.out, f.err
}

// nangoSign signs a body the way Nango does today.
func nangoSign(secret string, body []byte) string {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write(body)
	return hex.EncodeToString(mac.Sum(nil))
}

func newNangoWebhook(t *testing.T, routes *fakeNangoRoutes, state *fakeStateSetter, queue *fakeQueue) *NangoWebhookHandler {
	t.Helper()
	h := NewNangoWebhookHandler(slog.New(slog.NewTextHandler(io.Discard, nil)))
	h.SetRouting(routes, state, queue)
	return h
}

// deliver posts a signed body at the handler and returns the response.
func deliver(t *testing.T, h *NangoWebhookHandler, signature string, body []byte) (*httptest.ResponseRecorder, map[string]any) {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, "/api/v1/integrations/nango/webhook", strings.NewReader(string(body)))
	if signature != "" {
		req.Header.Set("X-Nango-Hmac-Sha256", signature)
	}
	w := httptest.NewRecorder()
	h.Webhook(w, req)
	var decoded struct {
		Success bool           `json:"success"`
		Data    map[string]any `json:"data"`
	}
	_ = json.Unmarshal(w.Body.Bytes(), &decoded)
	return w, decoded.Data
}

// A finished authorization is recorded and synced at once: the workspace must
// not wait for the hourly reconcile to see the connection it just made.
func TestNangoWebhook_AuthorizedConnectionSyncsImmediately(t *testing.T) {
	t.Setenv("NANGO_WEBHOOK_SECRET", "")
	t.Setenv("NANGO_SECRET_KEY", "s3cret")
	org, conn := uuid.New(), uuid.New()
	routes := &fakeNangoRoutes{out: []infrastructure.Route{{ConnectorID: conn.String(), OrgID: org.String()}}}
	state, queue := &fakeStateSetter{}, &fakeQueue{}
	h := newNangoWebhook(t, routes, state, queue)

	body := []byte(`{"type":"auth","connectionId":"nango-1","providerConfigKey":"slack","provider":"slack",
		"environment":"prod","success":true,"operation":"creation"}`)
	w, data := deliver(t, h, nangoSign("s3cret", body), body)

	if w.Code != http.StatusOK {
		t.Fatalf("status %d: %s", w.Code, w.Body)
	}
	if routes.provider != "nango" || len(routes.keys) != 1 || routes.keys[0] != "slack/nango-1" {
		t.Fatalf("route lookup %q %v", routes.provider, routes.keys)
	}
	if len(state.set) != 1 || state.set[0].connectorID != conn.String() ||
		state.set[0].state != domain.StateConnected || state.set[0].orgID != org || !state.set[0].scoped {
		t.Fatalf("state %+v", state.set)
	}
	if len(queue.reqs) != 1 || queue.reqs[0].ConnectorID != conn.String() || queue.reqs[0].OrgID != org.String() ||
		queue.reqs[0].Trigger != domain.TriggerWebhook || queue.reqs[0].Delay != 0 {
		t.Fatalf("enqueue %+v", queue.reqs)
	}
	if queue.orgs[0] != org {
		t.Fatalf("the queued sync was not scoped to the workspace: %v", queue.orgs[0])
	}
	if data["connections"] != float64(1) || data["syncs_queued"] != float64(1) || data["state_updated"] != float64(1) {
		t.Fatalf("reported %+v", data)
	}
}

// A rejected authorization expires the connection and queues nothing: the fix
// is a person reconnecting, not another sync.
func TestNangoWebhook_FailedAuthorizationExpiresTheConnection(t *testing.T) {
	t.Setenv("NANGO_SECRET_KEY", "s3cret")
	org, conn := uuid.New(), uuid.New()
	routes := &fakeNangoRoutes{out: []infrastructure.Route{{ConnectorID: conn.String(), OrgID: org.String()}}}
	state, queue := &fakeStateSetter{}, &fakeQueue{}
	h := newNangoWebhook(t, routes, state, queue)

	body := []byte(`{"type":"auth","connectionId":"nango-1","providerConfigKey":"slack","success":false,
		"operation":"refresh","error":"refresh token revoked"}`)
	w, data := deliver(t, h, nangoSign("s3cret", body), body)

	if w.Code != http.StatusOK || len(state.set) != 1 || state.set[0].state != domain.StateExpired {
		t.Fatalf("status %d state %+v", w.Code, state.set)
	}
	if len(queue.reqs) != 0 || data["syncs_queued"] != float64(0) {
		t.Fatalf("a failed authorization must not queue a sync: %+v", queue.reqs)
	}
}

// The endpoint is inert without a valid signature, whichever secret is wrong.
func TestNangoWebhook_RejectsBadSignature(t *testing.T) {
	t.Setenv("NANGO_WEBHOOK_SECRET", "")
	t.Setenv("NANGO_SECRET_KEY", "s3cret")
	routes := &fakeNangoRoutes{out: []infrastructure.Route{{ConnectorID: uuid.NewString(), OrgID: uuid.NewString()}}}
	state, queue := &fakeStateSetter{}, &fakeQueue{}
	h := newNangoWebhook(t, routes, state, queue)
	body := []byte(`{"type":"auth","connectionId":"nango-1","providerConfigKey":"slack","success":true}`)

	if w, _ := deliver(t, h, nangoSign("wrong", body), body); w.Code != http.StatusUnauthorized {
		t.Fatalf("wrong secret: status %d", w.Code)
	}
	if w, _ := deliver(t, h, "", body); w.Code != http.StatusUnauthorized {
		t.Fatalf("unsigned: status %d", w.Code)
	}
	if routes.keys != nil || len(state.set) != 0 || len(queue.reqs) != 0 {
		t.Fatal("a rejected delivery must not be acted on")
	}
	// A tampered body fails even with a signature the caller saw.
	if w, _ := deliver(t, h, nangoSign("s3cret", body), append(body, ' ')); w.Code != http.StatusUnauthorized {
		t.Fatalf("tampered body: status %d", w.Code)
	}
}

// Older Nango releases signed with sha256(secret || body) and the header
// X-Nango-Signature; both are still in the wild, so both are accepted.
func TestNangoWebhook_AcceptsTheLegacySignature(t *testing.T) {
	t.Setenv("NANGO_WEBHOOK_SECRET", "")
	t.Setenv("NANGO_SECRET_KEY", "s3cret")
	org, conn := uuid.New(), uuid.New()
	routes := &fakeNangoRoutes{out: []infrastructure.Route{{ConnectorID: conn.String(), OrgID: org.String()}}}
	h := newNangoWebhook(t, routes, &fakeStateSetter{}, &fakeQueue{})
	body := []byte(`{"type":"auth","connectionId":"nango-1","providerConfigKey":"slack","success":true}`)
	sum := sha256.Sum256(append([]byte("s3cret"), body...))
	sig := hex.EncodeToString(sum[:])

	req := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(string(body)))
	req.Header.Set("X-Nango-Signature", sig)
	w := httptest.NewRecorder()
	h.Webhook(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("legacy signature refused: %d %s", w.Code, w.Body)
	}
}

// A dedicated webhook secret wins over the environment secret key, so an
// operator can rotate one without the other.
func TestNangoWebhook_ConfiguredSecretWins(t *testing.T) {
	t.Setenv("NANGO_WEBHOOK_SECRET", "hook")
	t.Setenv("NANGO_SECRET_KEY", "s3cret")
	org, conn := uuid.New(), uuid.New()
	routes := &fakeNangoRoutes{out: []infrastructure.Route{{ConnectorID: conn.String(), OrgID: org.String()}}}
	h := newNangoWebhook(t, routes, &fakeStateSetter{}, &fakeQueue{})
	body := []byte(`{"type":"auth","connectionId":"nango-1","providerConfigKey":"slack","success":true}`)

	if w, _ := deliver(t, h, nangoSign("hook", body), body); w.Code != http.StatusOK {
		t.Fatalf("configured secret refused: %d", w.Code)
	}
	if w, _ := deliver(t, h, nangoSign("s3cret", body), body); w.Code != http.StatusUnauthorized {
		t.Fatalf("environment key accepted while a webhook secret is set: %d", w.Code)
	}
}

// Nango sends sync and forward deliveries to the same URL. They are not this
// endpoint's business — acknowledged so they are not retried, and not acted on.
func TestNangoWebhook_IgnoresNonAuthDeliveries(t *testing.T) {
	t.Setenv("NANGO_SECRET_KEY", "s3cret")
	routes := &fakeNangoRoutes{out: []infrastructure.Route{{ConnectorID: uuid.NewString(), OrgID: uuid.NewString()}}}
	state, queue := &fakeStateSetter{}, &fakeQueue{}
	h := newNangoWebhook(t, routes, state, queue)
	body := []byte(`{"type":"sync","connectionId":"nango-1","providerConfigKey":"slack","syncName":"messages"}`)

	w, data := deliver(t, h, nangoSign("s3cret", body), body)
	if w.Code != http.StatusOK || data["ignored"] != true || data["event_type"] != "sync" {
		t.Fatalf("status %d data %+v", w.Code, data)
	}
	if routes.keys != nil || len(state.set) != 0 || len(queue.reqs) != 0 {
		t.Fatal("a non-auth delivery must not be acted on")
	}
}

// A delivery naming a connection this deployment does not own is acknowledged,
// not failed: the route is written by the connect flow, and the hourly
// reconcile covers the race where the webhook arrives first.
func TestNangoWebhook_UnmappedConnectionIsAcknowledged(t *testing.T) {
	t.Setenv("NANGO_SECRET_KEY", "s3cret")
	routes := &fakeNangoRoutes{}
	state, queue := &fakeStateSetter{}, &fakeQueue{}
	h := newNangoWebhook(t, routes, state, queue)
	body := []byte(`{"type":"auth","connectionId":"someone-elses","providerConfigKey":"slack","success":true}`)

	w, data := deliver(t, h, nangoSign("s3cret", body), body)
	if w.Code != http.StatusOK || data["connections"] != float64(0) || data["syncs_queued"] != float64(0) {
		t.Fatalf("status %d data %+v", w.Code, data)
	}
	if len(state.set) != 0 || len(queue.reqs) != 0 {
		t.Fatal("nothing may be acted on for an unmapped delivery")
	}
}

// A body that is not Nango's is refused before it reaches the routing.
func TestNangoWebhook_RejectsMalformedBody(t *testing.T) {
	t.Setenv("NANGO_SECRET_KEY", "s3cret")
	h := newNangoWebhook(t, &fakeNangoRoutes{}, &fakeStateSetter{}, &fakeQueue{})

	notJSON := []byte(`{`)
	if w, _ := deliver(t, h, nangoSign("s3cret", notJSON), notJSON); w.Code != http.StatusBadRequest {
		t.Fatalf("malformed body: status %d", w.Code)
	}
	nameless := []byte(`{"type":"auth","success":true}`)
	if w, _ := deliver(t, h, nangoSign("s3cret", nameless), nameless); w.Code != http.StatusBadRequest {
		t.Fatalf("auth event with no connection: status %d", w.Code)
	}
}

// An endpoint with no secret configured refuses everything rather than
// accepting unauthenticated state changes.
func TestNangoWebhook_NoSecretConfigured(t *testing.T) {
	t.Setenv("NANGO_WEBHOOK_SECRET", "")
	t.Setenv("NANGO_SECRET_KEY", "")
	h := newNangoWebhook(t, &fakeNangoRoutes{}, &fakeStateSetter{}, &fakeQueue{})
	body := []byte(`{"type":"auth","connectionId":"nango-1","providerConfigKey":"slack","success":true}`)
	if w, _ := deliver(t, h, "anything", body); w.Code != http.StatusUnauthorized {
		t.Fatalf("status %d", w.Code)
	}
}
