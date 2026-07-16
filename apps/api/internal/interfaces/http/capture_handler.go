package http

import (
	"encoding/json"
	"errors"
	"net/http"

	"company-brain/api/internal/application/services"
	"company-brain/api/internal/shared/response"
)

type CaptureHandler struct {
	captureSvc *services.CaptureService
}

func NewCaptureHandler(captureSvc *services.CaptureService) *CaptureHandler {
	return &CaptureHandler{captureSvc: captureSvc}
}

type CaptureRequest struct {
	URL   string `json:"url"`
	Depth string `json:"depth"` // "concise" | "detailed" | "full-notes"
}

func (h *CaptureHandler) Capture(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()

	var req CaptureRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_BODY", "unable to parse request JSON", nil)
		return
	}

	if req.URL == "" {
		response.Error(w, http.StatusBadRequest, "MISSING_URL", "the 'url' parameter is required", nil)
		return
	}

	if req.Depth == "" {
		req.Depth = "detailed" // default summary depth
	}

	orgID, ok := orgFromRequest(r)
	if !ok {
		response.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "missing tenant identity", nil)
		return
	}

	doc, job, err := h.captureSvc.QueueCapture(ctx, orgID, req.URL, req.Depth)
	if err != nil {
		switch {
		case errors.Is(err, services.ErrUploadLimitReached):
			response.Error(w, http.StatusTooManyRequests, "PLAN_LIMIT", "You have reached the upload limit for your Free plan. Please upgrade to Pro for unlimited uploads.", nil)
		case errors.Is(err, services.ErrSpotifyUnsupported),
			errors.Is(err, services.ErrTranscriptionUnavailable):
			// The user's link is valid, we simply cannot capture it — that is a
			// 422, not a server error, and the message explains the way round.
			response.Error(w, http.StatusUnprocessableEntity, "SOURCE_UNSUPPORTED", err.Error(), nil)
		default:
			response.Error(w, http.StatusInternalServerError, "CAPTURE_FAILED", err.Error(), nil)
		}
		return
	}

	response.JSON(w, http.StatusAccepted, map[string]interface{}{
		"document_id": doc.ID,
		"job_id":      job.ID,
		"status":      doc.Status,
	}, nil)
}
