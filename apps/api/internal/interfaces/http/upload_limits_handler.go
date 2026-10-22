package http

import (
	"net/http"
	"time"

	"company-brain/api/internal/application/validators"
	"company-brain/api/internal/security"
	"company-brain/api/internal/shared/response"
	"company-brain/api/internal/shared/types"
)

// UploadLimitsHandler answers GET /documents/upload/limits: the per-file
// size limit and accepted formats, so the web shows the real limits next to
// the upload button instead of hard-coding them. Formats that depend on a
// provider (audio → transcription, images and scanned PDFs → vision) report
// whether that provider is configured on this server.
type UploadLimitsHandler struct {
	transcription bool
	vision        bool
	tokens        UploadTokenIssuer
}

// UploadTokenIssuer mints the short-lived token a browser uses to send a file
// straight to the API. Satisfied by *security.JWTProvider.
type UploadTokenIssuer interface {
	GenerateToken(claims security.JWTClaims) (string, error)
}

// SetTokenIssuer enables POST /documents/upload/token. Without it the endpoint
// answers 503 and the web falls back to uploading through its own server.
func (h *UploadLimitsHandler) SetTokenIssuer(i UploadTokenIssuer) { h.tokens = i }

// Token answers POST /documents/upload/token. The frontend host (Vercel) cannot
// carry a request body over about 4.5 MB, so large files go from the browser
// to the API directly. The browser's session cookie is not readable by script,
// so this call, made through the web server with the cookie, hands back a
// token that is good for ten minutes and for uploading only. It carries the
// caller's session, so signing out or removing the member ends it at once.
func (h *UploadLimitsHandler) Token(w http.ResponseWriter, r *http.Request) {
	if h.tokens == nil {
		response.Error(w, http.StatusServiceUnavailable, "UPLOAD_TOKEN_UNAVAILABLE", "Direct upload is not available on this server", nil)
		return
	}
	rc := types.FromContext(r.Context())
	if rc == nil || rc.Identity == nil {
		response.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "User identity unauthenticated", nil)
		return
	}
	id := rc.Identity
	expires := time.Now().Add(security.UploadTokenTTL)
	tok, err := h.tokens.GenerateToken(security.JWTClaims{
		UserID:         id.UserID,
		OrganizationID: id.OrganizationID,
		SessionID:      id.SessionID,
		Scope:          security.ScopeUpload,
		ExpiresAt:      expires.Unix(),
	})
	if err != nil {
		response.Error(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Couldn't prepare the upload", nil)
		return
	}
	response.JSON(w, http.StatusOK, map[string]any{
		"token":      tok,
		"expires_at": expires.UTC().Format(time.RFC3339),
	}, nil)
}

func NewUploadLimitsHandler(transcriptionConfigured, visionConfigured bool) *UploadLimitsHandler {
	return &UploadLimitsHandler{transcription: transcriptionConfigured, vision: visionConfigured}
}

type uploadFormat struct {
	validators.Format
	Available bool `json:"available"`
}

func (h *UploadLimitsHandler) Get(w http.ResponseWriter, r *http.Request) {
	formats := make([]uploadFormat, 0, len(validators.SupportedFormats))
	for _, f := range validators.SupportedFormats {
		ok := true
		switch f.Requires {
		case "transcription":
			ok = h.transcription
		case "vision":
			ok = h.vision
		}
		formats = append(formats, uploadFormat{Format: f, Available: ok})
	}
	response.JSON(w, http.StatusOK, map[string]any{
		"max_file_bytes": validators.MaxFileSizeBytes,
		"max_file_mb":    validators.MaxFileSizeBytes >> 20,
		"extensions":     validators.SupportedExtensions(),
		"formats":        formats,
		"capabilities": map[string]bool{
			"audio_transcription": h.transcription,
			"image_reading":       h.vision,
			"scanned_pdf_ocr":     h.vision,
		},
	}, nil)
}

// uploadReadWindow replaces the server's 15 s ReadTimeout for a file upload:
// 25 MB needs ~15 s at 13 Mbit/s, so slower connections would be cut off
// mid-body.
const uploadReadWindow = 3 * time.Minute

// extendUploadReadDeadline lets one upload request take longer to arrive
// than the server-wide read timeout. Best-effort: a ResponseWriter that
// can't set deadlines (a test recorder) keeps the default.
func extendUploadReadDeadline(w http.ResponseWriter) {
	_ = http.NewResponseController(w).SetReadDeadline(time.Now().Add(uploadReadWindow))
}
