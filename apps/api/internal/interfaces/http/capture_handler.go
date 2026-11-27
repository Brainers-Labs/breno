package http

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"

	"company-brain/api/internal/application/services"
	"company-brain/api/internal/domain/entities"
	"company-brain/api/internal/shared/response"
)

// captureService is the slice of services.CaptureService the HTTP layer needs.
type captureService interface {
	QueueCaptureReportingDuplicate(ctx context.Context, orgID, targetURL, depth string, tags []string) (*entities.Document, *entities.ProcessingJob, bool, error)
	QueueCaptureBulk(ctx context.Context, orgID string, urls []string, depth string) ([]services.BulkCaptureResult, error)
}

type CaptureHandler struct {
	captureSvc captureService
	retrier    FailedCaptureRetrier
}

func NewCaptureHandler(captureSvc captureService) *CaptureHandler {
	return &CaptureHandler{captureSvc: captureSvc}
}

// FailedCaptureRetrier re-queues a document only when it failed. Satisfied
// by *services.AIPipelineService.
type FailedCaptureRetrier interface {
	RetryIfFailed(ctx context.Context, orgID, docID string) (*entities.ProcessingJob, bool, error)
}

// SetRetrier makes re-capturing a URL whose capture failed re-queue it (full
// path, re-fetch) instead of handing back the failed item.
func (h *CaptureHandler) SetRetrier(r FailedCaptureRetrier) { h.retrier = r }

// requeueIfFailed is the re-capture rule shared by every capture entry point:
// the capture service dedupes on the URL and returns the existing document;
// when that document failed, capturing it again means "try again". Returns
// the job and status to report.
func requeueIfFailed(ctx context.Context, r FailedCaptureRetrier, orgID string, doc *entities.Document, job *entities.ProcessingJob) (*entities.ProcessingJob, string) {
	status := doc.Status
	if r == nil || doc.Status != "failed" {
		return job, status
	}
	retried, ok, err := r.RetryIfFailed(ctx, orgID, doc.ID)
	if err != nil {
		slog.Warn("re-capture of a failed URL could not be re-queued", "doc_id", doc.ID, "error", err) // #nosec G706 -- structured slog args; values are not interpolated into a format string
		return job, status
	}
	if ok && retried != nil {
		return retried, "queued"
	}
	return job, status
}

type CaptureRequest struct {
	URL   string   `json:"url"`
	Depth string   `json:"depth"` // "concise" | "detailed" | "full-notes"
	Tags  []string `json:"tags,omitempty"`
	// Visibility: "workspace" (default) or "private" (only the capturer can read it).
	Visibility string `json:"visibility,omitempty"`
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

	ctx, ok = withCreateAttribution(w, r, ctx, req.Visibility, "")
	if !ok {
		return
	}

	doc, job, duplicate, err := h.captureSvc.QueueCaptureReportingDuplicate(ctx, orgID, req.URL, req.Depth, req.Tags)
	if err != nil {
		switch {
		case errors.Is(err, services.ErrUploadLimitReached):
			response.Error(w, http.StatusTooManyRequests, "PLAN_LIMIT", planLimitMessage, nil)
		case errors.Is(err, services.ErrSpotifyUnresolved),
			errors.Is(err, services.ErrTranscriptionUnavailable),
			errors.Is(err, services.ErrBlockedURL),
			errors.Is(err, services.ErrShareNotPublic),
			services.IsUnsupportedContent(err):
			// The user's link is valid, we simply cannot capture it — that is a
			// 422, not a server error, and the message explains the way round.
			response.Error(w, http.StatusUnprocessableEntity, "SOURCE_UNSUPPORTED", err.Error(), nil)
		default:
			response.Error(w, http.StatusInternalServerError, "CAPTURE_FAILED", err.Error(), nil)
		}
		return
	}

	job, status := requeueIfFailed(ctx, h.retrier, orgID, doc, job)
	jobID := ""
	if job != nil {
		jobID = job.ID
	}
	response.JSON(w, http.StatusAccepted, map[string]interface{}{
		"document_id": doc.ID,
		"job_id":      jobID,
		"status":      status,
		"duplicate":   duplicate,
	}, nil)
}

// planLimitMessage is the user-facing copy for a reached plan cap. It lives in
// the interface layer, so the service can return a code and stay free of UI
// wording, and both the single and bulk paths say the same thing.
const planLimitMessage = "You have reached the monthly upload limit on the Solo plan. Move to the Team plan for unlimited uploads."

type BulkCaptureRequest struct {
	URLs       []string `json:"urls"`
	Depth      string   `json:"depth"`
	Visibility string   `json:"visibility,omitempty"`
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

	ctx, ok = withCreateAttribution(w, r, ctx, req.Visibility, "")
	if !ok {
		return
	}

	results, err := h.captureSvc.QueueCaptureBulk(ctx, orgID, req.URLs, req.Depth)
	if err != nil {
		response.Error(w, http.StatusBadRequest, "BULK_CAPTURE_FAILED", err.Error(), nil)
		return
	}

	queued := 0
	for i := range results {
		// A URL captured before whose capture failed comes back as the
		// existing document: re-queue it, same as a single re-capture.
		if results[i].Status == "queued" && results[i].DocumentID != "" && h.retrier != nil {
			if retried, ok, err := h.retrier.RetryIfFailed(ctx, orgID, results[i].DocumentID); err == nil && ok && retried != nil {
				results[i].JobID = retried.ID
			}
		}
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
