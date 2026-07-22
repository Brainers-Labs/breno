package agents

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"company-brain/api/internal/agent/domain"
	"company-brain/api/internal/ai/providers"
	"company-brain/api/internal/application/notifications"
	"github.com/google/uuid"
)

// NotificationScheduler is the narrow slice of notifications.Service this
// agent needs — schedule a not-yet-due reminder. Narrowed to one method (not
// the concrete *notifications.Service type) so a test fake is trivial to
// write, while still matching *notifications.Service's real signature
// exactly (needed for it to satisfy this interface structurally).
type NotificationScheduler interface {
	Schedule(ctx context.Context, orgID, userID uuid.UUID, title, message string, dueAt time.Time) (*notifications.ScheduledNotification, error)
}

// NotificationAgent parses a goal like "remind me to call the vet tomorrow
// at 3pm" into a title/message/due-at, and schedules it. The actual firing
// happens later, asynchronously, via a separate background scheduler
// polling for due rows — this agent's own Execute call is quick and one-
// shot like every other agent task, not a long wait: an agent task has a
// bounded execution timeout (5 minutes, orchestrator.go), so waiting until
// the due time inside Execute would simply time out for anything more than
// a few minutes out.
type NotificationAgent struct {
	BaseAgent
	scheduler NotificationScheduler
}

func NewNotificationAgent(resolver LLMResolver, scheduler NotificationScheduler) *NotificationAgent {
	return &NotificationAgent{
		// The systemPrompt passed here is unused — this agent needs "the
		// current date/time" baked into its system prompt per call, so it
		// builds one dynamically in Execute instead (same reason ReportAgent's
		// research loop does; see that file's constructor comment).
		BaseAgent: newBase("NotificationAgent", "Reminder Scheduler", "", resolver, 300, 0.0, true),
		scheduler: scheduler,
	}
}

type notificationExtraction struct {
	Title   string `json:"title"`
	Message string `json:"message"`
	DueAt   string `json:"due_at"` // ISO 8601 UTC
	Error   string `json:"error,omitempty"`
}

func (a *NotificationAgent) Execute(ctx context.Context, task *domain.Task) (*domain.TaskResult, error) {
	start := time.Now()
	if task.UserID == nil {
		return &domain.TaskResult{Status: domain.StatusFailed, ErrorMsg: "could not determine which user to notify (no submitting user on this task)"}, nil
	}
	if a.resolver == nil {
		return &domain.TaskResult{Status: domain.StatusFailed, ErrorMsg: "no LLM resolver configured"}, nil
	}
	provider := a.resolver.For(ctx, task.OrgID, a.Name())

	now := time.Now().UTC()
	systemPrompt := fmt.Sprintf(
		"You extract a reminder from the user's goal. The current date and time is %s (UTC).\n"+
			`Respond with ONLY JSON: {"title": string, "message": string, "due_at": string}. `+
			"due_at MUST be an ISO 8601 timestamp in UTC (e.g. 2026-08-01T09:00:00Z), resolved relative to the "+
			"current date/time above — never a relative phrase like \"tomorrow\". If no specific time of day is "+
			"mentioned, use 09:00 UTC on the mentioned date. title is a short label (a few words); message is the "+
			"actual reminder text to show the user when it fires.\n"+
			`If the goal has no discernible future date or time at all, respond with {"error": "no date or time found in the goal"} instead.`,
		now.Format(time.RFC3339))

	resp, err := provider.Generate(ctx, providers.GenerateRequest{
		SystemPrompt: systemPrompt,
		UserPrompt:   task.Goal,
		MaxTokens:    300,
		Temperature:  0.0,
		JSONMode:     true,
	})
	if err != nil {
		return &domain.TaskResult{Status: domain.StatusFailed, ErrorMsg: err.Error(), DurationMS: int(time.Since(start).Milliseconds())}, nil
	}

	var extraction notificationExtraction
	cleaned := stripJSONFence(resp.Content)
	if jsonErr := json.Unmarshal([]byte(cleaned), &extraction); jsonErr != nil {
		return &domain.TaskResult{Status: domain.StatusFailed, ErrorMsg: "model did not return a valid extraction: " + jsonErr.Error() + " (raw: " + truncate(cleaned, 300) + ")", DurationMS: int(time.Since(start).Milliseconds())}, nil
	}
	if extraction.Error != "" {
		return &domain.TaskResult{Status: domain.StatusFailed, ErrorMsg: extraction.Error, DurationMS: int(time.Since(start).Milliseconds())}, nil
	}
	if strings.TrimSpace(extraction.Title) == "" || strings.TrimSpace(extraction.Message) == "" {
		return &domain.TaskResult{Status: domain.StatusFailed, ErrorMsg: "model did not return a usable title and message", DurationMS: int(time.Since(start).Milliseconds())}, nil
	}
	dueAt, parseErr := time.Parse(time.RFC3339, extraction.DueAt)
	if parseErr != nil {
		return &domain.TaskResult{Status: domain.StatusFailed, ErrorMsg: "model returned an unparseable due_at (" + extraction.DueAt + "): " + parseErr.Error(), DurationMS: int(time.Since(start).Milliseconds())}, nil
	}

	if a.scheduler == nil {
		return &domain.TaskResult{Status: domain.StatusFailed, ErrorMsg: "notification scheduling is not configured", DurationMS: int(time.Since(start).Milliseconds())}, nil
	}
	if _, err := a.scheduler.Schedule(ctx, task.OrgID, *task.UserID, extraction.Title, extraction.Message, dueAt); err != nil {
		return &domain.TaskResult{Status: domain.StatusFailed, ErrorMsg: "failed to schedule the reminder: " + err.Error(), DurationMS: int(time.Since(start).Milliseconds())}, nil
	}

	out, _ := json.Marshal(map[string]interface{}{
		"result": fmt.Sprintf("Reminder set: %q on %s.", extraction.Title, dueAt.Format("January 2, 2006 at 3:04 PM MST")),
		"title":  extraction.Title,
		"due_at": dueAt.Format(time.RFC3339),
	})
	return &domain.TaskResult{
		Status:     domain.StatusSucceeded,
		Outputs:    out,
		DurationMS: int(time.Since(start).Milliseconds()),
		Cost:       float64(resp.TotalTokens) / 1000.0 * 0.002,
	}, nil
}
