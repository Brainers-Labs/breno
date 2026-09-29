package approvals

import (
	"encoding/json"
	"errors"
	"net/http"

	"company-brain/api/internal/shared/response"
	"company-brain/api/internal/shared/types"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

// Handler serves /api/v1/approvals — the inbox every surface (web, phones)
// reads and decides from.
type Handler struct{ svc *Service }

func NewHandler(svc *Service) *Handler { return &Handler{svc: svc} }

func (h *Handler) RegisterRoutes(r chi.Router) {
	r.Get("/", h.List)
	r.Get("/{id}", h.Get)
	r.Post("/{id}/approve", h.Approve)
	r.Post("/{id}/reject", h.Reject)
}

type caller struct {
	org, user uuid.UUID
	role      string
}

func identity(w http.ResponseWriter, r *http.Request) (caller, bool) {
	rc := types.FromContext(r.Context())
	if rc == nil || rc.Identity == nil {
		response.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "authenticated user required", nil)
		return caller{}, false
	}
	c := caller{org: rc.Identity.OrganizationID, user: rc.Identity.UserID}
	if len(rc.Identity.Roles) > 0 {
		c.role = rc.Identity.Roles[0].Name
	}
	return c, true
}

// List handles GET /approvals?status=pending|decided|all.
func (h *Handler) List(w http.ResponseWriter, r *http.Request) {
	c, ok := identity(w, r)
	if !ok {
		return
	}
	items, err := h.svc.List(r.Context(), c.org, c.user, c.role, r.URL.Query().Get("status"))
	if err != nil {
		writeErr(w, err)
		return
	}
	response.JSON(w, http.StatusOK, items, nil)
}

func (h *Handler) Get(w http.ResponseWriter, r *http.Request) {
	c, ok := identity(w, r)
	if !ok {
		return
	}
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_ID", "invalid approval id", nil)
		return
	}
	a, err := h.svc.Get(r.Context(), c.org, id)
	if err != nil {
		writeErr(w, err)
		return
	}
	expired := a.Status == StatusPending && !a.IsOpen(h.svc.now())
	response.JSON(w, http.StatusOK, View{Approval: a, Expired: expired,
		CanDecide: !expired && a.Status == StatusPending && a.MayBeDecidedBy(c.user, c.role)}, nil)
}

func (h *Handler) Approve(w http.ResponseWriter, r *http.Request) { h.decide(w, r, true) }
func (h *Handler) Reject(w http.ResponseWriter, r *http.Request)  { h.decide(w, r, false) }

func (h *Handler) decide(w http.ResponseWriter, r *http.Request, approve bool) {
	c, ok := identity(w, r)
	if !ok {
		return
	}
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_ID", "invalid approval id", nil)
		return
	}
	var body struct {
		Note string `json:"note"`
	}
	if r.ContentLength != 0 {
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			response.Error(w, http.StatusBadRequest, "INVALID_BODY", "invalid body", nil)
			return
		}
	}
	if len(body.Note) > 2000 {
		response.Error(w, http.StatusBadRequest, "INVALID_BODY", "note is too long", nil)
		return
	}
	res, err := h.svc.Decide(r.Context(), c.org, id, c.user, c.role, approve, body.Note)
	if err != nil {
		writeErr(w, err)
		return
	}
	response.JSON(w, http.StatusOK, res, nil)
}

func writeErr(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, ErrNotFound):
		response.Error(w, http.StatusNotFound, "APPROVAL_NOT_FOUND", "approval not found", nil)
	case errors.Is(err, ErrExpired):
		response.Error(w, http.StatusGone, "APPROVAL_EXPIRED", "This approval expired, so it can no longer run.", nil)
	case errors.Is(err, ErrNotPending):
		response.Error(w, http.StatusConflict, "APPROVAL_DECIDED", "This approval has already been decided.", nil)
	case errors.Is(err, ErrNotEligible):
		response.Error(w, http.StatusForbidden, "NOT_AN_APPROVER", "You can't decide this approval.", nil)
	case errors.Is(err, ErrInvalidInput):
		response.Error(w, http.StatusBadRequest, "INVALID_REQUEST", err.Error(), nil)
	default:
		response.Error(w, http.StatusInternalServerError, "INTERNAL_ERROR", "could not process the approval", nil)
	}
}
