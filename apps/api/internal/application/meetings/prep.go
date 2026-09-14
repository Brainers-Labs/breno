package meetings

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
)

type PreMeetingDossier struct {
	EventTitle         string                   `json:"event_title"`
	StartTime          *time.Time               `json:"start_time,omitempty"`
	Attendees          []string                 `json:"attendees"`
	RelevantMeetings   []RelevantMeetingSummary `json:"relevant_meetings"`
	OpenActionItems    []ActionItem             `json:"open_action_items"`
	TalkingPoints      []string                 `json:"talking_points"`
}

type RelevantMeetingSummary struct {
	ID        string    `json:"id"`
	Title     string    `json:"title"`
	Summary   string    `json:"summary"`
	Decisions []string  `json:"decisions"`
	CreatedAt time.Time `json:"created_at"`
}

// GeneratePreMeetingDossier finds relevant context and past meetings for an upcoming meeting.
func (s *Service) GeneratePreMeetingDossier(ctx context.Context, orgID uuid.UUID, title string, attendees []string, startTime *time.Time) (*PreMeetingDossier, error) {
	dossier := &PreMeetingDossier{
		EventTitle:       title,
		StartTime:        startTime,
		Attendees:        attendees,
		RelevantMeetings: make([]RelevantMeetingSummary, 0),
		OpenActionItems:  make([]ActionItem, 0),
		TalkingPoints:    make([]string, 0),
	}

	// 1. Search recent meetings matching title keywords
	keywords := strings.Fields(strings.ToLower(title))
	var searchPattern string
	if len(keywords) > 0 {
		searchPattern = "%" + keywords[0] + "%"
	} else {
		searchPattern = "%"
	}

	rows, err := s.pg.Pool.Query(ctx, `
		SELECT id, title, summary, decisions, created_at
		FROM meetings
		WHERE org_id = $1 AND (LOWER(title) LIKE $2 OR LOWER(transcript) LIKE $2)
		ORDER BY created_at DESC
		LIMIT 3`, orgID, searchPattern)
	if err == nil {
		defer rows.Close()
		for rows.Next() {
			var r RelevantMeetingSummary
			var decisionsJSON []byte
			if scanErr := rows.Scan(&r.ID, &r.Title, &r.Summary, &decisionsJSON, &r.CreatedAt); scanErr == nil {
				_ = json.Unmarshal(decisionsJSON, &r.Decisions)
				dossier.RelevantMeetings = append(dossier.RelevantMeetings, r)
			}
		}
	}

	// 2. Fetch open action items across the org
	aiRows, err := s.pg.Pool.Query(ctx, `
		SELECT id, text, owner, status
		FROM meeting_action_items
		WHERE org_id = $1 AND status = 'open'
		ORDER BY created_at DESC
		LIMIT 5`, orgID)
	if err == nil {
		defer aiRows.Close()
		for aiRows.Next() {
			var ai ActionItem
			var owner *string
			if scanErr := aiRows.Scan(&ai.ID, &ai.Text, &owner, &ai.Status); scanErr == nil {
				if owner != nil {
					ai.Owner = *owner
				}
				dossier.OpenActionItems = append(dossier.OpenActionItems, ai)
			}
		}
	}

	// 3. Generate suggested talking points based on open items and context
	if len(dossier.OpenActionItems) > 0 {
		dossier.TalkingPoints = append(dossier.TalkingPoints,
			fmt.Sprintf("Review pending action item: %s (%s)", dossier.OpenActionItems[0].Text, dossier.OpenActionItems[0].Owner))
	}
	if len(dossier.RelevantMeetings) > 0 && len(dossier.RelevantMeetings[0].Decisions) > 0 {
		dossier.TalkingPoints = append(dossier.TalkingPoints,
			fmt.Sprintf("Follow up on previous decision: %s", dossier.RelevantMeetings[0].Decisions[0]))
	}
	dossier.TalkingPoints = append(dossier.TalkingPoints, "Align on target milestones and ownership for next sprint deliverables.")

	return dossier, nil
}
