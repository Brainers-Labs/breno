package http

import (
	"errors"
	"net/http"

	"company-brain/api/internal/infrastructure/extractor"
	"company-brain/api/internal/shared/response"
)

// maxPhotoBytes bounds a captured photo upload (a phone camera JPEG/HEIC
// converted client-side is typically a few MB; this leaves headroom).
const maxPhotoBytes = 15 << 20

// PhotoHandler turns a captured photo into text for the mobile apps' quick
// capture loop, the same shape as VoiceHandler: photo → describe here → the
// app shows the extracted text for the person to review, edit and choose
// private or shared, exactly like a voice note. It never presents a
// placeholder as if it were the photo's content: without a configured
// vision provider (or if the call fails) it answers with an error, same as
// the extractor's own ErrVisionUnavailable would suggest, rather than the
// labeled-placeholder text the extractor's document-ingestion path accepts.
type PhotoHandler struct {
	vision *extractor.ImageVisionExtractor
}

func NewPhotoHandler(vision *extractor.ImageVisionExtractor) *PhotoHandler {
	return &PhotoHandler{vision: vision}
}

// Describe handles POST /photo/describe (multipart, field "file").
func (h *PhotoHandler) Describe(w http.ResponseWriter, r *http.Request) {
	if identity(r) == nil {
		response.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "authenticated user required", nil)
		return
	}
	if h.vision == nil {
		response.Error(w, http.StatusServiceUnavailable, "VISION_UNAVAILABLE", "photo capture is not configured on this server", nil)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxPhotoBytes)
	if err := r.ParseMultipartForm(maxPhotoBytes); err != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_FORM", "expected a multipart upload of at most 15 MiB", nil)
		return
	}
	file, header, err := r.FormFile("file")
	if err != nil {
		response.Error(w, http.StatusBadRequest, "MISSING_FILE", "missing 'file' field", nil)
		return
	}
	defer file.Close()

	mime := header.Header.Get("Content-Type")
	if !h.vision.Supports(mime) {
		response.Error(w, http.StatusBadRequest, "UNSUPPORTED_IMAGE", "only PNG, JPEG and WEBP photos are supported", nil)
		return
	}

	text, err := h.vision.ExtractText(r.Context(), file)
	switch {
	case errors.Is(err, extractor.ErrVisionUnavailable):
		// Covers both "nothing configured" and "configured but the call
		// failed": either way, never present a placeholder as the photo's
		// content, and this is the server's problem, not the upload's.
		response.Error(w, http.StatusServiceUnavailable, "VISION_UNAVAILABLE", "photo capture isn't available right now", nil)
		return
	case err != nil:
		// The only other failure ExtractText reports is a bad upload
		// (unreadable stream, empty image) — that's the client's problem.
		response.Error(w, http.StatusBadRequest, "INVALID_IMAGE", "could not read that photo", nil)
		return
	}
	response.JSON(w, http.StatusOK, map[string]any{"text": text}, nil)
}
