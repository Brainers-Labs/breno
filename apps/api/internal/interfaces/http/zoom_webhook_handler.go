package http

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"os"

	"company-brain/api/internal/application/meetings"
	"company-brain/api/internal/application/meetings/zoom"
	"company-brain/api/internal/config"
	"company-brain/api/internal/shared/response"
	"github.com/google/uuid"
)

// ZoomWebhookHandler receives Zoom's Cloud Recording webhook: it answers the
// one-time endpoint validation handshake, verifies every other delivery's
// signature, and on recording.completed routes the recording to the workspace
// that linked the delivering Zoom account (payload.account_id →
// zoom_accounts), then downloads it and feeds it into the same meeting-minutes
// pipeline manual audio uploads use (F2/F4).
//
// Multi-tenant: there is no default workspace. A recording from a Zoom
// account no workspace has linked (Settings → Workspace → Zoom account ID) is
// rejected with 404 ZOOM_ACCOUNT_NOT_LINKED and never ingested. The old
// ZOOM_MEETING_ORG_ID single-org routing was removed.
//
// Inert until the app credentials (ZOOM_ACCOUNT_ID/CLIENT_ID/CLIENT_SECRET/
// WEBHOOK_SECRET) and the account store are set — same unset-credential
// contract as the S3 storage driver and Sentry.
type ZoomWebhookHandler struct {
	cfg        config.ZoomConfig
	meetingSvc *meetings.Service
	accounts   ZoomAccounts
	ingest     func(ctx context.Context, orgID uuid.UUID, p zoom.RecordingCompletedPayload, downloadToken string)
}

// ZoomAccounts is the workspace ↔ Zoom account mapping (zoom.AccountStore).
type ZoomAccounts interface {
	OrgForAccount(ctx context.Context, accountID string) (uuid.UUID, error)
	AccountForOrg(ctx context.Context, orgID uuid.UUID) (string, error)
	SetAccount(ctx context.Context, orgID uuid.UUID, accountID string, by uuid.UUID) error
}

func NewZoomWebhookHandler(cfg config.ZoomConfig, meetingSvc *meetings.Service) *ZoomWebhookHandler {
	h := &ZoomWebhookHandler{cfg: cfg, meetingSvc: meetingSvc}
	h.ingest = h.ingestRecording
	return h
}

// SetAccounts wires the Zoom account → workspace mapping. Without it the
// webhook is inert (there is nowhere to route a recording).
func (h *ZoomWebhookHandler) SetAccounts(a ZoomAccounts) { h.accounts = a }

// SetRecordingIngester replaces the download+minutes step (tests).
func (h *ZoomWebhookHandler) SetRecordingIngester(fn func(ctx context.Context, orgID uuid.UUID, p zoom.RecordingCompletedPayload, downloadToken string)) {
	h.ingest = fn
}

// configured reports whether every credential this handler needs is set.
func (h *ZoomWebhookHandler) configured() bool {
	return h.cfg.AccountID != "" && h.cfg.ClientID != "" && h.cfg.ClientSecret != "" &&
		h.cfg.WebhookSecret != "" && h.accounts != nil
}

// Status handles GET /api/v1/meetings/zoom-status — whether Zoom Cloud
// Recording sync is live for the CALLER's workspace (a Zoom account is linked
// to it), without exposing any credential value.
func (h *ZoomWebhookHandler) Status(w http.ResponseWriter, r *http.Request) {
	linkedToThisOrg := false
	if h.configured() {
		if id := identity(r); id != nil {
			if acct, err := h.accounts.AccountForOrg(r.Context(), id.OrganizationID); err == nil && acct != "" {
				linkedToThisOrg = true
			}
		}
	}
	response.JSON(w, http.StatusOK, map[string]bool{
		"configured":         h.configured(),
		"linked_to_this_org": linkedToThisOrg,
	}, nil)
}

// GetAccount handles GET /api/v1/settings/zoom — the workspace's linked Zoom
// account id (admins; settings:read).
func (h *ZoomWebhookHandler) GetAccount(w http.ResponseWriter, r *http.Request) {
	id := identity(r)
	if id == nil {
		response.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "Missing tenant identity", nil)
		return
	}
	acct := ""
	if h.accounts != nil {
		var err error
		if acct, err = h.accounts.AccountForOrg(r.Context(), id.OrganizationID); err != nil {
			response.Error(w, http.StatusInternalServerError, "INTERNAL_ERROR", "could not load the Zoom account", nil)
			return
		}
	}
	response.JSON(w, http.StatusOK, map[string]any{
		"account_id": acct,
		"configured": h.configured(),
	}, nil)
}

// SetAccount handles PUT /api/v1/settings/zoom {account_id} — links (or, with
// an empty id, unlinks) the workspace's Zoom account (admins; settings:write).
func (h *ZoomWebhookHandler) SetAccount(w http.ResponseWriter, r *http.Request) {
	id := identity(r)
	if id == nil {
		response.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "Missing tenant identity", nil)
		return
	}
	if h.accounts == nil {
		response.Error(w, http.StatusServiceUnavailable, "ZOOM_NOT_CONFIGURED", "Zoom integration is not configured on this deployment", nil)
		return
	}
	var req struct {
		AccountID string `json:"account_id"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 4<<10)).Decode(&req); err != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_BODY", "unable to parse request JSON", nil)
		return
	}
	err := h.accounts.SetAccount(r.Context(), id.OrganizationID, req.AccountID, id.UserID)
	switch {
	case errors.Is(err, zoom.ErrInvalidAccountID):
		response.Error(w, http.StatusBadRequest, "INVALID_ACCOUNT_ID", err.Error(), nil)
		return
	case errors.Is(err, zoom.ErrAccountTaken):
		response.Error(w, http.StatusConflict, "ZOOM_ACCOUNT_TAKEN", err.Error(), nil)
		return
	case err != nil:
		response.Error(w, http.StatusInternalServerError, "INTERNAL_ERROR", "could not save the Zoom account", nil)
		return
	}
	acct, _ := h.accounts.AccountForOrg(r.Context(), id.OrganizationID)
	response.JSON(w, http.StatusOK, map[string]any{"account_id": acct, "configured": h.configured()}, nil)
}

// Webhook handles every Zoom webhook delivery on one endpoint, matching
// Zoom's own dispatch model (one URL, an "event" field selects the payload
// shape).
func (h *ZoomWebhookHandler) Webhook(w http.ResponseWriter, r *http.Request) {
	if !h.configured() {
		response.Error(w, http.StatusServiceUnavailable, "ZOOM_NOT_CONFIGURED", "Zoom integration is not configured on this deployment", nil)
		return
	}

	body, err := io.ReadAll(io.LimitReader(r.Body, 10<<20))
	if err != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_BODY", "could not read request body", nil)
		return
	}

	var env zoom.Envelope
	if err := json.Unmarshal(body, &env); err != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_PAYLOAD", "invalid webhook payload", nil)
		return
	}

	// The validation handshake carries no signature — it's how Zoom asks
	// "do you hold the secret token I was given", so verifying a signature
	// here would be circular.
	if env.Event == "endpoint.url_validation" {
		var p zoom.URLValidationPayload
		if err := json.Unmarshal(env.Payload, &p); err != nil {
			response.Error(w, http.StatusBadRequest, "INVALID_PAYLOAD", "invalid validation payload", nil)
			return
		}
		response.JSON(w, http.StatusOK, map[string]string{
			"plainToken":     p.PlainToken,
			"encryptedToken": zoom.EncryptToken(h.cfg.WebhookSecret, p.PlainToken),
		}, nil)
		return
	}

	if !zoom.VerifySignature(h.cfg.WebhookSecret, r.Header.Get("x-zm-request-timestamp"), string(body), r.Header.Get("x-zm-signature")) {
		response.Error(w, http.StatusUnauthorized, "INVALID_SIGNATURE", "signature verification failed", nil)
		return
	}

	if env.Event == "recording.completed" {
		var p zoom.RecordingCompletedPayload
		if err := json.Unmarshal(env.Payload, &p); err != nil {
			response.Error(w, http.StatusBadRequest, "INVALID_PAYLOAD", "invalid recording payload", nil)
			return
		}
		if p.AccountID == "" {
			response.Error(w, http.StatusBadRequest, "INVALID_PAYLOAD", "recording payload carries no account_id", nil)
			return
		}
		// Route by the delivering Zoom account. No mapping, no ingest: a
		// recording is never filed into a workspace that didn't link it.
		orgID, err := h.accounts.OrgForAccount(r.Context(), p.AccountID)
		if errors.Is(err, zoom.ErrAccountNotLinked) {
			slog.Warn("zoom recording from an unlinked account rejected", "zoom_account_id", p.AccountID, "meeting_uuid", p.Object.UUID)
			response.Error(w, http.StatusNotFound, "ZOOM_ACCOUNT_NOT_LINKED", "this Zoom account is not linked to a Breno workspace", nil)
			return
		}
		if err != nil {
			response.Error(w, http.StatusInternalServerError, "INTERNAL_ERROR", "could not resolve the Zoom account", nil)
			return
		}
		// Zoom expects a fast 200; the download + transcription + minutes
		// extraction run after we've already acknowledged receipt, same as
		// any webhook that can't finish its work within the caller's timeout.
		go h.ingest(context.Background(), orgID, p, env.DownloadToken) // #nosec G118 -- detached background work intentionally outlives the request
	}

	w.WriteHeader(http.StatusOK)
}

func (h *ZoomWebhookHandler) ingestRecording(ctx context.Context, orgID uuid.UUID, p zoom.RecordingCompletedPayload, downloadToken string) {
	file := zoom.BestRecordingFile(p.Object.RecordingFiles)
	if file == nil {
		slog.Warn("zoom recording.completed carried no usable audio/video file", "meeting_uuid", p.Object.UUID)
		return
	}

	// Prefer the per-delivery download token: it works for any linked
	// account. The app's own S2S OAuth token only covers the account the app
	// is registered on.
	client := zoom.NewClient(h.cfg.AccountID, h.cfg.ClientID, h.cfg.ClientSecret)
	token := downloadToken
	if token == "" {
		var err error
		token, err = client.AccessToken(ctx)
		if err != nil {
			slog.Error("zoom oauth token fetch failed", "error", err)
			return
		}
	}

	body, err := client.DownloadRecording(ctx, file.DownloadURL, token)
	if err != nil {
		slog.Error("zoom recording download failed", "error", err)
		return
	}
	defer body.Close()

	tmp, err := os.CreateTemp("", "zoom-recording-*."+file.FileExtension)
	if err != nil {
		slog.Error("zoom recording temp file failed", "error", err)
		return
	}
	defer os.Remove(tmp.Name())
	if _, err := io.Copy(tmp, body); err != nil {
		tmp.Close() // #nosec G104 -- best-effort cleanup; the primary error is returned
		slog.Error("zoom recording write failed", "error", err)
		return
	}
	tmp.Close() // #nosec G104 -- best-effort cleanup; the primary error is returned

	title := p.Object.Topic
	if title == "" {
		title = "Zoom meeting"
	}
	// uuid.Nil for created_by: this meeting has no human actor on our side,
	// it arrived from an automated webhook.
	if _, err := h.meetingSvc.CreateFromAudio(ctx, orgID, uuid.Nil, title, tmp.Name()); err != nil {
		slog.Error("zoom recording minutes creation failed", "error", err)
	}
}
