package assistant

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	aiProviders "company-brain/api/internal/ai/providers"
	"company-brain/api/internal/application/calendar"
	"company-brain/api/internal/infrastructure/database/postgres"
	"company-brain/api/internal/intelligence/memory/commitment"
	"github.com/google/uuid"
)

type BriefingEvent struct {
	ID         string    `json:"id"`
	Title      string    `json:"title"`
	StartTime  time.Time `json:"start_time"`
	EndTime    time.Time `json:"end_time"`
	Location   string    `json:"location,omitempty"`
	MeetingURL string    `json:"meeting_url,omitempty"`
	Attendees  []string  `json:"attendees"`
}

type BriefingObligation struct {
	ID         string `json:"id"`
	Text       string `json:"text"`
	Due        string `json:"due,omitempty"`
	ArtifactID string `json:"artifact_id,omitempty"`
	Overdue    bool   `json:"overdue"`
}

type DailyBriefing struct {
	Date             string               `json:"date"`
	Greeting         string               `json:"greeting"`
	ExecutiveSummary string               `json:"executive_summary"`
	Schedule         []BriefingEvent      `json:"schedule"`
	Obligations      []BriefingObligation `json:"obligations"`
	RecentDecisions  []string             `json:"recent_decisions"`
	ActiveFocus      []string             `json:"active_focus"`
	GeneratedAt      time.Time            `json:"generated_at"`
}

type BriefingService struct {
	pg          *postgres.Client
	calSvc      *calendar.Service
	recaller    commitment.Recaller
	finder      commitment.ArtifactFinder
	provider    aiProviders.ModelProvider
}

func NewBriefingService(
	pg *postgres.Client,
	calSvc *calendar.Service,
	recaller commitment.Recaller,
	finder commitment.ArtifactFinder,
	provider aiProviders.ModelProvider,
) *BriefingService {
	return &BriefingService{
		pg:       pg,
		calSvc:   calSvc,
		recaller: recaller,
		finder:   finder,
		provider: provider,
	}
}

// GetOrSynthesizeDailyBriefing returns a cached briefing or synthesizes a new one.
func (s *BriefingService) GetOrSynthesizeDailyBriefing(ctx context.Context, orgID, userID uuid.UUID, date time.Time, force bool) (*DailyBriefing, error) {
	dateStr := date.Format("2006-01-02")

	// 1. Check cache if not forcing refresh
	if !force {
		var payloadBytes []byte
		err := s.pg.Pool.QueryRow(ctx, `
			SELECT payload FROM daily_briefings
			WHERE user_id = $1 AND org_id = $3 AND briefing_date = $2`, userID, dateStr, orgID).Scan(&payloadBytes)
		if err == nil && len(payloadBytes) > 0 {
			var cached DailyBriefing
			if jsonErr := json.Unmarshal(payloadBytes, &cached); jsonErr == nil {
				return &cached, nil
			}
		}
	}

	// 2. Fetch today's calendar events
	var events []calendar.CalendarEvent
	if s.calSvc != nil {
		events, _ = s.calSvc.ListEventsForDay(ctx, orgID, userID, date)
	}

	briefingEvents := make([]BriefingEvent, 0, len(events))
	for _, e := range events {
		briefingEvents = append(briefingEvents, BriefingEvent{
			ID:         e.ID,
			Title:      e.Title,
			StartTime:  e.StartTime,
			EndTime:    e.EndTime,
			Location:   e.Location,
			MeetingURL: e.MeetingURL,
			Attendees:  e.Attendees,
		})
	}

	// 3. Fetch due/overdue commitments (horizon 24 hours)
	var obligations []BriefingObligation
	if s.recaller != nil {
		dueItems, _ := commitment.ResurfaceWithArtifact(ctx, s.recaller, orgID, userID, date, 24*time.Hour, s.finder)
		now := time.Now().UTC()
		for _, item := range dueItems {
			overdue := false
			dueStr := ""
			if item.DueAt != nil {
				dueStr = item.DueAt.Format(time.RFC3339)
				if item.DueAt.Before(now) {
					overdue = true
				}
			}
			artID := ""
			if item.ArtifactID != nil {
				artID = *item.ArtifactID
			}
			obligations = append(obligations, BriefingObligation{
				ID:         item.ID,
				Text:       item.Text,
				Due:        dueStr,
				ArtifactID: artID,
				Overdue:    overdue,
			})
		}
	}

	// 4. Fetch recent decisions (what_happened)
	recentDecisions := make([]string, 0)
	decRows, err := s.pg.Pool.Query(ctx, `
		SELECT value FROM memory_records
		WHERE (category = 'what_happened' OR key LIKE 'meeting:decision:%')
		  AND org_id = $1
		  AND (scope <> 'private' OR owner_id = $2)
		ORDER BY created_at DESC LIMIT 5`, orgID, userID)
	if err == nil {
		defer decRows.Close()
		for decRows.Next() {
			var vBytes []byte
			if scanErr := decRows.Scan(&vBytes); scanErr == nil {
				var data map[string]interface{}
				if json.Unmarshal(vBytes, &data) == nil {
					if dec, ok := data["decision"].(string); ok && dec != "" {
						recentDecisions = append(recentDecisions, dec)
					}
				}
			}
		}
	}

	// 5. Fetch active projects & goals (what_im_doing)
	activeFocus := make([]string, 0)
	focusRows, err := s.pg.Pool.Query(ctx, `
		SELECT key, value FROM memory_records
		WHERE category = 'what_im_doing' AND org_id = $1
		  AND (scope <> 'private' OR owner_id = $2)
		ORDER BY created_at DESC LIMIT 5`, orgID, userID)
	if err == nil {
		defer focusRows.Close()
		for focusRows.Next() {
			var k string
			var vBytes []byte
			if scanErr := focusRows.Scan(&k, &vBytes); scanErr == nil {
				var data map[string]interface{}
				if json.Unmarshal(vBytes, &data) == nil {
					if goal, ok := data["goal"].(string); ok && goal != "" {
						activeFocus = append(activeFocus, goal)
					} else if text, ok := data["text"].(string); ok && text != "" {
						activeFocus = append(activeFocus, text)
					}
				}
			}
		}
	}

	// 6. Synthesize executive greeting & summary via LLM
	greeting, summary := s.synthesizeSummary(ctx, date, briefingEvents, obligations, recentDecisions, activeFocus)

	briefing := &DailyBriefing{
		Date:             dateStr,
		Greeting:         greeting,
		ExecutiveSummary: summary,
		Schedule:         briefingEvents,
		Obligations:      obligations,
		RecentDecisions:  recentDecisions,
		ActiveFocus:      activeFocus,
		GeneratedAt:      time.Now().UTC(),
	}

	// 7. Upsert into cache table
	payloadJSON, _ := json.Marshal(briefing)
	now := time.Now().UTC()
	_, _ = s.pg.Pool.Exec(ctx, `
		INSERT INTO daily_briefings (id, org_id, user_id, briefing_date, greeting, summary, payload, created_at, updated_at)
		VALUES (gen_random_uuid(), $1, $2, $3, $4, $5, $6, $7, $7)
		ON CONFLICT (org_id, user_id, briefing_date) DO UPDATE SET
			greeting = EXCLUDED.greeting,
			summary = EXCLUDED.summary,
			payload = EXCLUDED.payload,
			updated_at = EXCLUDED.updated_at`,
		orgID, userID, dateStr, greeting, summary, payloadJSON, now)

	return briefing, nil
}

func (s *BriefingService) synthesizeSummary(
	ctx context.Context,
	date time.Time,
	events []BriefingEvent,
	obligations []BriefingObligation,
	decisions []string,
	focus []string,
) (string, string) {
	hour := date.Hour()
	timeGreeting := "Good morning"
	if hour >= 12 && hour < 17 {
		timeGreeting = "Good afternoon"
	} else if hour >= 17 {
		timeGreeting = "Good evening"
	}

	defaultGreeting := timeGreeting

	var summaryParts []string
	if len(events) == 0 {
		summaryParts = append(summaryParts, "Your calendar is clear today with no scheduled meetings.")
	} else {
		summaryParts = append(summaryParts, fmt.Sprintf("You have %d scheduled events today, beginning with %s at %s.",
			len(events), events[0].Title, events[0].StartTime.Format("3:04 PM")))
	}

	if len(obligations) == 0 {
		summaryParts = append(summaryParts, "You have no outstanding obligations due today.")
	} else {
		summaryParts = append(summaryParts, fmt.Sprintf("You have %d pending commitments requiring attention.", len(obligations)))
	}

	if len(decisions) > 0 {
		summaryParts = append(summaryParts, fmt.Sprintf("Key recent takeaway: %s", decisions[0]))
	}

	fallbackSummary := strings.Join(summaryParts, " ")

	// Nothing to synthesize: an LLM asked to summarize an empty day pads it
	// with filler, so state the facts instead.
	if s.provider == nil || (len(events) == 0 && len(obligations) == 0 && len(decisions) == 0 && len(focus) == 0) {
		return defaultGreeting, fallbackSummary
	}

	// Prepare LLM synthesis prompt
	sysPrompt := `You are Breno, the person's organizational memory layer. Write today's briefing from ONLY the facts provided: schedule, due commitments, recent decisions and active focus.
Rules: a short greeting (no emoji); an executive_summary of at most 3 plain sentences that names what matters most today and anything overdue; no motivational language, no advice that isn't grounded in the facts, and never invent meetings, people or commitments.
Respond with ONLY JSON: {"greeting": string, "executive_summary": string}`

	ingredients := map[string]interface{}{
		"date":            date.Format("Monday, January 2, 2006"),
		"meetings_count": len(events),
		"meetings":        events,
		"commitments":     obligations,
		"recent_context":  decisions,
		"active_focus":    focus,
	}
	userPromptBytes, _ := json.Marshal(ingredients)

	resp, err := s.provider.Generate(ctx, aiProviders.GenerateRequest{
		SystemPrompt: sysPrompt,
		UserPrompt:   string(userPromptBytes),
		MaxTokens:    300,
		Temperature:  0.2,
		JSONMode:     true,
	})
	if err != nil {
		return defaultGreeting, fallbackSummary
	}

	var extraction struct {
		Greeting string `json:"greeting"`
		Summary  string `json:"executive_summary"`
	}
	clean := strings.TrimSpace(resp.Content)
	clean = strings.TrimPrefix(clean, "```json")
	clean = strings.TrimPrefix(clean, "```")
	clean = strings.TrimSuffix(clean, "```")

	if jsonErr := json.Unmarshal([]byte(strings.TrimSpace(clean)), &extraction); jsonErr == nil {
		if extraction.Greeting != "" && extraction.Summary != "" {
			return extraction.Greeting, extraction.Summary
		}
	}

	return defaultGreeting, fallbackSummary
}
