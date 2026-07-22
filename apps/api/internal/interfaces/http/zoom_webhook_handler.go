package http

import (
	"context"
	"encoding/json"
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
// signature, and on recording.completed downloads the recording and feeds it
// into the same meeting-minutes pipeline manual audio uploads use (F2/F4).
//
// Inert until config.ZoomConfig is fully set (ZOOM_ACCOUNT_ID/CLIENT_ID/
// CLIENT_SECRET/WEBHOOK_SECRET/MEETING_ORG_ID) — same unset-credential
// contract as the S3 storage driver and Sentry. This cannot be verified
// against live Zoom traffic without a registered Zoom Marketplace app; see
// zoom_webhook_handler_test.go for the parts that don't need one (signature
// verification, payload parsing).
type ZoomWebhookHandler struct {
	cfg        config.ZoomConfig
	meetingSvc *meetings.Service
}

func NewZoomWebhookHandler(cfg config.ZoomConfig, meetingSvc *meetings.Service) *ZoomWebhookHandler {
	return &ZoomWebhookHandler{cfg: cfg, meetingSvc: meetingSvc}
}

// configured reports whether every credential this handler needs is set.
func (h *ZoomWebhookHandler) configured() bool {
	return h.cfg.AccountID != "" && h.cfg.ClientID != "" && h.cfg.ClientSecret != "" &&
		h.cfg.WebhookSecret != "" && h.cfg.MeetingOrgID != ""
}

// Status handles GET /api/v1/meetings/zoom-status — lets the Meetings page
// show whether Zoom Cloud Recording sync is live, without exposing any
// credential value. MeetingOrgID is a single hardcoded org (see config.go),
// so this also reports whether recordings route to the CALLER's org
// specifically, not merely whether Zoom is configured for someone.
func (h *ZoomWebhookHandler) Status(w http.ResponseWriter, r *http.Request) {
	linkedToThisOrg := false
	if h.configured() {
		if orgID, err := uuid.Parse(h.cfg.MeetingOrgID); err == nil {
			if id := identity(r); id != nil {
				linkedToThisOrg = orgID == id.OrganizationID
			}
		}
	}
	response.JSON(w, http.StatusOK, map[string]bool{
		"configured":         h.configured(),
		"linked_to_this_org": linkedToThisOrg,
	}, nil)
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
		// Zoom expects a fast 200; the download + transcription + minutes
		// extraction run after we've already acknowledged receipt, same as
		// any webhook that can't finish its work within the caller's timeout.
		go h.ingestRecording(context.Background(), p)
	}

	w.WriteHeader(http.StatusOK)
}

func (h *ZoomWebhookHandler) ingestRecording(ctx context.Context, p zoom.RecordingCompletedPayload) {
	file := zoom.BestRecordingFile(p.Object.RecordingFiles)
	if file == nil {
		slog.Warn("zoom recording.completed carried no usable audio/video file", "meeting_uuid", p.Object.UUID)
		return
	}

	client := zoom.NewClient(h.cfg.AccountID, h.cfg.ClientID, h.cfg.ClientSecret)
	token, err := client.AccessToken(ctx)
	if err != nil {
		slog.Error("zoom oauth token fetch failed", "error", err)
		return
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
		tmp.Close()
		slog.Error("zoom recording write failed", "error", err)
		return
	}
	tmp.Close()

	orgID, err := uuid.Parse(h.cfg.MeetingOrgID)
	if err != nil {
		slog.Error("ZOOM_MEETING_ORG_ID is not a valid uuid", "error", err)
		return
	}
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
