package http

import (
	"bytes"
	"company-brain/api/internal/application/docattr"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"company-brain/api/internal/application/sources"
	"company-brain/api/internal/application/validators"
	memoryDom "company-brain/api/internal/intelligence/memory/domain"
	"company-brain/api/internal/shared/response"
	"github.com/google/uuid"
)

// SetVisionConfigured tells the screenshot capture whether a vision/OCR
// provider is configured. Without one a screenshot is refused (503) rather
// than saved as an item with no readable text.
func (h *BrowsingHandler) SetVisionConfigured(ok bool) { h.visionReady = ok }

// maxScreenshotBytes bounds one screenshot upload: the general per-file
// upload limit (a 4K viewport PNG is a few MB).
const maxScreenshotBytes = validators.MaxFileSizeBytes

// captureScreenshot saves a screenshot of the visible tab through the same
// ingestion path as an uploaded image (vision reads its text). The token's
// org owns the item; the token's user is recorded in personal memory, as
// for snippets.
func (h *BrowsingHandler) captureScreenshot(w http.ResponseWriter, r *http.Request, ident BrowsingIdentity) {
	ctx := r.Context()
	if h.ingestionSvc == nil {
		response.Error(w, http.StatusServiceUnavailable, "CAPTURE_UNAVAILABLE", "capture service not configured", nil)
		return
	}
	if !h.visionReady {
		response.Error(w, http.StatusServiceUnavailable, "VISION_UNAVAILABLE", "reading screenshots isn't configured on this server, so the screenshot wasn't saved", nil)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxScreenshotBytes+(1<<20))
	if err := r.ParseMultipartForm(8 << 20); err != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_FORM", fmt.Sprintf("expected a multipart upload of at most %d MB", maxScreenshotBytes>>20), nil)
		return
	}
	file, _, err := r.FormFile("file")
	if err != nil {
		response.Error(w, http.StatusBadRequest, "MISSING_FILE", "missing 'file' field", nil)
		return
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, maxScreenshotBytes+1))
	if err != nil || len(data) == 0 {
		response.Error(w, http.StatusBadRequest, "INVALID_IMAGE", "could not read the screenshot", nil)
		return
	}
	if len(data) > maxScreenshotBytes {
		response.Error(w, http.StatusRequestEntityTooLarge, "TOO_LARGE", fmt.Sprintf("the screenshot is larger than %d MB", maxScreenshotBytes>>20), nil)
		return
	}
	head := data
	if len(head) > 512 {
		head = head[:512]
	}
	detected, _ := validators.DetectMIME(head, "screenshot.png")
	if detected != validators.MIMEPNG && detected != validators.MIMEJPEG && detected != validators.MIMEWEBP {
		response.Error(w, http.StatusBadRequest, "UNSUPPORTED_IMAGE", "only PNG, JPEG and WEBP screenshots are supported", nil)
		return
	}

	pageURL := strings.TrimSpace(r.FormValue("url"))
	title := strings.TrimSpace(r.FormValue("title"))
	filename := "screenshot-" + time.Now().UTC().Format("2006-01-02-150405") + validators.ExtensionForMIME(detected)
	src := sources.NewUploadSource(ident.OrgID, filename, detected, int64(len(data)), bytes.NewReader(data))
	res, err := h.ingestionSvc.Ingest(docattr.WithSourceType(ctx, docattr.SourcePhoto), src)
	if err != nil {
		response.Error(w, http.StatusBadRequest, "INGESTION_FAILED", err.Error(), nil)
		return
	}

	if h.memEngine != nil {
		orgUUID, _ := uuid.Parse(ident.OrgID)
		userUUID, _ := uuid.Parse(ident.UserID)
		val, _ := json.Marshal(map[string]string{"title": title, "url": pageURL, "doc_id": res.ID})
		env := memoryDom.Envelope{
			WorkspaceID: orgUUID,
			OwnerID:     &userUUID,
			Scope:       memoryDom.ScopePrivate,
			Category:    memoryDom.CategoryWhatIKnow,
			Sensitivity: "internal",
		}
		prov := memoryDom.Provenance{CreatedBy: userUUID, DocumentID: res.ID, Reason: "browser_screenshot_capture"}
		_ = h.memEngine.ObserveWithEnvelope(ctx, orgUUID, memoryDom.LayerLongTerm, "screenshot:"+res.ID, val, prov, env)
	}

	response.JSON(w, http.StatusCreated, map[string]interface{}{
		"document_id": res.ID,
		"job_id":      res.JobID,
		"status":      res.Status,
		"duplicate":   res.Duplicate,
		"type":        "screenshot",
	}, nil)
}
