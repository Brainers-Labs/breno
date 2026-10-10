package http

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"time"

	"company-brain/api/internal/application/importer"
	"company-brain/api/internal/application/portability"
	"company-brain/api/internal/governance/access"
	"company-brain/api/internal/middleware"
	"company-brain/api/internal/shared/response"
	"github.com/go-chi/chi/v5"
)

type PortabilityHandler struct {
	svc *portability.Service
	// imports is the asynchronous import service (Phase 7B). It is a separate
	// service from svc because importing needs the ingestion pipeline, which
	// exporting does not. Optional — nil answers 503.
	imports *importer.Service
	// audit records the reads the group's AuditMiddleware cannot see: a
	// download is a GET, so taking a copy of the workspace out is only in the
	// audit trail if the handler writes it. Optional — nil logs nothing.
	audit middleware.AuditSink
}

func NewPortabilityHandler(svc *portability.Service) *PortabilityHandler {
	return &PortabilityHandler{svc: svc}
}

// SetAudit wires the audit sink used for export downloads. Called from
// bootstrap, where the audit service is constructed after the handlers.
func (h *PortabilityHandler) SetAudit(sink middleware.AuditSink) { h.audit = sink }

// RegisterRoutes mounts /knowledge. The two export routes are part of the
// public token API (middleware.PublicAPIRoutes); import and share need a
// signed-in session.
func (h *PortabilityHandler) RegisterRoutes(r chi.Router) {
	r.Post("/export", h.Export)
	r.Post("/export/zip", h.ExportZip)
	r.Post("/import", h.Import)
	r.Post("/share", h.Share)

	// Asynchronous exports (Phase 7A): the same knowledge, as a versioned ZIP
	// archive that also carries original files, memory, decisions and the
	// graph, produced by a worker and downloaded when ready.
	r.Post("/exports", h.CreateExport)
	r.Get("/exports", h.ListExports)
	r.Get("/exports/{id}", h.GetExport)
	r.Get("/exports/{id}/download", h.DownloadExport)
	r.Delete("/exports/{id}", h.DeleteExport)

	// Asynchronous imports (Phase 7B): the other half. An archive is uploaded,
	// read by a worker, and turned into items, memory and decisions. Session
	// only — bringing knowledge in is a write with a person's name on it.
	r.Post("/imports", h.CreateImport)
	r.Get("/imports", h.ListImports)
	r.Get("/imports/{id}", h.GetImport)
	r.Delete("/imports/{id}", h.DeleteImport)
}

type exportRequest struct {
	DocIDs []string `json:"doc_ids"`
}

// Export returns a portable bundle of the caller's org knowledge. An empty
// doc_ids exports the whole org; otherwise just the listed documents.
func (h *PortabilityHandler) Export(w http.ResponseWriter, r *http.Request) {
	id := identity(r)
	if id == nil {
		response.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "authenticated user required", nil)
		return
	}
	var req exportRequest
	_ = json.NewDecoder(r.Body).Decode(&req) // body optional
	bundle, err := h.svc.Export(r.Context(), access.CallerFromIdentity(id), req.DocIDs)
	if err != nil {
		if errors.Is(err, portability.ErrNothingToExport) {
			response.Error(w, http.StatusNotFound, "NOTHING_TO_EXPORT", "no documents to export", nil)
			return
		}
		response.Error(w, http.StatusInternalServerError, "EXPORT_FAILED", "could not export knowledge", nil)
		return
	}
	// The synchronous JSON bundle is the small, selected-ids path. Anything
	// bigger belongs in an export job, which streams and does not hold the
	// answer in memory.
	if len(bundle.Documents) > portability.MaxSyncItems {
		response.Error(w, http.StatusRequestEntityTooLarge, "EXPORT_TOO_LARGE",
			fmt.Sprintf("this selection has %d items; the synchronous export is capped at %d — use POST /knowledge/exports",
				len(bundle.Documents), portability.MaxSyncItems), nil)
		return
	}
	response.JSON(w, http.StatusOK, bundle, nil)
}

// ExportZip returns the same knowledge as a versioned ZIP archive, written by
// the same writer the asynchronous export uses — so the sync and async paths
// cannot drift into two formats.
func (h *PortabilityHandler) ExportZip(w http.ResponseWriter, r *http.Request) {
	id := identity(r)
	if id == nil {
		response.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "authenticated user required", nil)
		return
	}
	var req exportRequest
	_ = json.NewDecoder(r.Body).Decode(&req) // body optional

	// Selected ids, or everything the caller can read — the same selection the
	// synchronous route has always made, so a member keeps the bounded,
	// read-rule-filtered export they had. The admin-gated workspace job is the
	// full archive; this one is capped below and never streams.
	snap, err := h.svc.Collect(r.Context(), access.CallerFromIdentity(id), portability.CollectOptions{
		Scope:  portability.ScopeWorkspace,
		DocIDs: req.DocIDs,
	})
	if err != nil {
		if errors.Is(err, portability.ErrNothingToExport) {
			response.Error(w, http.StatusNotFound, "NOTHING_TO_EXPORT", "no documents to export", nil)
			return
		}
		response.Error(w, http.StatusInternalServerError, "EXPORT_FAILED", "could not export knowledge", nil)
		return
	}
	if len(snap.Bundle.Items) > portability.MaxSyncItems {
		response.Error(w, http.StatusRequestEntityTooLarge, "EXPORT_TOO_LARGE",
			fmt.Sprintf("this selection has %d items; the synchronous export is capped at %d — use POST /knowledge/exports",
				len(snap.Bundle.Items), portability.MaxSyncItems), nil)
		return
	}

	// Built in memory only because the cap above bounds it; the archive is
	// written by the shared writer, so members, manifest and checksums are
	// byte-for-byte the same construction as an async export.
	buf := new(bytes.Buffer)
	if err := portability.WriteArchive(r.Context(), buf, snap); err != nil {
		response.Error(w, http.StatusInternalServerError, "ZIP_FAILED", "failed to build export archive", nil)
		return
	}

	w.Header().Set("Content-Type", "application/zip")
	w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=\"breno-export-%s.zip\"", time.Now().UTC().Format("20060102-1504")))
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(buf.Bytes())
}

// Import re-ingests a bundle into the caller's current org.
func (h *PortabilityHandler) Import(w http.ResponseWriter, r *http.Request) {
	id := identity(r)
	if id == nil {
		response.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "authenticated user required", nil)
		return
	}
	var bundle portability.Bundle
	if err := json.NewDecoder(r.Body).Decode(&bundle); err != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_REQUEST", "invalid bundle payload", nil)
		return
	}
	results, err := h.svc.Import(r.Context(), id.OrganizationID.String(), &bundle)
	if err != nil && !errors.Is(err, portability.ErrEmptyBundle) {
		response.Error(w, http.StatusInternalServerError, "IMPORT_FAILED", "could not import knowledge", nil)
		return
	}
	if errors.Is(err, portability.ErrEmptyBundle) {
		response.Error(w, http.StatusBadRequest, "EMPTY_BUNDLE", "bundle contains no importable documents", nil)
		return
	}
	response.JSON(w, http.StatusOK, map[string]interface{}{"results": results}, nil)
}

type shareRequest struct {
	DocIDs      []string `json:"doc_ids"`
	TargetOrgID string   `json:"target_org_id"`
}

// Share copies selected documents from the caller's current org into another org
// they belong to.
func (h *PortabilityHandler) Share(w http.ResponseWriter, r *http.Request) {
	id := identity(r)
	if id == nil {
		response.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "authenticated user required", nil)
		return
	}
	var req shareRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_REQUEST", "invalid share payload", nil)
		return
	}
	if req.TargetOrgID == "" || len(req.DocIDs) == 0 {
		response.Error(w, http.StatusBadRequest, "INVALID_REQUEST", "target_org_id and at least one document are required", nil)
		return
	}
	results, err := h.svc.ShareToOrg(r.Context(), access.CallerFromIdentity(id), req.TargetOrgID, req.DocIDs)
	if err != nil {
		switch {
		case errors.Is(err, portability.ErrNotAMemberOfTarget):
			response.Error(w, http.StatusForbidden, "FORBIDDEN", err.Error(), nil)
		case errors.Is(err, portability.ErrNothingToExport):
			response.Error(w, http.StatusNotFound, "NOTHING_TO_SHARE", "no matching documents to share", nil)
		case errors.Is(err, portability.ErrEmptyBundle):
			response.Error(w, http.StatusBadRequest, "EMPTY_BUNDLE", "the selected documents have no content to share", nil)
		default:
			response.Error(w, http.StatusInternalServerError, "SHARE_FAILED", "could not share knowledge", nil)
		}
		return
	}
	response.JSON(w, http.StatusOK, map[string]interface{}{"results": results}, nil)
}
