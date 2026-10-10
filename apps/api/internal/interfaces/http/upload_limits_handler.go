package http

import (
	"net/http"
	"time"

	"company-brain/api/internal/application/validators"
	"company-brain/api/internal/shared/response"
)

// UploadLimitsHandler answers GET /documents/upload/limits: the per-file
// size limit and accepted formats, so the web shows the real limits next to
// the upload button instead of hard-coding them. Formats that depend on a
// provider (audio → transcription, images and scanned PDFs → vision) report
// whether that provider is configured on this server.
type UploadLimitsHandler struct {
	transcription bool
	vision        bool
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
