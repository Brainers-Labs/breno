package attention

import (
	"context"
	"strings"

	"company-brain/api/internal/workspace"

	"github.com/google/uuid"
)

// ScoreResult holds heuristic scores for vision §3.2 Layer 2 dimensions.
type ScoreResult struct {
	Importance       float64  `json:"importance"`
	Actionability    float64  `json:"actionability"`
	Relevance        float64  `json:"relevance"`
	IsTemporary      bool     `json:"is_temporary"`
	WorthRemembering bool     `json:"worth_remembering"`
	WorthReminding   bool     `json:"worth_reminding"`
	WorthActing      bool     `json:"worth_acting"`
	OverallScore     float64  `json:"overall_score"`
	Reasons          []string `json:"reasons"`
}

// Scorer scores an incoming captured event within a workspace boundary.
type Scorer interface {
	Score(ctx context.Context, ws workspace.Workspace, actorID uuid.UUID, event CapturedEvent) (ScoreResult, error)
}

// RuleScorer is a heuristic scorer — no LLM call, deterministic, testable.
type RuleScorer struct{}

func NewRuleScorer() *RuleScorer { return &RuleScorer{} }

func (s *RuleScorer) Score(_ context.Context, _ workspace.Workspace, _ uuid.UUID, event CapturedEvent) (ScoreResult, error) {
	if err := event.Validate(); err != nil {
		return ScoreResult{}, err
	}
	text := strings.ToLower(event.Title + " " + event.Content)
	r := ScoreResult{}
	reasons := []string{}

	r.Importance = scoreImportance(text, &reasons)
	r.Actionability = scoreActionability(text, &reasons)
	r.Relevance = scoreRelevance(text, &reasons)
	r.IsTemporary = isTemporary(text, &reasons)

	r.WorthRemembering = r.Importance >= 0.5 || r.Relevance >= 0.6
	r.WorthReminding = r.Actionability >= 0.6 && !r.IsTemporary
	r.WorthActing = r.Actionability >= 0.7 && r.Importance >= 0.5

	r.OverallScore = (r.Importance*0.4 + r.Actionability*0.35 + r.Relevance*0.25)
	if r.IsTemporary {
		r.OverallScore *= 0.7
	}
	r.Reasons = reasons
	return r, nil
}

func scoreImportance(text string, reasons *[]string) float64 {
	score := 0.3
	if containsAny(text, importantKeywords) {
		score += 0.4
		*reasons = append(*reasons, "contains important keywords")
	}
	if len(text) > 200 {
		score += 0.1
	}
	if strings.Contains(text, "urgent") || strings.Contains(text, "asap") || strings.Contains(text, "critical") {
		score += 0.2
		*reasons = append(*reasons, "urgent signal")
	}
	return clamp(score)
}

func scoreActionability(text string, reasons *[]string) float64 {
	score := 0.1
	if containsAny(text, actionableKeywords) {
		score += 0.5
		*reasons = append(*reasons, "contains actionable keywords")
	}
	if containsAny(text, deadlineKeywords) {
		score += 0.2
		*reasons = append(*reasons, "contains deadline signal")
	}
	if strings.Contains(text, "please") || strings.Contains(text, "could you") {
		score += 0.1
	}
	return clamp(score)
}

func scoreRelevance(text string, reasons *[]string) float64 {
	score := 0.3
	if containsAny(text, relevanceKeywords) {
		score += 0.3
		*reasons = append(*reasons, "personally relevant keywords")
	}
	if len(strings.Fields(text)) > 10 {
		score += 0.1
	}
	return clamp(score)
}

func isTemporary(text string, reasons *[]string) bool {
	if containsAny(text, temporaryKeywords) {
		*reasons = append(*reasons, "temporary signal")
		return true
	}
	return false
}

func containsAny(text string, keywords []string) bool {
	for _, k := range keywords {
		if strings.Contains(text, k) {
			return true
		}
	}
	return false
}

func clamp(v float64) float64 {
	if v > 1.0 {
		return 1.0
	}
	if v < 0 {
		return 0
	}
	return v
}

var importantKeywords = []string{
	"important", "priority", "decision", "deadline", "review",
	"approval", "budget", "strategy", "commitment", "promise",
}

var actionableKeywords = []string{
	"todo", "task", "remind", "follow up", "follow-up",
	"action", "schedule", "send", "reply", "review",
	"approve", "submit", "complete", "prepare", "draft",
}

var deadlineKeywords = []string{
	"deadline", "due", "by tomorrow", "by friday", "by monday",
	"eod", "end of day", "next week", "asap",
}

var relevanceKeywords = []string{
	"you", "your", "assigned to you", "for you", "personal",
	"meeting", "commitment", "follow-up", "your task",
}

var temporaryKeywords = []string{
	"temporary", "wip", "ignore", "fyi only",
	"just sharing", "no action needed",
}
