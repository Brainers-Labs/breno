package http

import (
	"errors"
	"io"
	"net/http"
	"strings"

	"company-brain/api/internal/application/importer"
	"company-brain/api/internal/governance/access"
	"company-brain/api/internal/shared/response"
	"github.com/go-chi/chi/v5"
)

// Asynchronous knowledge imports (Phase 7B). This is the other half of
// /knowledge/exports: an archive produced here — or by Obsidian, or by Notion —
// is uploaded, read by a worker, and turned into knowledge.
//
// Imports need a signed-in session, unlike the export routes, which are part of
// the public token API. Bringing knowledge *in* is a write with a person's name
// on it, and a leaked personal access token should not be able to do it.
//
// Every handler resolves the caller through the request identity and hands it
// to the service as an access.Caller. Nothing here decides what may be read or
// written; the service applies the read rule and the sensitivity ladder.

// SetImports wires the import service. Called from bootstrap, for the same
// reason SetAudit is: the service needs the ingestion pipeline and the audit
// sink, both of which are built after the handlers.
func (h *PortabilityHandler) SetImports(svc *importer.Service) { h.imports = svc }

// CreateImport accepts an archive and queues the job that will read it.
//
// The upload is streamed straight from the request into object storage. A vault
// can be a gigabyte, and holding one in memory to hand it on is exactly the
// failure this job queue exists to avoid.
func (h *PortabilityHandler) CreateImport(w http.ResponseWriter, r *http.Request) {
	id := identity(r)
	if id == nil {
		response.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "authenticated user required", nil)
		return
	}
	if h.imports == nil {
		response.Error(w, http.StatusServiceUnavailable, "IMPORT_UNAVAILABLE", importer.ErrImportNotConfigured.Error(), nil)
		return
	}

	// Format and filename may be query parameters or form fields. Both are
	// accepted because a multipart body delivers its parts in order and the
	// caller's client may send the file first; a missing format is not an error
	// either way, because 'auto' is the format that reads the archive and works
	// out what it is.
	format := strings.TrimSpace(r.URL.Query().Get("format"))
	filename := strings.TrimSpace(r.URL.Query().Get("filename"))

	mr, err := r.MultipartReader()
	if err != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_REQUEST",
			"expected a multipart upload with a file part", nil)
		return
	}

	var body io.Reader
	for body == nil {
		part, err := mr.NextPart()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			response.Error(w, http.StatusBadRequest, "INVALID_REQUEST", "could not read the upload", nil)
			return
		}
		switch part.FormName() {
		case "file":
			if name := part.FileName(); name != "" && filename == "" {
				filename = strings.TrimSpace(name)
			}
			body = part
		case "format":
			if format == "" {
				format = strings.TrimSpace(readSmall(part))
			}
		case "filename":
			if filename == "" {
				filename = strings.TrimSpace(readSmall(part))
			}
		default:
			// Anything else is ignored rather than read: an unknown part is a
			// client's metadata, and the archive is the only thing wanted.
		}
	}
	if body == nil {
		response.Error(w, http.StatusBadRequest, "INVALID_REQUEST", "the upload has no file part", nil)
		return
	}
	if filename == "" {
		filename = "import.zip"
	}

	job, err := h.imports.Upload(r.Context(), access.CallerFromIdentity(id), filename, format, body)
	switch {
	case errors.Is(err, importer.ErrTooManyImports):
		response.Error(w, http.StatusTooManyRequests, "TOO_MANY_IMPORTS", err.Error(), nil)
		return
	case errors.Is(err, importer.ErrImportNotConfigured):
		response.Error(w, http.StatusServiceUnavailable, "IMPORT_UNAVAILABLE", err.Error(), nil)
		return
	case err != nil:
		response.Error(w, http.StatusBadRequest, "IMPORT_FAILED", err.Error(), nil)
		return
	}

	// An upload is a write, and a GET-only audit middleware never sees it.
	h.auditImport(r, "import:upload", job.ID, map[string]any{
		"format": job.Format, "filename": job.Filename, "bytes": job.Bytes,
	})
	response.JSON(w, http.StatusAccepted, job, nil)
}

// ListImports returns the caller's jobs. `?scope=workspace` additionally returns
// other members' imports, for a workspace manager; the service decides whether
// the caller is one.
func (h *PortabilityHandler) ListImports(w http.ResponseWriter, r *http.Request) {
	id := identity(r)
	if id == nil {
		response.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "authenticated user required", nil)
		return
	}
	if h.imports == nil {
		response.Error(w, http.StatusServiceUnavailable, "IMPORT_UNAVAILABLE", importer.ErrImportNotConfigured.Error(), nil)
		return
	}
	all := r.URL.Query().Get("scope") == "workspace"
	jobs, err := h.imports.ListJobs(r.Context(), access.CallerFromIdentity(id), all)
	if err != nil {
		if errors.Is(err, importer.ErrNotWorkspaceManager) {
			response.Error(w, http.StatusForbidden, "FORBIDDEN", err.Error(), nil)
			return
		}
		response.Error(w, http.StatusInternalServerError, "LIST_FAILED", "could not list imports", nil)
		return
	}
	if jobs == nil {
		jobs = []*importer.Job{}
	}
	response.JSON(w, http.StatusOK, map[string]any{"imports": jobs}, nil)
}

// GetImport returns one job: its status, its progress, and once it has finished,
// its report — what was created, what was updated, what was skipped as a
// duplicate, and what could not be taken whole.
func (h *PortabilityHandler) GetImport(w http.ResponseWriter, r *http.Request) {
	id := identity(r)
	if id == nil {
		response.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "authenticated user required", nil)
		return
	}
	if h.imports == nil {
		response.Error(w, http.StatusServiceUnavailable, "IMPORT_UNAVAILABLE", importer.ErrImportNotConfigured.Error(), nil)
		return
	}
	all := r.URL.Query().Get("scope") == "workspace"
	job, err := h.imports.GetJob(r.Context(), access.CallerFromIdentity(id), chi.URLParam(r, "id"), all)
	if err != nil {
		if errors.Is(err, importer.ErrNotWorkspaceManager) {
			response.Error(w, http.StatusForbidden, "FORBIDDEN", err.Error(), nil)
			return
		}
		// A job that is not the caller's is reported as absent, never as
		// forbidden — otherwise the endpoint would confirm that an id exists.
		response.Error(w, http.StatusNotFound, "NOT_FOUND", "import not found", nil)
		return
	}
	response.JSON(w, http.StatusOK, job, nil)
}

// DeleteImport cancels a running job or discards a finished one's uploaded
// archive. The row stays: it is the report.
func (h *PortabilityHandler) DeleteImport(w http.ResponseWriter, r *http.Request) {
	id := identity(r)
	if id == nil {
		response.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "authenticated user required", nil)
		return
	}
	if h.imports == nil {
		response.Error(w, http.StatusServiceUnavailable, "IMPORT_UNAVAILABLE", importer.ErrImportNotConfigured.Error(), nil)
		return
	}
	if err := h.imports.CancelJob(r.Context(), access.CallerFromIdentity(id), chi.URLParam(r, "id")); err != nil {
		response.Error(w, http.StatusNotFound, "NOT_FOUND", "import not found", nil)
		return
	}
	response.JSON(w, http.StatusOK, map[string]string{"status": "cancelled"}, nil)
}

// auditImport records an import action when a sink is wired. Absent audit is not
// an error here for the same reason it is not one for exports: a deployment
// without the audit service still imports.
func (h *PortabilityHandler) auditImport(r *http.Request, action, id string, meta map[string]any) {
	if h.audit == nil {
		return
	}
	h.audit.Log(r.Context(), action, "import", id, nil, meta, "success", 0, r)
}

// readSmall reads a metadata part, bounded. A form field is a format name or a
// filename, never content.
func readSmall(r io.Reader) string {
	b, err := io.ReadAll(io.LimitReader(r, 256))
	if err != nil {
		return ""
	}
	return string(b)
}
