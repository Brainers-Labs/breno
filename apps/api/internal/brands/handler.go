package brands

import (
	"net/http"

	"company-brain/api/internal/shared/httpx"
	"company-brain/api/internal/shared/response"

	"github.com/go-chi/chi/v5"
)

// Handler serves /brands.
type Handler struct{ svc *Service }

func NewHandler(svc *Service) *Handler { return &Handler{svc: svc} }

func (h *Handler) RegisterRoutes(r chi.Router) {
	r.Get("/", h.List)
	r.Post("/", h.Create)
	r.Post("/extract", h.Extract)
	r.Get("/{id}", h.Get)
	r.Put("/{id}", h.Update)
	r.Delete("/{id}", h.Delete)
	r.Post("/{id}/default", h.MakeDefault)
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

func (h *Handler) Get(w http.ResponseWriter, r *http.Request) {
	a, ok := httpx.ActorFrom(w, r)
	if !ok {
		return
	}
	id, ok := httpx.IDParam(w, r, "id")
	if !ok {
		return
	}
	out, err := h.svc.Get(r.Context(), a, id)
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
	if !httpx.Decode(w, r, &in, 64<<10) {
		return
	}
	out, err := h.svc.Create(r.Context(), a, in, "manual")
	if err != nil {
		httpx.WriteErr(w, err)
		return
	}
	response.JSON(w, http.StatusCreated, out, nil)
}

func (h *Handler) Extract(w http.ResponseWriter, r *http.Request) {
	a, ok := httpx.ActorFrom(w, r)
	if !ok {
		return
	}
	var in struct {
		URL string `json:"url"`
	}
	if !httpx.Decode(w, r, &in, 4<<10) {
		return
	}
	out, err := h.svc.Extract(r.Context(), a, in.URL)
	if err != nil {
		httpx.WriteErr(w, err)
		return
	}
	response.JSON(w, http.StatusCreated, out, nil)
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
	if !httpx.Decode(w, r, &in, 64<<10) {
		return
	}
	out, err := h.svc.Update(r.Context(), a, id, in)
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

func (h *Handler) MakeDefault(w http.ResponseWriter, r *http.Request) {
	a, ok := httpx.ActorFrom(w, r)
	if !ok {
		return
	}
	id, ok := httpx.IDParam(w, r, "id")
	if !ok {
		return
	}
	out, err := h.svc.MakeDefault(r.Context(), a, id)
	if err != nil {
		httpx.WriteErr(w, err)
		return
	}
	response.JSON(w, http.StatusOK, out, nil)
}
