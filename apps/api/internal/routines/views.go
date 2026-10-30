package routines

import (
	"context"
	"net/http"
	"time"

	"company-brain/api/internal/infrastructure/database/postgres"
	"company-brain/api/internal/shared/response"

	"github.com/google/uuid"
)

// HistoryRun is a run with its routine's name, for the workspace-wide
// History view.
type HistoryRun struct {
	Run
	RoutineName string `json:"routine_name"`
	AgentName   string `json:"agent_name"`
}

// History returns the workspace's routine runs, newest first.
func (r *Repository) History(ctx context.Context, orgID uuid.UUID, limit int) ([]*HistoryRun, error) {
	ctx = postgres.ScopeToOrg(ctx, orgID)
	rows, err := r.pool.Query(ctx, `SELECT x.id, x.routine_id, x.trigger, x.scheduled_for, x.status, x.task_id, x.workflow_run_id, x.summary,
		x.action_outcomes, x.error, x.started_at, x.finished_at, x.created_at, COALESCE(ro.name, ''), COALESCE(a.name, wt.name, '')
		FROM routine_runs x JOIN routines ro ON ro.id = x.routine_id
		LEFT JOIN agent_definitions a ON a.id = ro.agent_definition_id
		LEFT JOIN workflow_templates wt ON wt.id = ro.workflow_template_id
		WHERE x.org_id = $1 ORDER BY x.created_at DESC LIMIT $2`, orgID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []*HistoryRun{}
	for rows.Next() {
		var h HistoryRun
		x := &h.Run
		if err := rows.Scan(&x.ID, &x.RoutineID, &x.Trigger, &x.ScheduledFor, &x.Status, &x.TaskID, &x.WorkflowRunID, &x.Summary,
			&x.ActionOutcomes, &x.Error, &x.StartedAt, &x.FinishedAt, &x.CreatedAt, &h.RoutineName, &h.AgentName); err != nil {
			return nil, err
		}
		out = append(out, &h)
	}
	return out, rows.Err()
}

// Occurrence is one calendar entry: a past run or an upcoming slot.
type Occurrence struct {
	RoutineID   string    `json:"routine_id"`
	RoutineName string    `json:"routine_name"`
	AgentName   string    `json:"agent_name"`
	At          time.Time `json:"at"`
	Kind        string    `json:"kind"`   // run | scheduled
	Status      string    `json:"status"` // run status, or "scheduled"
	RunID       string    `json:"run_id,omitempty"`
}

const maxOccurrences = 1000

// Calendar lists past runs and upcoming slots between from and to.
func (s *Service) Calendar(ctx context.Context, orgID uuid.UUID, from, to time.Time) ([]Occurrence, error) {
	out := []Occurrence{}
	if repo, ok := s.store.(*Repository); ok {
		hist, err := repo.History(ctx, orgID, 2000)
		if err != nil {
			return nil, err
		}
		for _, h := range hist {
			at := h.ScheduledFor
			if at.Before(from) || at.After(to) {
				continue
			}
			out = append(out, Occurrence{RoutineID: h.RoutineID.String(), RoutineName: h.RoutineName, AgentName: h.AgentName,
				At: at, Kind: "run", Status: h.Status, RunID: h.ID.String()})
		}
	}
	list, err := s.store.List(ctx, orgID)
	if err != nil {
		return nil, err
	}
	now := time.Now()
	start := from
	if start.Before(now) {
		start = now
	}
	for _, r := range list {
		if r.Status != StatusActive {
			continue
		}
		c, err := r.Schedule.Compile()
		if err != nil {
			continue
		}
		for t := c.Next(start.Add(-time.Second)); !t.IsZero() && !t.After(to) && len(out) < maxOccurrences; t = c.Next(t) {
			name := r.AgentName
			if name == "" {
				name = r.WorkflowName
			}
			out = append(out, Occurrence{RoutineID: r.ID.String(), RoutineName: r.Name, AgentName: name,
				At: t, Kind: "scheduled", Status: "scheduled"})
		}
	}
	return out, nil
}

// History is the workspace-wide run history (History view).
func (h *Handler) History(w http.ResponseWriter, r *http.Request) {
	a, ok := actor(w, r)
	if !ok {
		return
	}
	repo, ok := h.svc.store.(*Repository)
	if !ok {
		response.JSON(w, http.StatusOK, []*HistoryRun{}, nil)
		return
	}
	out, err := repo.History(r.Context(), a.OrgID, 200)
	if err != nil {
		writeErr(w, err)
		return
	}
	response.JSON(w, http.StatusOK, out, nil)
}

// Calendar lists runs and upcoming slots in [from, to] (RFC 3339; defaults
// to this month and next).
func (h *Handler) Calendar(w http.ResponseWriter, r *http.Request) {
	a, ok := actor(w, r)
	if !ok {
		return
	}
	now := time.Now()
	from := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, time.UTC)
	to := from.AddDate(0, 2, 0)
	if v := r.URL.Query().Get("from"); v != "" {
		if t, err := time.Parse(time.RFC3339, v); err == nil {
			from = t
		}
	}
	if v := r.URL.Query().Get("to"); v != "" {
		if t, err := time.Parse(time.RFC3339, v); err == nil {
			to = t
		}
	}
	if to.Sub(from) > 100*24*time.Hour {
		to = from.Add(100 * 24 * time.Hour)
	}
	out, err := h.svc.Calendar(r.Context(), a.OrgID, from, to)
	if err != nil {
		writeErr(w, err)
		return
	}
	response.JSON(w, http.StatusOK, out, nil)
}
