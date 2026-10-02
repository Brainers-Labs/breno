package agentdefs

import (
	"encoding/json"
	"errors"
	"net/http"

	"company-brain/api/internal/governance/actionpolicy"
	"company-brain/api/internal/shared/response"
	"company-brain/api/internal/shared/types"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

// Handler serves /api/v1/agents/definitions.
type Handler struct{ svc *Service }

func NewHandler(svc *Service) *Handler { return &Handler{svc: svc} }

func (h *Handler) RegisterRoutes(r chi.Router) {
	r.Get("/", h.List)
	r.Post("/", h.Create)
	r.Get("/catalog", h.Catalog)
	r.Get("/{id}", h.Get)
	r.Put("/{id}", h.Update)
	r.Get("/{id}/versions", h.Versions)
	r.Post("/{id}/pause", h.status(StatusPaused))
	r.Post("/{id}/resume", h.status(StatusActive))
	r.Delete("/{id}", h.status(StatusArchived))
	r.Post("/{id}/run", h.Run)
}

type caller struct {
	org, user uuid.UUID
	role      string
}

func who(w http.ResponseWriter, r *http.Request) (caller, bool) {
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

func idParam(w http.ResponseWriter, r *http.Request) (uuid.UUID, bool) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_ID", "invalid agent id", nil)
		return uuid.Nil, false
	}
	return id, true
}

func (h *Handler) List(w http.ResponseWriter, r *http.Request) {
	c, ok := who(w, r)
	if !ok {
		return
	}
	defs, err := h.svc.ListVisible(r.Context(), c.org, c.user, c.role, r.URL.Query().Get("include_archived") == "true")
	if err != nil {
		writeErr(w, err)
		return
	}
	response.JSON(w, http.StatusOK, defs, nil)
}

// Catalog lists what an agent can be built from: runtimes, the tool
// registry with each tool's risk, and the policy presets.
func (h *Handler) Catalog(w http.ResponseWriter, r *http.Request) {
	c, ok := who(w, r)
	if !ok {
		return
	}
	type runtime struct {
		Name string            `json:"name"`
		Risk actionpolicy.Risk `json:"risk"`
	}
	var runtimes []runtime
	for _, name := range Runtimes() {
		risk, _ := actionpolicy.RuntimeRisk(name)
		runtimes = append(runtimes, runtime{Name: name, Risk: risk})
	}
	presets := map[string]any{}
	for _, name := range []string{actionpolicy.PresetObserve, actionpolicy.PresetSupervised, actionpolicy.PresetTrusted} {
		p, _ := actionpolicy.Preset(name)
		presets[name] = map[string]any{"max_risk": p.MaxRisk, "approval_policy": p.PerRisk, "approver_roles": p.ApproverRoles, "approval_ttl_minutes": int(p.TTL.Minutes())}
	}
	tools := actionpolicy.Tools()
	mcpTools, err := h.svc.MCPTools(r.Context(), c.org)
	if err != nil {
		writeErr(w, err)
		return
	}
	for _, t := range mcpTools {
		tools = append(tools, actionpolicy.ToolInfo{Key: t.Key, Risk: actionpolicy.Risk(t.Risk)})
	}
	response.JSON(w, http.StatusOK, map[string]any{"runtimes": runtimes, "tools": tools, "presets": presets}, nil)
}

func (h *Handler) Create(w http.ResponseWriter, r *http.Request) {
	c, ok := who(w, r)
	if !ok {
		return
	}
	var spec Spec
	if err := json.NewDecoder(r.Body).Decode(&spec); err != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_BODY", "invalid body", nil)
		return
	}
	d, err := h.svc.Create(r.Context(), c.org, c.user, c.role, spec)
	if err != nil {
		writeErr(w, err)
		return
	}
	response.JSON(w, http.StatusCreated, d, nil)
}

func (h *Handler) Get(w http.ResponseWriter, r *http.Request) {
	c, ok := who(w, r)
	if !ok {
		return
	}
	id, ok := idParam(w, r)
	if !ok {
		return
	}
	d, err := h.svc.Get(r.Context(), c.org, id)
	if err != nil {
		writeErr(w, err)
		return
	}
	response.JSON(w, http.StatusOK, d, nil)
}

func (h *Handler) Update(w http.ResponseWriter, r *http.Request) {
	c, ok := who(w, r)
	if !ok {
		return
	}
	id, ok := idParam(w, r)
	if !ok {
		return
	}
	var spec Spec
	if err := json.NewDecoder(r.Body).Decode(&spec); err != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_BODY", "invalid body", nil)
		return
	}
	d, err := h.svc.Update(r.Context(), c.org, c.user, c.role, id, spec)
	if err != nil {
		writeErr(w, err)
		return
	}
	response.JSON(w, http.StatusOK, d, nil)
}

func (h *Handler) Versions(w http.ResponseWriter, r *http.Request) {
	c, ok := who(w, r)
	if !ok {
		return
	}
	id, ok := idParam(w, r)
	if !ok {
		return
	}
	vs, err := h.svc.Versions(r.Context(), c.org, id)
	if err != nil {
		writeErr(w, err)
		return
	}
	response.JSON(w, http.StatusOK, vs, nil)
}

func (h *Handler) status(status string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		c, ok := who(w, r)
		if !ok {
			return
		}
		id, ok := idParam(w, r)
		if !ok {
			return
		}
		d, err := h.svc.SetStatus(r.Context(), c.org, c.user, c.role, id, status)
		if err != nil {
			writeErr(w, err)
			return
		}
		response.JSON(w, http.StatusOK, d, nil)
	}
}

func (h *Handler) Run(w http.ResponseWriter, r *http.Request) {
	c, ok := who(w, r)
	if !ok {
		return
	}
	id, ok := idParam(w, r)
	if !ok {
		return
	}
	var body struct {
		Goal   string          `json:"goal"`
		Inputs json.RawMessage `json:"inputs"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_BODY", "invalid body", nil)
		return
	}
	t, err := h.svc.Launch(r.Context(), c.org, c.user, c.role, id, body.Goal, body.Inputs)
	if err != nil {
		writeErr(w, err)
		return
	}
	response.JSON(w, http.StatusAccepted, t, nil)
}

func writeErr(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, ErrNotFound):
		response.Error(w, http.StatusNotFound, "AGENT_NOT_FOUND", "agent not found", nil)
	case errors.Is(err, ErrForbidden):
		response.Error(w, http.StatusForbidden, "NOT_AN_ADMIN", err.Error(), nil)
	case errors.Is(err, ErrInvalid):
		response.Error(w, http.StatusBadRequest, "INVALID_AGENT", err.Error(), nil)
	case errors.Is(err, ErrNameTaken):
		response.Error(w, http.StatusConflict, "NAME_TAKEN", err.Error(), nil)
	case errors.Is(err, ErrNotActive):
		response.Error(w, http.StatusConflict, "AGENT_NOT_ACTIVE", err.Error(), nil)
	case errors.Is(err, ErrLaunchDenied), errors.Is(err, ErrNotLaunchable):
		response.Error(w, http.StatusForbidden, "POLICY_DENIED", err.Error(), nil)
	default:
		response.Error(w, http.StatusInternalServerError, "INTERNAL_ERROR", "could not process the agent", nil)
	}
}
