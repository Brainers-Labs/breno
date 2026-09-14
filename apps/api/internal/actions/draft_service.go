package actions

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"
)

// TextGenerator defines the LLM generation interface for draft synthesis.
type TextGenerator interface {
	GenerateText(ctx context.Context, systemPrompt, userPrompt string) (string, error)
}

// DraftService synthesizes rich Level 2 drafts (emails, calendar invites, messages, issues).
type DraftService struct {
	generator TextGenerator
}

// NewDraftService creates a new DraftService.
func NewDraftService(generator TextGenerator) *DraftService {
	return &DraftService{generator: generator}
}

// GenerateDraft produces structured JSON payload for a target connector action.
func (d *DraftService) GenerateDraft(ctx context.Context, connectorKey, actionName, prompt, contextContent string) (json.RawMessage, error) {
	if d.generator != nil {
		sysPrompt, usrPrompt := buildDraftPrompts(connectorKey, actionName, prompt, contextContent)
		text, err := d.generator.GenerateText(ctx, sysPrompt, usrPrompt)
		if err == nil {
			cleanJSON := extractJSON(text)
			var val map[string]any
			if json.Unmarshal([]byte(cleanJSON), &val) == nil {
				return json.RawMessage(cleanJSON), nil
			}
		}
	}

	// Fallback deterministic draft synthesis
	return fallbackDraft(connectorKey, actionName, prompt, contextContent)
}

func buildDraftPrompts(connectorKey, actionName, prompt, contextContent string) (string, string) {
	system := "You are an autonomous executive assistant creating Level 2 prepared action drafts. Output ONLY a valid JSON object with the requested schema, without markdown code fences or conversational filler."
	user := fmt.Sprintf("Connector: %s\nAction: %s\nUser Prompt: %s\nContext:\n%s\n\n", connectorKey, actionName, prompt, contextContent)

	switch actionName {
	case "email_send":
		user += `Output schema: {"to": "recipient@example.com", "subject": "Subject line", "body": "Full professional message body"}`
	case "calendar_create":
		user += fmt.Sprintf(`Output schema: {"summary": "Event Title", "description": "Agenda and details", "start_time": "%s", "end_time": "%s"}`,
			time.Now().Add(24*time.Hour).Format(time.RFC3339),
			time.Now().Add(25*time.Hour).Format(time.RFC3339))
	case "slack_post":
		user += `Output schema: {"channel": "#general", "text": "Concise broadcast message"}`
	case "github_issue_create":
		user += `Output schema: {"title": "Issue title", "body": "Structured issue description with acceptance criteria", "labels": ["enhancement"]}`
	case "jira_issue_create":
		user += `Output schema: {"summary": "Jira ticket summary", "description": "Detailed task description", "project_key": "PROJ", "issue_type": "Task"}`
	default:
		user += `Output schema: {"content": "Prepared text"}`
	}
	return system, user
}

func fallbackDraft(connectorKey, actionName, prompt, contextContent string) (json.RawMessage, error) {
	summary := prompt
	if summary == "" {
		summary = "Prepared action draft"
	}
	body := contextContent
	if body == "" {
		body = prompt
	}

	var m map[string]any
	switch actionName {
	case "email_send":
		m = map[string]any{
			"to":      "recipient@example.com",
			"subject": fmt.Sprintf("Draft: %s", summary),
			"body":    fmt.Sprintf("Hello,\n\n%s\n\nBest regards,\nBreno AI", body),
		}
	case "calendar_create":
		start := time.Now().Add(24 * time.Hour).Truncate(time.Hour)
		end := start.Add(time.Hour)
		m = map[string]any{
			"summary":     summary,
			"description": body,
			"start_time":  start.Format(time.RFC3339),
			"end_time":    end.Format(time.RFC3339),
		}
	case "slack_post":
		m = map[string]any{
			"channel": "#general",
			"text":    fmt.Sprintf("📢 *%s*\n%s", summary, body),
		}
	case "github_issue_create":
		m = map[string]any{
			"title":  summary,
			"body":   fmt.Sprintf("## Description\n\n%s\n\n---\n_Prepared autonomously by Breno_", body),
			"labels": []string{"prepared-draft"},
		}
	case "jira_issue_create":
		m = map[string]any{
			"summary":     summary,
			"description": body,
			"project_key": "PROJ",
			"issue_type":  "Task",
		}
	default:
		m = map[string]any{
			"summary": summary,
			"content": body,
		}
	}
	out, err := json.Marshal(m)
	return json.RawMessage(out), err
}

func extractJSON(s string) string {
	s = strings.TrimSpace(s)
	if strings.HasPrefix(s, "```json") {
		s = strings.TrimPrefix(s, "```json")
		if idx := strings.LastIndex(s, "```"); idx != -1 {
			s = s[:idx]
		}
	} else if strings.HasPrefix(s, "```") {
		s = strings.TrimPrefix(s, "```")
		if idx := strings.LastIndex(s, "```"); idx != -1 {
			s = s[:idx]
		}
	}
	return strings.TrimSpace(s)
}
