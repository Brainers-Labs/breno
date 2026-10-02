package businessbrain

import (
	"net/http"

	"company-brain/api/internal/shared/httpx"
	"company-brain/api/internal/shared/response"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

// Handler serves /business-brains.
type Handler struct{ svc *Service }

func NewHandler(svc *Service) *Handler { return &Handler{svc: svc} }

func (h *Handler) RegisterRoutes(r chi.Router) {
	r.Get("/", h.List)
	r.Post("/", h.Create)
	r.Post("/models", h.Models)
	r.Put("/{id}", h.Update)
	r.Delete("/{id}", h.Delete)
	r.Put("/{id}/agents", h.SetAgents)
	r.Post("/{id}/test", h.Retest)
}

func (h *Handler) List(w http.ResponseWriter, r *http.Request) {
	a, ok := httpx.ActorFrom(w, r)
	if !ok {
		return
	}
	out, err := h.svc.List(r.Context(), a)
	if err != nil {
		httpx.WriteErr(w, err)
		return
	}
	response.JSON(w, http.StatusOK, out, nil)
}

func (h *Handler) Create(w http.ResponseWriter, r *http.Request) {
	a, ok := httpx.ActorFrom(w, r)
	if !ok {
		return
	}
	var in Input
	if !httpx.Decode(w, r, &in, 16<<10) {
		return
	}
	out, err := h.svc.Create(r.Context(), a, in)
	if err != nil {
		httpx.WriteErr(w, err)
		return
	}
	response.JSON(w, http.StatusCreated, out, nil)
}

func (h *Handler) Models(w http.ResponseWriter, r *http.Request) {
	a, ok := httpx.ActorFrom(w, r)
	if !ok {
		return
	}
	var in struct {
		BaseURL string `json:"base_url"`
		APIKey  string `json:"api_key"`
	}
	if !httpx.Decode(w, r, &in, 8<<10) {
		return
	}
	out, err := h.svc.Models(r.Context(), a, in.BaseURL, in.APIKey)
	if err != nil {
		httpx.WriteErr(w, err)
		return
	}
	response.JSON(w, http.StatusOK, out, nil)
}

func (h *Handler) Update(w http.ResponseWriter, r *http.Request) {
	a, ok := httpx.ActorFrom(w, r)
	if !ok {
		return
	}
	id, ok := httpx.IDParam(w, r, "id")
	if !ok {
		return
	}
	var in Input
	if !httpx.Decode(w, r, &in, 16<<10) {
		return
	}
	out, err := h.svc.Update(r.Context(), a, id, in)
	if err != nil {
		httpx.WriteErr(w, err)
		return
	}
	response.JSON(w, http.StatusOK, out, nil)
}

func (h *Handler) SetAgents(w http.ResponseWriter, r *http.Request) {
	a, ok := httpx.ActorFrom(w, r)
	if !ok {
		return
	}
	id, ok := httpx.IDParam(w, r, "id")
	if !ok {
		return
	}
	var in struct {
		AgentIDs []uuid.UUID `json:"agent_ids"`
	}
	if !httpx.Decode(w, r, &in, 16<<10) {
		return
	}
	out, err := h.svc.SetAgents(r.Context(), a, id, in.AgentIDs)
	if err != nil {
		httpx.WriteErr(w, err)
		return
	}
	response.JSON(w, http.StatusOK, out, nil)
}

func (h *Handler) Retest(w http.ResponseWriter, r *http.Request) {
	a, ok := httpx.ActorFrom(w, r)
	if !ok {
		return
	}
	id, ok := httpx.IDParam(w, r, "id")
	if !ok {
		return
	}
	out, err := h.svc.Retest(r.Context(), a, id)
	if err != nil {
		httpx.WriteErr(w, err)
		return
	}
	response.JSON(w, http.StatusOK, out, nil)
}

func (h *Handler) Delete(w http.ResponseWriter, r *http.Request) {
	a, ok := httpx.ActorFrom(w, r)
	if !ok {
		return
	}
	id, ok := httpx.IDParam(w, r, "id")
	if !ok {
		return
	}
	if err := h.svc.Delete(r.Context(), a, id); err != nil {
		httpx.WriteErr(w, err)
		return
	}
	response.JSON(w, http.StatusOK, map[string]string{"status": "deleted"}, nil)
}
