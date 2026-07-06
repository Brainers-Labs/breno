package events

import (
	"context"
	"log/slog"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

type TriggerRouter struct {
	db  *pgxpool.Pool
	log *slog.Logger
}

func NewTriggerRouter(db *pgxpool.Pool, log *slog.Logger) *TriggerRouter {
	return &TriggerRouter{
		db:  db,
		log: log,
	}
}

func (r *TriggerRouter) RouteEventTriggers(ctx context.Context, event *CloudEvent) {
	if r.db == nil {
		return
	}

	rows, err := r.db.Query(ctx, `
		SELECT id, name, event_type_pattern, agent_id, workflow_template_id
		FROM event_triggers
		WHERE org_id = $1 AND is_active = TRUE`, event.OrgID)
	if err != nil {
		r.log.Error("Failed to query event triggers", "error", err)
		return
	}
	defer rows.Close()

	for rows.Next() {
		var id uuid.UUID
		var name, pattern string
		var agentID, workflowTemplateID *uuid.UUID

		errScan := rows.Scan(&id, &name, &pattern, &agentID, &workflowTemplateID)
		if errScan == nil {
			matched := false
			if pattern == string(event.Type) {
				matched = true
			} else if strings.HasSuffix(pattern, "*") {
				prefix := strings.TrimSuffix(pattern, "*")
				if strings.HasPrefix(string(event.Type), prefix) {
					matched = true
				}
			}

			if matched {
				r.log.Info("Event matched trigger rule, executing target action",
					"rule_name", name,
					"event_type", event.Type,
				)
			}
		}
	}
}
