package http

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"strings"
	"time"

	"company-brain/api/internal/application/portability"
	"company-brain/api/internal/governance/access"
	"company-brain/api/internal/shared/response"
	"github.com/go-chi/chi/v5"
)

type PortabilityHandler struct {
	svc *portability.Service
}

func NewPortabilityHandler(svc *portability.Service) *PortabilityHandler {
	return &PortabilityHandler{svc: svc}
}

// RegisterRoutes mounts /knowledge. The two export routes are part of the
// public token API (middleware.PublicAPIRoutes); import and share need a
// signed-in session.
func (h *PortabilityHandler) RegisterRoutes(r chi.Router) {
	r.Post("/export", h.Export)
	r.Post("/export/zip", h.ExportZip)
	r.Post("/import", h.Import)
	r.Post("/share", h.Share)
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
	response.JSON(w, http.StatusOK, bundle, nil)
}

// ExportZip returns a portable ZIP archive containing one Markdown file per
// document, formatted with Obsidian-compatible YAML frontmatter and citations.
func (h *PortabilityHandler) ExportZip(w http.ResponseWriter, r *http.Request) {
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

	buf := new(bytes.Buffer)
	zw := zip.NewWriter(buf)

	safeNameRe := regexp.MustCompile(`[^a-zA-Z0-9_\-\. ]+`)

	for i, doc := range bundle.Documents {
		title := strings.TrimSpace(doc.Title)
		if title == "" {
			title = fmt.Sprintf("document-%d", i+1)
		}
		cleanName := strings.TrimSpace(safeNameRe.ReplaceAllString(title, ""))
		if len(cleanName) > 60 {
			cleanName = cleanName[:60]
		}
		if cleanName == "" {
			cleanName = fmt.Sprintf("document-%d", i+1)
		}
		filename := fmt.Sprintf("%s.md", cleanName)

		var md strings.Builder
		md.WriteString("---\n")
		md.WriteString(fmt.Sprintf("title: %q\n", doc.Title))
		if doc.SourceURL != "" {
			md.WriteString(fmt.Sprintf("source_url: %q\n", doc.SourceURL))
		}
		md.WriteString(fmt.Sprintf("created_at: %q\n", doc.CreatedAt.Format(time.RFC3339)))
		if len(doc.Entities) > 0 {
			md.WriteString("tags:\n")
			for _, ent := range doc.Entities {
				md.WriteString(fmt.Sprintf("  - %q\n", ent.Name))
			}
		}
		md.WriteString("---\n\n")
		md.WriteString(fmt.Sprintf("# %s\n\n", doc.Title))
		if doc.Summary != "" {
			md.WriteString("## Summary\n\n")
			md.WriteString(doc.Summary)
			md.WriteString("\n\n")
		}
		if doc.Content != "" {
			md.WriteString("## Content\n\n")
			md.WriteString(doc.Content)
			md.WriteString("\n\n")
		}
		if len(doc.Citations) > 0 {
			md.WriteString("## Citations\n\n")
			for _, c := range doc.Citations {
				md.WriteString(fmt.Sprintf("- %s\n", c.Text))
			}
			md.WriteString("\n")
		}

		f, err := zw.Create(filename)
		if err != nil {
			continue
		}
		_, _ = f.Write([]byte(md.String()))
	}

	if mf, err := zw.Create("manifest.json"); err == nil {
		manifestBytes, _ := json.MarshalIndent(map[string]interface{}{
			"bundle_version": bundle.BundleVersion,
			"exported_at":    bundle.ExportedAt,
			"document_count": len(bundle.Documents),
		}, "", "  ")
		_, _ = mf.Write(manifestBytes)
	}

	if err := zw.Close(); err != nil {
		response.Error(w, http.StatusInternalServerError, "ZIP_FAILED", "failed to compress export archive", nil)
		return
	}

	w.Header().Set("Content-Type", "application/zip")
	w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=\"breno-export-%s.zip\"", time.Now().Format("2006-01-02")))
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
