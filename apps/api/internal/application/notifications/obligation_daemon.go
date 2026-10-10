package notifications

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"time"

	"company-brain/api/internal/infrastructure/database/postgres"
	"github.com/google/uuid"
)

// ObligationDaemon periodically checks commitments in what_i_promised memory
// records that are due soon (within 60m) or overdue and alerts the user.
type ObligationDaemon struct {
	pg     *postgres.Client
	log    *slog.Logger
	ticker *time.Ticker
	stop   chan struct{}
}

func NewObligationDaemon(pg *postgres.Client, log *slog.Logger) *ObligationDaemon {
	return &ObligationDaemon{
		pg:   pg,
		log:  log,
		stop: make(chan struct{}),
	}
}

func (d *ObligationDaemon) Start() {
	d.ticker = time.NewTicker(60 * time.Second)
	go func() {
		for {
			select {
			case <-d.stop:
				return
			case <-d.ticker.C:
				ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
				n, err := d.CheckAndAlert(ctx)
				cancel()
				if err != nil {
					d.log.Warn("obligation daemon check failed", slog.Any("error", err))
				} else if n > 0 {
					d.log.Info("obligation daemon alerted due obligations", slog.Int("count", n))
				}
			}
		}
	}()
}

func (d *ObligationDaemon) Stop() {
	if d.ticker != nil {
		d.ticker.Stop()
	}
	close(d.stop)
}

type commitmentPayload struct {
	ID        string `json:"id"`
	Text      string `json:"text"`
	Due       string `json:"due"`
	Status    string `json:"status"`
	AlertedAt string `json:"alerted_at,omitempty"`
}

// CheckAndAlert checks unalerted commitments due within 60 minutes and
// notifies the person who made each promise. memory_records is under
// row-level security, so workspaces are checked one at a time.
func (d *ObligationDaemon) CheckAndAlert(ctx context.Context) (int, error) {
	orgRows, err := d.pg.Pool.Query(ctx, `SELECT id FROM organizations WHERE deleted_at IS NULL`)
	if err != nil {
		return 0, err
	}
	var orgIDs []uuid.UUID
	for orgRows.Next() {
		var id uuid.UUID
		if orgRows.Scan(&id) == nil {
			orgIDs = append(orgIDs, id)
		}
	}
	orgRows.Close()

	total := 0
	for _, orgID := range orgIDs {
		if ctx.Err() != nil {
			return total, ctx.Err()
		}
		n, err := d.checkOrg(postgres.WithOrgID(ctx, orgID), orgID)
		if err != nil {
			return total, err
		}
		total += n
	}
	return total, nil
}

func (d *ObligationDaemon) checkOrg(ctx context.Context, orgID uuid.UUID) (int, error) {
	rows, err := d.pg.Pool.Query(ctx, `
		SELECT m.id, m.org_id, m.key, m.value, m.owner_id AS target_user_id
		FROM memory_records m
		WHERE m.org_id = $1
		  AND (m.category = 'what_i_promised' OR m.key LIKE 'commitment:%')
		  AND m.owner_id IS NOT NULL
		ORDER BY m.created_at DESC
		LIMIT 100`, orgID)
	if err != nil {
		return 0, err
	}
	defer rows.Close()

	type dueCandidate struct {
		recordID   uuid.UUID
		targetUser *uuid.UUID
		key        string
		val        commitmentPayload
		rawJSON    map[string]interface{}
	}

	now := time.Now().UTC()
	candidates := make([]dueCandidate, 0)

	for rows.Next() {
		var recID uuid.UUID
		var orgID uuid.UUID
		var key string
		var rawBytes []byte
		var targetUserID *uuid.UUID
		if err := rows.Scan(&recID, &orgID, &key, &rawBytes, &targetUserID); err != nil {
			continue
		}

		var cp commitmentPayload
		if err := json.Unmarshal(rawBytes, &cp); err != nil || cp.Due == "" || cp.Status != "pending" || cp.AlertedAt != "" {
			continue
		}

		dueTime, parseErr := time.Parse(time.RFC3339, cp.Due)
		if parseErr != nil {
			continue
		}

		// Alert if due within 60m or overdue by up to 24h
		if dueTime.Before(now.Add(60*time.Minute)) && dueTime.After(now.Add(-24*time.Hour)) {
			var rawMap map[string]interface{}
			_ = json.Unmarshal(rawBytes, &rawMap)
			candidates = append(candidates, dueCandidate{
				recordID:   recID,
				targetUser: targetUserID,
				key:        key,
				val:        cp,
				rawJSON:    rawMap,
			})
		}
	}

	alerted := 0
	for _, c := range candidates {
		if c.targetUser == nil {
			continue
		}

		title := "Pending Obligation Due"
		msg := fmt.Sprintf("You promised: %q — due at %s.", c.val.Text, c.val.Due)

		if _, err := d.pg.Pool.Exec(ctx, `
			INSERT INTO notifications (user_id, title, message)
			VALUES ($1, $2, $3)`,
			*c.targetUser, title, msg); err != nil {
			continue
		}

		if c.rawJSON == nil {
			c.rawJSON = make(map[string]interface{})
		}
		c.rawJSON["alerted_at"] = now.Format(time.RFC3339)
		updatedBytes, _ := json.Marshal(c.rawJSON)

		_, _ = d.pg.Pool.Exec(ctx, `
			UPDATE memory_records SET value = $1 WHERE id = $2 AND org_id = $3`,
			updatedBytes, c.recordID, orgID)

		alerted++
	}

	return alerted, nil
}
