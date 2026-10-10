package workspacesecurity

import (
	"net/http"

	"company-brain/api/internal/shared/httpx"
	"company-brain/api/internal/shared/response"

	"github.com/go-chi/chi/v5"
)

// Handler serves /security.
type Handler struct{ svc *Service }

func NewHandler(svc *Service) *Handler { return &Handler{svc: svc} }

func (h *Handler) RegisterRoutes(r chi.Router) {
	r.Get("/settings", h.Settings)
	r.Put("/retention", h.Retention)
	r.Put("/mfa-requirement", h.MFARequirement)
	r.Get("/sessions", h.Sessions)
	r.Post("/sessions/{id}/revoke", h.Revoke)
	r.Get("/mfa", h.MFA)
	r.Post("/mfa/setup", h.MFASetup)
	r.Post("/mfa/enable", h.MFAEnable)
	r.Post("/mfa/disable", h.MFADisable)
	r.Post("/workspace/delete", h.Delete)
	r.Post("/workspace/restore", h.Restore)
}

func (h *Handler) Settings(w http.ResponseWriter, r *http.Request) {
	a, ok := httpx.ActorFrom(w, r)
	if !ok {
		return
	}
	out, err := h.svc.Settings(r.Context(), a)
	if err != nil {
		httpx.WriteErr(w, err)
		return
	}
	response.JSON(w, http.StatusOK, out, nil)
}

func (h *Handler) Retention(w http.ResponseWriter, r *http.Request) {
	a, ok := httpx.ActorFrom(w, r)
	if !ok {
		return
	}
	var in struct {
		RetentionDays int  `json:"retention_days"`
		LegalHold     bool `json:"legal_hold"`
	}
	if !httpx.Decode(w, r, &in, 4<<10) {
		return
	}
	out, err := h.svc.UpdateRetention(r.Context(), a, in.RetentionDays, in.LegalHold)
	if err != nil {
		httpx.WriteErr(w, err)
		return
	}
	response.JSON(w, http.StatusOK, out, nil)
}

func (h *Handler) MFARequirement(w http.ResponseWriter, r *http.Request) {
	a, ok := httpx.ActorFrom(w, r)
	if !ok {
		return
	}
	var in struct {
		RequireMFA bool `json:"require_mfa"`
	}
	if !httpx.Decode(w, r, &in, 4<<10) {
		return
	}
	out, err := h.svc.SetRequireMFA(r.Context(), a, in.RequireMFA)
	if err != nil {
		httpx.WriteErr(w, err)
		return
	}
	response.JSON(w, http.StatusOK, out, nil)
}

func (h *Handler) Sessions(w http.ResponseWriter, r *http.Request) {
	a, ok := httpx.ActorFrom(w, r)
	if !ok {
		return
	}
	out, err := h.svc.Sessions(r.Context(), a)
	if err != nil {
		httpx.WriteErr(w, err)
		return
	}
	response.JSON(w, http.StatusOK, out, nil)
}

func (h *Handler) Revoke(w http.ResponseWriter, r *http.Request) {
	a, ok := httpx.ActorFrom(w, r)
	if !ok {
		return
	}
	id, ok := httpx.IDParam(w, r, "id")
	if !ok {
		return
	}
	if err := h.svc.RevokeSession(r.Context(), a, id); err != nil {
		httpx.WriteErr(w, err)
		return
	}
	response.JSON(w, http.StatusOK, map[string]string{"status": "revoked"}, nil)
}

func (h *Handler) MFA(w http.ResponseWriter, r *http.Request) {
	a, ok := httpx.ActorFrom(w, r)
	if !ok {
		return
	}
	out, err := h.svc.MFAStatus(r.Context(), a)
	if err != nil {
		httpx.WriteErr(w, err)
		return
	}
	response.JSON(w, http.StatusOK, out, nil)
}

func (h *Handler) MFASetup(w http.ResponseWriter, r *http.Request) {
	a, ok := httpx.ActorFrom(w, r)
	if !ok {
		return
	}
	out, err := h.svc.BeginMFA(r.Context(), a)
	if err != nil {
		httpx.WriteErr(w, err)
		return
	}
	response.JSON(w, http.StatusOK, out, nil)
}

type codeBody struct {
	Code string `json:"code"`
}

func (h *Handler) MFAEnable(w http.ResponseWriter, r *http.Request) {
	a, ok := httpx.ActorFrom(w, r)
	if !ok {
		return
	}
	var in codeBody
	if !httpx.Decode(w, r, &in, 4<<10) {
		return
	}
	codes, err := h.svc.EnableMFA(r.Context(), a, in.Code)
	if err != nil {
		httpx.WriteErr(w, err)
		return
	}
	response.JSON(w, http.StatusOK, map[string]any{"enabled": true, "recovery_codes": codes}, nil)
}

func (h *Handler) MFADisable(w http.ResponseWriter, r *http.Request) {
	a, ok := httpx.ActorFrom(w, r)
	if !ok {
		return
	}
	var in codeBody
	if !httpx.Decode(w, r, &in, 4<<10) {
		return
	}
	if err := h.svc.DisableMFA(r.Context(), a, in.Code); err != nil {
		httpx.WriteErr(w, err)
		return
	}
	response.JSON(w, http.StatusOK, map[string]any{"enabled": false}, nil)
}

func (h *Handler) Delete(w http.ResponseWriter, r *http.Request) {
	a, ok := httpx.ActorFrom(w, r)
	if !ok {
		return
	}
	var in struct {
		Confirm string `json:"confirm"`
	}
	if !httpx.Decode(w, r, &in, 4<<10) {
		return
	}
	out, err := h.svc.ScheduleDeletion(r.Context(), a, in.Confirm)
	if err != nil {
		httpx.WriteErr(w, err)
		return
	}
	response.JSON(w, http.StatusOK, out, nil)
}

func (h *Handler) Restore(w http.ResponseWriter, r *http.Request) {
	a, ok := httpx.ActorFrom(w, r)
	if !ok {
		return
	}
	out, err := h.svc.RestoreWorkspace(r.Context(), a)
	if err != nil {
		httpx.WriteErr(w, err)
		return
	}
	response.JSON(w, http.StatusOK, out, nil)
}

/* Registered by bootstrap on /me, not under /security: deleting your account
   is a fact about the person, not about the workspace they happen to be in. */

// AccountDeletionPreview answers what deleting the account would do.
func (h *Handler) AccountDeletionPreview(w http.ResponseWriter, r *http.Request) {
	a, ok := httpx.ActorFrom(w, r)
	if !ok {
		return
	}
	out, err := h.svc.PreviewAccountDeletion(r.Context(), a)
	if err != nil {
		httpx.WriteErr(w, err)
		return
	}
	response.JSON(w, http.StatusOK, out, nil)
}

// DeleteAccount erases the caller's account after typed-email confirmation.
func (h *Handler) DeleteAccount(w http.ResponseWriter, r *http.Request) {
	a, ok := httpx.ActorFrom(w, r)
	if !ok {
		return
	}
	var in struct {
		Confirm string `json:"confirm"`
		Code    string `json:"code"`
	}
	if !httpx.Decode(w, r, &in, 4<<10) {
		return
	}
	out, err := h.svc.DeleteAccount(r.Context(), a, in.Confirm, in.Code)
	if err != nil {
		httpx.WriteErr(w, err)
		return
	}
	response.JSON(w, http.StatusOK, out, nil)
}
