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
	URL   string   `json:"url"`
	Depth string   `json:"depth"` // "concise" | "detailed" | "full-notes"
	Tags  []string `json:"tags,omitempty"`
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

	doc, job, err := h.captureSvc.QueueCapture(ctx, orgID, req.URL, req.Depth, req.Tags)
	if err != nil {
		switch {
		case errors.Is(err, services.ErrUploadLimitReached):
			response.Error(w, http.StatusTooManyRequests, "PLAN_LIMIT", planLimitMessage, nil)
		case errors.Is(err, services.ErrSpotifyUnresolved),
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

// planLimitMessage is the user-facing copy for a reached plan cap. It lives in
// the interface layer, so the service can return a code and stay free of UI
// wording, and both the single and bulk paths say the same thing.
const planLimitMessage = "You have reached the monthly upload limit on the Solo plan. Move to the Team plan for unlimited uploads."

type BulkCaptureRequest struct {
	URLs  []string `json:"urls"`
	Depth string   `json:"depth"`
}

// CaptureBulk queues a batch of URLs — a bookmarks import — in one request.
//
// Per-URL failures are reported in the results rather than failing the batch:
// hitting the plan cap half way through a 200-bookmark file is a normal
// outcome, and the caller needs to see exactly which links were saved.
func (h *CaptureHandler) CaptureBulk(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()

	var req BulkCaptureRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_BODY", "unable to parse request JSON", nil)
		return
	}
	if len(req.URLs) == 0 {
		response.Error(w, http.StatusBadRequest, "MISSING_URLS", "the 'urls' parameter must contain at least one URL", nil)
		return
	}
	if req.Depth == "" {
		req.Depth = "detailed"
	}

	orgID, ok := orgFromRequest(r)
	if !ok {
		response.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "missing tenant identity", nil)
		return
	}

	results, err := h.captureSvc.QueueCaptureBulk(ctx, orgID, req.URLs, req.Depth)
	if err != nil {
		response.Error(w, http.StatusBadRequest, "BULK_CAPTURE_FAILED", err.Error(), nil)
		return
	}

	queued := 0
	for i := range results {
		if results[i].Status == "queued" {
			queued++
			continue
		}
		// Replace the internal error text with the copy a person should read.
		if results[i].Code == "PLAN_LIMIT" {
			results[i].Error = planLimitMessage
		}
	}

	response.JSON(w, http.StatusAccepted, map[string]interface{}{
		"queued":   queued,
		"rejected": len(results) - queued,
		"results":  results,
	}, nil)
}
