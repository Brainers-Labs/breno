package http

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"unicode/utf8"

	"company-brain/api/internal/application/docattr"
	"company-brain/api/internal/application/dto"
	"company-brain/api/internal/application/lifecycle"
	"company-brain/api/internal/application/spaces"
	"company-brain/api/internal/domain/entities"
	"company-brain/api/internal/governance/access"
	"company-brain/api/internal/governance/labels"
	appErrors "company-brain/api/internal/shared/errors"
	"company-brain/api/internal/shared/pagination"
	"company-brain/api/internal/shared/response"
	"github.com/go-chi/chi/v5"
)

const maxTitleLength = 500

// PatchDocumentRequest is PATCH /documents/{id}: every field optional.
type PatchDocumentRequest struct {
	Title       *string `json:"title"`
	Sensitivity *string `json:"sensitivity"`
	Visibility  *string `json:"visibility"`
}

// PatchDocument handles PATCH /api/v1/documents/{id} (guarded by DocWrite):
// rename, set the sensitivity label, or make the item private/workspace.
//
//   - title: anyone who may change the item (the write rule).
//   - sensitivity, visibility: the item's owner or a workspace manager.
//     The sensitivity must be a known label the setter can read; a private
//     item needs an owner.
func (h *DocumentHandler) PatchDocument(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	id := chi.URLParam(r, "id")
	orgID, ok := orgFromRequest(r)
	if !ok {
		response.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "Missing tenant identity", nil)
		return
	}
	if h.lifecycle == nil {
		response.Error(w, http.StatusServiceUnavailable, "UNAVAILABLE", "item settings are not available", nil)
		return
	}
	var req PatchDocumentRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10)).Decode(&req); err != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_BODY", "unable to parse request JSON", nil)
		return
	}
	if req.Title == nil && req.Sensitivity == nil && req.Visibility == nil {
		response.Error(w, http.StatusBadRequest, "INVALID_BODY", "send at least one of title, sensitivity, visibility", nil)
		return
	}
	doc, err := h.docRepo.GetByIDForOrg(ctx, id, orgID)
	if err != nil {
		response.Error(w, http.StatusNotFound, "NOT_FOUND", "document not found", nil)
		return
	}

	upd := lifecycle.MetaUpdate{}
	if req.Title != nil {
		t := strings.TrimSpace(*req.Title)
		if t == "" {
			response.Error(w, http.StatusBadRequest, "INVALID_TITLE", "title can't be empty", nil)
			return
		}
		if utf8.RuneCountInString(t) > maxTitleLength {
			response.Error(w, http.StatusBadRequest, "INVALID_TITLE", "title is longer than 500 characters", nil)
			return
		}
		upd.Title = &t
	}

	owner := isDocCreator(r, doc)
	if req.Sensitivity != nil && !owner && !isOrgAdmin(r) {
		response.Error(w, http.StatusForbidden, "FORBIDDEN", "Only the item's owner or a workspace owner or admin can change its sensitivity", nil)
		return
	}
	// Private means "only the owner can find it" — admins included — so only
	// the owner may make that choice for their own item.
	if req.Visibility != nil && !owner {
		response.Error(w, http.StatusForbidden, "FORBIDDEN", "Only the item's owner can change whether it's private", nil)
		return
	}
	if req.Sensitivity != nil {
		sens := labels.Normalize(strings.ToLower(strings.TrimSpace(*req.Sensitivity)))
		if !labels.IsValidSensitivity(sens) {
			response.Error(w, http.StatusBadRequest, "INVALID_SENSITIVITY", "sensitivity must be one of public, internal, confidential, restricted", nil)
			return
		}
		allowed, err := h.allowedSensitivities(r)
		if err != nil {
			response.Error(w, http.StatusInternalServerError, "INTERNAL_ERROR", "could not check label clearance", nil)
			return
		}
		if !allowed[sens] {
			response.Error(w, http.StatusForbidden, "FORBIDDEN", "You can only set a sensitivity label you are cleared to read", nil)
			return
		}
		upd.Sensitivity = &sens
	}
	if req.Visibility != nil {
		vis, ok := docattr.NormalizeVisibility(*req.Visibility)
		if !ok {
			response.Error(w, http.StatusBadRequest, "INVALID_VISIBILITY", "visibility must be 'workspace' or 'private'", nil)
			return
		}
		if vis == docattr.VisibilityPrivate && doc.CreatedBy == nil {
			response.Error(w, http.StatusBadRequest, "NO_OWNER", "this item has no owner, so it can't be made private", nil)
			return
		}
		upd.Visibility = &vis
	}

	if err := h.lifecycle.UpdateMeta(ctx, orgID, id, userIDFromRequest(r), upd); err != nil {
		if errors.Is(err, lifecycle.ErrNotFound) {
			response.Error(w, http.StatusNotFound, "NOT_FOUND", "document not found", nil)
			return
		}
		h.log.Error("document update failed", "doc_id", id, "error", err)
		response.Error(w, http.StatusInternalServerError, "INTERNAL_ERROR", "could not update the item", nil)
		return
	}

	doc, err = h.docRepo.GetByIDForOrg(ctx, id, orgID)
	if err != nil {
		response.Error(w, http.StatusNotFound, "NOT_FOUND", "document not found", nil)
		return
	}
	acc := h.docAccess(r, orgID, doc)
	response.JSON(w, http.StatusOK, h.documentResponse(ctx, orgID, doc, acc), nil)
}

// docAccess re-evaluates the caller's access to a live document (after a
// change — making an item private can make it unreadable to the setter).
func (h *DocumentHandler) docAccess(r *http.Request, orgID string, doc *entities.Document) spaces.DocAccess {
	role, manager := workspaceRole(r), isOrgAdmin(r)
	if h.spaces != nil {
		if a, err := h.spaces.DocumentAccess(r.Context(), orgID, doc.ID, userIDFromRequest(r), role, manager); err == nil {
			return a
		}
		return spaces.DocAccess{}
	}
	return fallbackDocAccess(r, doc, role, manager)
}

// allowedSensitivities is the caller's label clearance (public and internal
// always; confidential/restricted with a user or role grant).
func (h *DocumentHandler) allowedSensitivities(r *http.Request) (map[string]bool, error) {
	if h.readAccess == nil {
		return map[string]bool{labels.SensitivityPublic: true, labels.SensitivityInternal: true}, nil
	}
	return h.readAccess.AllowedSensitivities(r.Context(), access.FromContext(r.Context()))
}

// Clearance handles GET /api/v1/documents/clearance: the sensitivity labels
// the caller may read, and therefore set, so clients offer exactly those.
func (h *DocumentHandler) Clearance(w http.ResponseWriter, r *http.Request) {
	allowed, err := h.allowedSensitivities(r)
	if err != nil {
		response.Error(w, http.StatusInternalServerError, "INTERNAL_ERROR", "could not check label clearance", nil)
		return
	}
	out := []string{}
	for _, s := range []string{labels.SensitivityPublic, labels.SensitivityInternal, labels.SensitivityConfidential, labels.SensitivityRestricted} {
		if allowed[s] {
			out = append(out, s)
		}
	}
	response.JSON(w, http.StatusOK, map[string]any{"sensitivities": out}, nil)
}

// ListTrash handles GET /api/v1/documents/trash: the trashed items the
// caller can read that are still restorable, newest first, each with
// whether the caller may restore it.
func (h *DocumentHandler) ListTrash(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	orgID, ok := orgFromRequest(r)
	if !ok {
		response.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "Missing tenant identity", nil)
		return
	}
	if h.lifecycle == nil {
		response.Error(w, http.StatusServiceUnavailable, "UNAVAILABLE", "the trash is not available", nil)
		return
	}
	page := pagination.Parse(r)
	caller := access.FromContext(ctx)
	items, err := h.lifecycle.ListTrash(ctx, orgID, access.DocReadPredicate("d", 2, 3), caller.UserArg(), caller.RolesArg(), page.Limit, page.Offset)
	if err != nil {
		h.log.Error("list trash failed", "error", err)
		response.Error(w, http.StatusInternalServerError, "INTERNAL_ERROR", "could not load the trash", nil)
		return
	}
	role, manager := workspaceRole(r), isOrgAdmin(r)
	for _, it := range items {
		if h.spaces != nil {
			a, err := h.spaces.TrashedDocumentAccess(ctx, orgID, it.ID, userIDFromRequest(r), role, manager)
			it.CanRestore = err == nil && a.Deletable
		} else {
			creator := it.CreatedBy != "" && it.CreatedBy == userIDFromRequest(r)
			_, it.CanRestore = spaces.WriteRule(role, manager, it.SpaceID != "", "", creator)
		}
	}
	response.JSON(w, http.StatusOK, items, page.NewMeta(len(items)))
}

// RestoreDocument handles POST /api/v1/documents/{id}/restore: brings a
// trashed item back within 30 days. Allowed to whoever may delete it
// (spaces.WriteRule); 404 when it is not in the trash or not readable.
func (h *DocumentHandler) RestoreDocument(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	id := chi.URLParam(r, "id")
	orgID, ok := orgFromRequest(r)
	if !ok {
		response.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "Missing tenant identity", nil)
		return
	}
	if h.lifecycle == nil || h.spaces == nil {
		response.Error(w, http.StatusServiceUnavailable, "UNAVAILABLE", "restore is not available", nil)
		return
	}
	a, err := h.spaces.TrashedDocumentAccess(ctx, orgID, id, userIDFromRequest(r), workspaceRole(r), isOrgAdmin(r))
	if err != nil {
		response.Error(w, http.StatusInternalServerError, "INTERNAL_ERROR", "could not check access", nil)
		return
	}
	if !a.Found || !a.Readable || !h.trashedSensitivityReadable(r, orgID, id) {
		response.Error(w, http.StatusNotFound, "NOT_FOUND", "no such item in the trash", nil)
		return
	}
	if !a.Deletable {
		response.Error(w, http.StatusForbidden, "FORBIDDEN", "Only someone who can delete this item can restore it", nil)
		return
	}
	switch err := h.lifecycle.Restore(ctx, orgID, id, userIDFromRequest(r)); {
	case errors.Is(err, lifecycle.ErrRestoreWindowPassed):
		response.Error(w, http.StatusGone, "RESTORE_WINDOW_PASSED", "This item was deleted more than 30 days ago and can no longer be restored", nil)
		return
	case errors.Is(err, lifecycle.ErrNotFound):
		response.Error(w, http.StatusNotFound, "NOT_FOUND", "no such item in the trash", nil)
		return
	case err != nil:
		h.log.Error("restore failed", "doc_id", id, "error", err)
		response.Error(w, http.StatusInternalServerError, "INTERNAL_ERROR", "could not restore the item", nil)
		return
	}
	doc, err := h.docRepo.GetByIDForOrg(ctx, id, orgID)
	if err != nil {
		response.Error(w, http.StatusNotFound, "NOT_FOUND", "document not found", nil)
		return
	}
	response.JSON(w, http.StatusOK, h.documentResponse(ctx, orgID, doc, h.docAccess(r, orgID, doc)), nil)
}

// PurgeDocument handles DELETE /api/v1/documents/{id}/permanent: deletes a
// trashed item for good, now, instead of waiting out the 30-day retention.
//
// Nobody but the item's owner or a workspace owner/admin may ask — the same
// people who may change an item's sensitivity, because this is the one
// operation that cannot be undone. A workspace under legal hold refuses it
// (409): the retention window is a compliance promise, and it is not the
// caller's to shorten.
func (h *DocumentHandler) PurgeDocument(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	id := chi.URLParam(r, "id")
	orgID, ok := orgFromRequest(r)
	if !ok {
		response.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "Missing tenant identity", nil)
		return
	}
	if h.lifecycle == nil || h.spaces == nil {
		response.Error(w, http.StatusServiceUnavailable, "UNAVAILABLE", "permanent deletion is not available", nil)
		return
	}
	a, err := h.spaces.TrashedDocumentAccess(ctx, orgID, id, userIDFromRequest(r), workspaceRole(r), isOrgAdmin(r))
	if err != nil {
		h.log.Error("purge access check failed", "doc_id", id, "error", err)
		response.Error(w, http.StatusInternalServerError, "INTERNAL_ERROR", "could not check access", nil)
		return
	}
	if !a.Found || !a.Readable || !h.trashedSensitivityReadable(r, orgID, id) {
		response.Error(w, http.StatusNotFound, "NOT_FOUND", "no such item in the trash", nil)
		return
	}
	if !a.IsCreator && !isOrgAdmin(r) {
		response.Error(w, http.StatusForbidden, "FORBIDDEN", "Only the item's owner or a workspace owner or admin can delete it permanently", nil)
		return
	}
	switch err := h.lifecycle.PurgeNow(ctx, orgID, id, userIDFromRequest(r)); {
	case errors.Is(err, lifecycle.ErrLegalHold):
		response.Error(w, http.StatusConflict, "LEGAL_HOLD", "This workspace is under legal hold, so items can't be deleted permanently", nil)
		return
	case errors.Is(err, lifecycle.ErrNotFound):
		response.Error(w, http.StatusNotFound, "NOT_FOUND", "no such item in the trash", nil)
		return
	case err != nil:
		h.log.Error("permanent delete failed", "doc_id", id, "error", err)
		response.Error(w, http.StatusInternalServerError, "INTERNAL_ERROR", "could not delete the item", nil)
		return
	}
	response.JSON(w, http.StatusOK, dto.DeleteResponse{Message: "Deleted permanently"}, nil)
}

// trashedSensitivityReadable applies the label half of the read rule to a
// trashed document (the spaces check covers spaces and private items).
func (h *DocumentHandler) trashedSensitivityReadable(r *http.Request, orgID, id string) bool {
	if h.readAccess == nil {
		return true
	}
	allowed, err := h.allowedSensitivities(r)
	if err != nil {
		return false
	}
	sens, err := h.lifecycle.TrashedSensitivity(r.Context(), orgID, id)
	if err != nil {
		return false
	}
	return allowed[sens]
}

// ListVersions handles GET /api/v1/documents/{id}/versions (read): a note's
// earlier texts, newest first.
func (h *DocumentHandler) ListVersions(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	id := chi.URLParam(r, "id")
	orgID, ok := orgFromRequest(r)
	if !ok {
		response.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "Missing tenant identity", nil)
		return
	}
	if h.lifecycle == nil {
		response.Error(w, http.StatusServiceUnavailable, "UNAVAILABLE", "versions are not available", nil)
		return
	}
	vs, err := h.lifecycle.ListVersions(ctx, orgID, id)
	if err != nil {
		h.log.Error("list versions failed", "doc_id", id, "error", err)
		response.Error(w, http.StatusInternalServerError, "INTERNAL_ERROR", "could not load versions", nil)
		return
	}
	response.JSON(w, http.StatusOK, vs, nil)
}

// RestoreVersion handles POST /api/v1/documents/{id}/versions/{version}/restore
// (write, notes only): the note's current text is kept as a new version,
// the chosen version's text becomes current, and the note is re-indexed
// fully.
func (h *DocumentHandler) RestoreVersion(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	id := chi.URLParam(r, "id")
	orgID, ok := orgFromRequest(r)
	if !ok {
		response.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "Missing tenant identity", nil)
		return
	}
	if h.lifecycle == nil || h.evidenceRepo == nil {
		response.Error(w, http.StatusServiceUnavailable, "UNAVAILABLE", "versions are not available", nil)
		return
	}
	v, err := strconv.Atoi(chi.URLParam(r, "version"))
	if err != nil || v < 1 {
		response.Error(w, http.StatusBadRequest, "INVALID_VERSION", "version must be a positive number", nil)
		return
	}
	doc, err := h.docRepo.GetByIDForOrg(ctx, id, orgID)
	if err != nil {
		response.Error(w, http.StatusNotFound, "NOT_FOUND", "document not found", nil)
		return
	}
	if !contentEditable(doc) {
		response.Error(w, http.StatusForbidden, "NOT_EDITABLE", "this item's content is not editable", nil)
		return
	}
	ver, err := h.lifecycle.GetVersion(ctx, orgID, id, v)
	if errors.Is(err, lifecycle.ErrVersionNotFound) {
		response.Error(w, http.StatusNotFound, "NOT_FOUND", "no such version", nil)
		return
	}
	if err != nil {
		response.Error(w, http.StatusInternalServerError, "INTERNAL_ERROR", "could not load the version", nil)
		return
	}
	cj := "null"
	if len(ver.ContentJSON) > 0 {
		cj = string(ver.ContentJSON)
	}
	saved, err := h.saveContent(ctx, orgID, id, userIDFromRequest(r), ver.Text, cj)
	if err != nil {
		if errors.Is(err, appErrors.ErrNotFound) {
			response.Error(w, http.StatusNotFound, "NOT_FOUND", "this note has no content to replace", nil)
			return
		}
		h.log.Error("restore version failed", "doc_id", id, "version", v, "error", err)
		response.Error(w, http.StatusInternalServerError, "INTERNAL_ERROR", "could not restore the version", nil)
		return
	}
	out := map[string]any{"id": id, "restored_version": v}
	if saved > 0 {
		out["previous_version"] = saved
	}
	response.JSON(w, http.StatusOK, out, nil)
}
