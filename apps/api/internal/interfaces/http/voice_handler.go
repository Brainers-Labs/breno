package http

import (
	"context"
	"io"
	"log/slog"
	"math"
	"net/http"
	"os"

	aiProviders "company-brain/api/internal/ai/providers"
	"company-brain/api/internal/shared/response"

	"github.com/google/uuid"
)

// maxVoiceNoteBytes bounds a push-to-talk upload (a few minutes of speech).
const maxVoiceNoteBytes = 25 << 20

// voiceTranscriptionCoinsPerMinute is ADR-014's rate ("per minute at cost ×
// margin"); provisional like the rest of the rate card until tuned with
// real cost data.
const voiceTranscriptionCoinsPerMinute = 1

// VoiceBilling charges the coin wallet for transcription (ADR-014). Narrow
// interface (satisfied structurally by *billing.Service) so this package
// takes no dependency on billing.
type VoiceBilling interface {
	Balance(ctx context.Context, orgID uuid.UUID) (int64, error)
	Debit(ctx context.Context, orgID uuid.UUID, coins int64, idempotencyKey, reason string) error
}

// VoiceHandler turns a recorded voice note into text for the mobile apps'
// push-to-talk loop: record → transcribe here → the app then asks, remembers
// or captures with the text. It never invents a transcript: without a
// configured transcriber it answers 503.
type VoiceHandler struct {
	transcriber aiProviders.Transcriber
	billing     VoiceBilling
}

func NewVoiceHandler(t aiProviders.Transcriber) *VoiceHandler {
	return &VoiceHandler{transcriber: t}
}

// SetBilling enables coin charging for transcription — safe to never call
// (billing stays off, same as every other optional integration).
func (h *VoiceHandler) SetBilling(b VoiceBilling) { h.billing = b }

// Transcribe handles POST /voice/transcribe (multipart, field "file").
func (h *VoiceHandler) Transcribe(w http.ResponseWriter, r *http.Request) {
	id := identity(r)
	if id == nil {
		response.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "authenticated user required", nil)
		return
	}
	if h.transcriber == nil || !h.transcriber.SupportsLocalFile() {
		response.Error(w, http.StatusServiceUnavailable, "TRANSCRIPTION_UNAVAILABLE", "voice transcription is not configured on this server", nil)
		return
	}
	// Refuse before spending real transcription cost on a wallet that can't
	// even cover the minimum charge — the actual (duration-based) charge is
	// still applied after success below, since the exact price isn't known
	// until then.
	if h.billing != nil {
		if bal, err := h.billing.Balance(r.Context(), id.OrganizationID); err == nil && bal < voiceTranscriptionCoinsPerMinute {
			response.Error(w, http.StatusPaymentRequired, "INSUFFICIENT_COINS", "this workspace is out of coins — buy more to keep using voice transcription", nil)
			return
		}
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxVoiceNoteBytes)
	if err := r.ParseMultipartForm(maxVoiceNoteBytes); err != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_FORM", "expected a multipart upload of at most 25 MiB", nil)
		return
	}
	file, header, err := r.FormFile("file")
	if err != nil {
		response.Error(w, http.StatusBadRequest, "MISSING_FILE", "missing 'file' field", nil)
		return
	}
	defer file.Close()

	// The transcriber reads from a path, so spill the upload to a temp file.
	tmp, err := os.CreateTemp("", "voice-*"+filepathExt(header.Filename))
	if err != nil {
		response.Error(w, http.StatusInternalServerError, "INTERNAL_ERROR", "could not buffer audio", nil)
		return
	}
	defer os.Remove(tmp.Name())
	if _, err := io.Copy(tmp, file); err != nil {
		tmp.Close() // #nosec G104 -- best-effort cleanup; the primary error is returned
		response.Error(w, http.StatusInternalServerError, "INTERNAL_ERROR", "could not read audio", nil)
		return
	}
	tmp.Close() // #nosec G104 -- best-effort cleanup; the primary error is returned

	out, err := h.transcriber.Transcribe(r.Context(), aiProviders.TranscribeRequest{FilePath: tmp.Name()})
	if err != nil {
		response.Error(w, http.StatusBadGateway, "TRANSCRIPTION_FAILED", "the transcription provider could not process this recording", nil)
		return
	}
	// Charge after success, best-effort — a failed transcription above was
	// never charged, matching "a failed operation is not charged" (ADR-014).
	// No persisted transcription record exists to key off (the text goes
	// straight back to the client, nothing is stored server-side), so unlike
	// every other billed operation in this codebase this charge has no real
	// idempotency key — a client-side retry after a lost response can
	// double-charge. Acceptable for now (single-minute charges, not worth a
	// client-supplied idempotency token protocol for); revisit if this
	// becomes a real support cost.
	if h.billing != nil {
		minutes := int64(math.Ceil(float64(out.DurationSeconds) / 60))
		if minutes < 1 {
			minutes = 1
		}
		if err := h.billing.Debit(r.Context(), id.OrganizationID, minutes*voiceTranscriptionCoinsPerMinute, "voice_"+uuid.New().String(), "voice transcription"); err != nil {
			slog.Warn("voice: failed to charge for a transcription", "org_id", id.OrganizationID, "error", err)
		}
	}
	response.JSON(w, http.StatusOK, map[string]any{
		"text":             out.Text,
		"duration_seconds": out.DurationSeconds,
	}, nil)
}
