package requests

import (
	"net/http"

	"company-brain/api/internal/shared/httpx"
	"company-brain/api/internal/shared/response"

	"github.com/go-chi/chi/v5"
)

// Handler serves /requests.
type Handler struct{ svc *Service }

func NewHandler(svc *Service) *Handler { return &Handler{svc: svc} }

func (h *Handler) RegisterRoutes(r chi.Router) {
	r.Get("/integrations", h.ListIntegrations)
	r.Post("/integrations", h.RequestIntegration)
	r.Get("/white-label", h.WhiteLabel)
	r.Post("/white-label", h.ApplyWhiteLabel)
}

func (h *Handler) ListIntegrations(w http.ResponseWriter, r *http.Request) {
	a, ok := httpx.ActorFrom(w, r)
	if !ok {
		return
	}
	out, err := h.svc.IntegrationRequests(r.Context(), a)
	if err != nil {
		httpx.WriteErr(w, err)
		return
	}
	response.JSON(w, http.StatusOK, out, nil)
}

func (h *Handler) RequestIntegration(w http.ResponseWriter, r *http.Request) {
	a, ok := httpx.ActorFrom(w, r)
	if !ok {
		return
	}
	var in IntegrationInput
	if !httpx.Decode(w, r, &in, 16<<10) {
		return
	}
	out, err := h.svc.RequestIntegration(r.Context(), a, in)
	if err != nil {
		httpx.WriteErr(w, err)
		return
	}
	response.JSON(w, http.StatusCreated, out, nil)
}

func (h *Handler) WhiteLabel(w http.ResponseWriter, r *http.Request) {
	a, ok := httpx.ActorFrom(w, r)
	if !ok {
		return
	}
	out, err := h.svc.WhiteLabel(r.Context(), a)
	if err != nil {
		httpx.WriteErr(w, err)
		return
	}
	response.JSON(w, http.StatusOK, map[string]any{"application": out, "can_apply": a.Role == "owner" || a.Role == "super_admin"}, nil)
}

func (h *Handler) ApplyWhiteLabel(w http.ResponseWriter, r *http.Request) {
	a, ok := httpx.ActorFrom(w, r)
	if !ok {
		return
	}
	var in WhiteLabelInput
	if !httpx.Decode(w, r, &in, 16<<10) {
		return
	}
	out, err := h.svc.ApplyWhiteLabel(r.Context(), a, in)
	if err != nil {
		httpx.WriteErr(w, err)
		return
	}
	response.JSON(w, http.StatusCreated, out, nil)
}
