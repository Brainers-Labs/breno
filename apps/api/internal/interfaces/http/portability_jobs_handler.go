package http

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"

	"company-brain/api/internal/application/portability"
	"company-brain/api/internal/governance/access"
	"company-brain/api/internal/shared/response"
	"company-brain/api/internal/shared/types"
	"github.com/go-chi/chi/v5"
)

// Asynchronous export jobs (Phase 7A). A job is created here, produced by a
// worker, and downloaded from /download when it is ready — the caller polls
// GET /exports/{id} in between.
//
// Every handler resolves the caller through the request identity and hands it
// to the service as an access.Caller, so the archive is always filtered by
// the same read rule as the rest of the product. Nothing here decides what a
// caller may see.

type createExportRequest struct {
	Scope string `json:"scope"`
}

// CreateExport starts a `personal` or `workspace` export.
func (h *PortabilityHandler) CreateExport(w http.ResponseWriter, r *http.Request) {
	id := identity(r)
	if id == nil {
		response.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "authenticated user required", nil)
		return
	}
	var req createExportRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.Scope == "" {
		req.Scope = portability.ScopePersonal
	}
	h.createExport(w, r, id, portability.ExportOptions{Scope: req.Scope})
}

// DataExport is "Download my data": everything a personal export holds, plus
// the caller's own account data. Deliberately member-callable — asking for a
// copy of your own data is not an administrative act, and it must not require
// an admin to do it for you.
func (h *PortabilityHandler) DataExport(w http.ResponseWriter, r *http.Request) {
	id := identity(r)
	if id == nil {
		response.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "authenticated user required", nil)
		return
	}
	h.createExport(w, r, id, portability.ExportOptions{Scope: portability.ScopePersonal, IncludeAccount: true})
}

// createExport is the shared body of the two create endpoints. Both are the
// same request with a different scope; only the option differs.
func (h *PortabilityHandler) createExport(w http.ResponseWriter, r *http.Request, id *types.Identity, opts portability.ExportOptions) {
	job, err := h.svc.EnqueueExport(r.Context(), access.CallerFromIdentity(id), opts)
	switch {
	case errors.Is(err, portability.ErrNotWorkspaceManager):
		response.Error(w, http.StatusForbidden, "FORBIDDEN", "only workspace admins can export the whole workspace", nil)
		return
	case errors.Is(err, portability.ErrTooManyExports):
		response.Error(w, http.StatusTooManyRequests, "TOO_MANY_EXPORTS", err.Error(), nil)
		return
	case err != nil:
		response.Error(w, http.StatusBadRequest, "EXPORT_FAILED", err.Error(), nil)
		return
	}
	response.JSON(w, http.StatusAccepted, job, nil)
}

// ListExports returns the caller's jobs. `?scope=workspace` additionally
// returns other members' workspace exports, for a workspace manager.
func (h *PortabilityHandler) ListExports(w http.ResponseWriter, r *http.Request) {
	id := identity(r)
	if id == nil {
		response.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "authenticated user required", nil)
		return
	}
	all := r.URL.Query().Get("scope") == portability.ScopeWorkspace
	jobs, err := h.svc.ListExports(r.Context(), access.CallerFromIdentity(id), all)
	if err != nil {
		if errors.Is(err, portability.ErrNotWorkspaceManager) {
			response.Error(w, http.StatusForbidden, "FORBIDDEN", err.Error(), nil)
			return
		}
		response.Error(w, http.StatusInternalServerError, "LIST_FAILED", "could not list exports", nil)
		return
	}
	if jobs == nil {
		jobs = []*portability.ExportJob{}
	}
	response.JSON(w, http.StatusOK, map[string]any{"exports": jobs}, nil)
}

// GetExport returns one job's status and progress.
func (h *PortabilityHandler) GetExport(w http.ResponseWriter, r *http.Request) {
	id := identity(r)
	if id == nil {
		response.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "authenticated user required", nil)
		return
	}
	job, err := h.svc.GetExport(r.Context(), access.CallerFromIdentity(id), chi.URLParam(r, "id"))
	if err != nil {
		// A job that is not the caller's is reported as absent, never as
		// forbidden — otherwise the endpoint would confirm that an id exists.
		response.Error(w, http.StatusNotFound, "NOT_FOUND", "export not found", nil)
		return
	}
	response.JSON(w, http.StatusOK, job, nil)
}

// DownloadExport streams the finished archive.
func (h *PortabilityHandler) DownloadExport(w http.ResponseWriter, r *http.Request) {
	id := identity(r)
	if id == nil {
		response.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "authenticated user required", nil)
		return
	}
	rc, job, err := h.svc.OpenExportArchive(r.Context(), access.CallerFromIdentity(id), chi.URLParam(r, "id"))
	if err != nil {
		if errors.Is(err, portability.ErrExportNotReady) {
			response.Error(w, http.StatusConflict, "NOT_READY", "this export is not ready to download", nil)
			return
		}
		response.Error(w, http.StatusNotFound, "NOT_FOUND", "export not found", nil)
		return
	}
	defer rc.Close()

	// A GET is invisible to the group's AuditMiddleware, and this is the moment
	// a copy of the workspace leaves. Recorded before the body is streamed, so
	// a client that disconnects mid-download is still on the record.
	if h.audit != nil {
		h.audit.Log(r.Context(), "export:download", "export", job.ID, nil, map[string]any{
			"scope": job.Scope, "items": job.ItemCount, "bytes": job.Bytes,
		}, "success", 0, r)
	}

	w.Header().Set("Content-Type", "application/zip")
	w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=%q", exportFilename(job)))
	if job.Bytes > 0 {
		w.Header().Set("Content-Length", strconv.FormatInt(job.Bytes, 10))
	}
	// The digest the caller can check the download against; the manifest's own
	// checksums.sha256 verifies the contents inside it.
	if job.SHA256 != "" {
		w.Header().Set("X-Export-SHA256", job.SHA256)
	}
	if _, err := io.Copy(w, rc); err != nil {
		// Headers are already sent; there is no way to turn this into an
		// error response, and the truncated body is what the digest catches.
		return
	}
}

// DeleteExport cancels a running job or discards a finished archive.
func (h *PortabilityHandler) DeleteExport(w http.ResponseWriter, r *http.Request) {
	id := identity(r)
	if id == nil {
		response.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "authenticated user required", nil)
		return
	}
	if err := h.svc.CancelExport(r.Context(), access.CallerFromIdentity(id), chi.URLParam(r, "id")); err != nil {
		response.Error(w, http.StatusNotFound, "NOT_FOUND", "export not found", nil)
		return
	}
	response.JSON(w, http.StatusOK, map[string]string{"status": "cancelled"}, nil)
}

// exportFilename names the download after the workspace and the job, matching
// the archive naming in docs/api/export-format.md.
func exportFilename(job *portability.ExportJob) string {
	return fmt.Sprintf("breno-export-%s-%s.zip", job.Scope, job.CreatedAt.UTC().Format("20060102-1504"))
}
