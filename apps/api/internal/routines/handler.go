package routines

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"time"

	"company-brain/api/internal/infrastructure/database/postgres"
	"company-brain/api/internal/shared/response"
	"company-brain/api/internal/shared/types"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

// Handler serves /routines.
type Handler struct{ svc *Service }

func NewHandler(svc *Service) *Handler { return &Handler{svc: svc} }

func (h *Handler) RegisterRoutes(r chi.Router) {
	r.Get("/", h.List)
	r.Post("/", h.Create)
	r.Get("/history", h.History)
	r.Get("/calendar", h.Calendar)
	r.Get("/{id}", h.Get)
	r.Put("/{id}", h.Update)
	r.Delete("/{id}", h.Delete)
	r.Post("/{id}/pause", h.pause(true))
	r.Post("/{id}/resume", h.pause(false))
	r.Post("/{id}/run", h.RunNow)
	r.Get("/{id}/runs", h.Runs)
}

func actor(w http.ResponseWriter, r *http.Request) (Actor, bool) {
	rc := types.FromContext(r.Context())
	if rc == nil || rc.Identity == nil {
		response.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "authenticated user required", nil)
		return Actor{}, false
	}
	a := Actor{OrgID: rc.Identity.OrganizationID, UserID: rc.Identity.UserID}
	if len(rc.Identity.Roles) > 0 {
		a.Role = rc.Identity.Roles[0].Name
	}
	return a, true
}

func idParam(w http.ResponseWriter, r *http.Request) (uuid.UUID, bool) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_ID", "invalid id", nil)
		return uuid.Nil, false
	}
	return id, true
}

func writeErr(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, ErrForbidden):
		response.Error(w, http.StatusForbidden, "FORBIDDEN", err.Error(), nil)
	case errors.Is(err, ErrNotFound):
		response.Error(w, http.StatusNotFound, "NOT_FOUND", err.Error(), nil)
	case errors.Is(err, ErrInvalid):
		response.Error(w, http.StatusBadRequest, "INVALID_ROUTINE", err.Error(), nil)
	default:
		response.Error(w, http.StatusInternalServerError, "INTERNAL", "something went wrong", nil)
	}
}

// view adds what the caller may do.
type view struct {
	*Routine
	CanChange bool `json:"can_change"`
}

func (h *Handler) List(w http.ResponseWriter, r *http.Request) {
	a, ok := actor(w, r)
	if !ok {
		return
	}
	rs, err := h.svc.List(r.Context(), a.OrgID)
	if err != nil {
		writeErr(w, err)
		return
	}
	out := make([]view, 0, len(rs))
	for _, x := range rs {
		out = append(out, view{x, a.canChange(x)})
	}
	response.JSON(w, http.StatusOK, out, nil)
}

func (h *Handler) Get(w http.ResponseWriter, r *http.Request) {
	a, ok := actor(w, r)
	if !ok {
		return
	}
	id, ok := idParam(w, r)
	if !ok {
		return
	}
	x, err := h.svc.Get(r.Context(), a.OrgID, id)
	if err != nil {
		writeErr(w, err)
		return
	}
	response.JSON(w, http.StatusOK, view{x, a.canChange(x)}, nil)
}

func decode(w http.ResponseWriter, r *http.Request) (Input, bool) {
	var in Input
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 32<<10)).Decode(&in); err != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_REQUEST", "invalid body", nil)
		return in, false
	}
	return in, true
}

func (h *Handler) Create(w http.ResponseWriter, r *http.Request) {
	a, ok := actor(w, r)
	if !ok {
		return
	}
	in, ok := decode(w, r)
	if !ok {
		return
	}
	x, err := h.svc.Create(r.Context(), a, in)
	if err != nil {
		writeErr(w, err)
		return
	}
	response.JSON(w, http.StatusCreated, view{x, true}, nil)
}

func (h *Handler) Update(w http.ResponseWriter, r *http.Request) {
	a, ok := actor(w, r)
	if !ok {
		return
	}
	id, ok := idParam(w, r)
	if !ok {
		return
	}
	in, ok := decode(w, r)
	if !ok {
		return
	}
	x, err := h.svc.Update(r.Context(), a, id, in)
	if err != nil {
		writeErr(w, err)
		return
	}
	response.JSON(w, http.StatusOK, view{x, true}, nil)
}

func (h *Handler) pause(paused bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		a, ok := actor(w, r)
		if !ok {
			return
		}
		id, ok := idParam(w, r)
		if !ok {
			return
		}
		x, err := h.svc.SetPaused(r.Context(), a, id, paused)
		if err != nil {
			writeErr(w, err)
			return
		}
		response.JSON(w, http.StatusOK, view{x, true}, nil)
	}
}

func (h *Handler) Delete(w http.ResponseWriter, r *http.Request) {
	a, ok := actor(w, r)
	if !ok {
		return
	}
	id, ok := idParam(w, r)
	if !ok {
		return
	}
	if err := h.svc.Delete(r.Context(), a, id); err != nil {
		writeErr(w, err)
		return
	}
	response.JSON(w, http.StatusOK, map[string]string{"status": "deleted"}, nil)
}

func (h *Handler) RunNow(w http.ResponseWriter, r *http.Request) {
	a, ok := actor(w, r)
	if !ok {
		return
	}
	id, ok := idParam(w, r)
	if !ok {
		return
	}
	run, err := h.svc.RunNow(r.Context(), a, id)
	if err != nil {
		writeErr(w, err)
		return
	}
	response.JSON(w, http.StatusAccepted, run, nil)
}

func (h *Handler) Runs(w http.ResponseWriter, r *http.Request) {
	a, ok := actor(w, r)
	if !ok {
		return
	}
	id, ok := idParam(w, r)
	if !ok {
		return
	}
	runs, err := h.svc.Runs(r.Context(), a.OrgID, id)
	if err != nil {
		writeErr(w, err)
		return
	}
	response.JSON(w, http.StatusOK, runs, nil)
}

// OrgLister lists workspaces for the scheduler.
type OrgLister func(ctx context.Context) ([]uuid.UUID, error)

// Leader gates the scheduler to one replica per tick (cluster.Leader).
type Leader interface {
	DoIfLeader(ctx context.Context, key int64, fn func())
}

// RunScheduler ticks every interval until ctx ends. Each tick runs on the
// replica holding the routines lock; each slot is still claimed exactly
// once in the database, so a lost lock can't double-fire.
func (s *Service) RunScheduler(ctx context.Context, orgs OrgLister, leader Leader, key int64, every time.Duration) {
	t := time.NewTicker(every)
	defer t.Stop()
	for {
		leader.DoIfLeader(ctx, key, func() {
			ids, err := orgs(ctx)
			if err != nil {
				s.log.Warn("routines: list workspaces", "error", err)
				return
			}
			for _, id := range ids {
				s.Tick(postgres.WithOrgID(ctx, id), id)
			}
		})
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}

// PGNotifier writes in-app notifications.
type PGNotifier struct{ pool Pool }

func NewPGNotifier(pool Pool) *PGNotifier { return &PGNotifier{pool: pool} }

func (n *PGNotifier) Notify(ctx context.Context, orgID, userID uuid.UUID, title, message string) error {
	ctx = postgres.ScopeToOrg(ctx, orgID)
	_, err := n.pool.Exec(ctx, `INSERT INTO notifications (user_id, title, message) VALUES ($1, $2, $3)`, userID, title, message)
	return err
}

// PGAudit writes routine events to audit_logs.
type PGAudit struct{ pool Pool }

func NewPGAudit(pool Pool) *PGAudit { return &PGAudit{pool: pool} }

func (a *PGAudit) Write(ctx context.Context, orgID, userID uuid.UUID, act, resourceID string, details map[string]any) error {
	ctx = postgres.ScopeToOrg(ctx, orgID)
	body, _ := json.Marshal(details)
	outcome := "success"
	if act == "routine.run_failed" {
		outcome = "failure"
	}
	_, err := a.pool.Exec(ctx, `INSERT INTO audit_logs (org_id, user_id, actor_name, action, resource_type, resource_id, outcome, after_state)
		VALUES ($1,$2,$3,$4,'routine',$5,$6,$7)`, orgID, userID, userID.String(), act, resourceID, outcome, body)
	return err
}
