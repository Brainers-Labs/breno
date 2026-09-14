package commitment

import (
	"strings"
	"time"
)

// DetectCommitment returns true when text contains commitment language.
// Heuristic like Phase 2 RuleScorer, not LLM.
func DetectCommitment(text string) (bool, DueFrame) {
	lower := strings.ToLower(strings.TrimSpace(text))
	if lower == "" {
		return false, DueFrame{}
	}
	if containsNegative(lower) {
		return false, DueFrame{}
	}
	if !containsCommitment(lower) {
		return false, DueFrame{}
	}
	due := ParseDue(text, time.Now())
	return true, due
}

func containsCommitment(lower string) bool {
	for _, k := range commitmentKeywords {
		if strings.Contains(lower, k) {
			return true
		}
	}
	return false
}

func containsNegative(lower string) bool {
	for _, k := range negativeKeywords {
		if strings.Contains(lower, k) {
			return true
		}
	}
	return false
}

// ParseDue extracts deadline context from text relative to now.
func ParseDue(text string, now time.Time) DueFrame {
	lower := strings.ToLower(text)
	frame := DueFrame{}
	if d, ctx := parseTomorrow(lower, now); d != nil {
		frame.Due = d
		frame.Context = ctx
		return frame
	}
	if d, ctx := parseWeekday(lower, now); d != nil {
		frame.Due = d
		frame.Context = ctx
		return frame
	}
	if d, ctx := parseNextWeek(lower, now); d != nil {
		frame.Due = d
		frame.Context = ctx
		return frame
	}
	if d, ctx := parseEOD(lower, now); d != nil {
		frame.Due = d
		frame.Context = ctx
		return frame
	}
	if d, ctx := parseDueKeyword(lower, now); d != nil {
		frame.Due = d
		frame.Context = ctx
		return frame
	}
	return frame
}

func parseTomorrow(lower string, now time.Time) (*time.Time, string) {
	if strings.Contains(lower, "tomorrow") {
		t := time.Date(now.Year(), now.Month(), now.Day()+1, 9, 0, 0, 0, now.Location())
		return &t, "tomorrow"
	}
	return nil, ""
}

func parseNextWeek(lower string, now time.Time) (*time.Time, string) {
	if strings.Contains(lower, "next week") {
		t := now.Add(7 * 24 * time.Hour)
		tt := time.Date(t.Year(), t.Month(), t.Day(), 9, 0, 0, 0, t.Location())
		return &tt, "next week"
	}
	return nil, ""
}

func parseEOD(lower string, now time.Time) (*time.Time, string) {
	if strings.Contains(lower, "eod") || strings.Contains(lower, "end of day") {
		t := time.Date(now.Year(), now.Month(), now.Day(), 17, 0, 0, 0, now.Location())
		return &t, "eod"
	}
	return nil, ""
}

func parseDueKeyword(lower string, now time.Time) (*time.Time, string) {
	if strings.Contains(lower, "due") {
		t := time.Date(now.Year(), now.Month(), now.Day()+1, 9, 0, 0, 0, now.Location())
		return &t, "due"
	}
	return nil, ""
}

func parseWeekday(lower string, now time.Time) (*time.Time, string) {
	weekdays := map[string]time.Weekday{
		"monday": time.Monday, "tuesday": time.Tuesday, "wednesday": time.Wednesday,
		"thursday": time.Thursday, "friday": time.Friday, "saturday": time.Saturday, "sunday": time.Sunday,
	}
	for name, wd := range weekdays {
		if strings.Contains(lower, "by "+name) || strings.Contains(lower, name) {
			// Only treat as due if commitment context present
			if containsCommitment(lower) {
				d := nextWeekday(now, wd)
				return &d, "by " + name
			}
		}
	}
	return nil, ""
}

func nextWeekday(now time.Time, target time.Weekday) time.Time {
	daysAhead := (int(target) - int(now.Weekday()) + 7) % 7
	if daysAhead == 0 {
		daysAhead = 7
	}
	t := now.Add(time.Duration(daysAhead) * 24 * time.Hour)
	return time.Date(t.Year(), t.Month(), t.Day(), 9, 0, 0, 0, t.Location())
}

var commitmentKeywords = []string{
	"i'll",
	"i will",
	"promise to",
	"commit to",
	"send you",
	"deliver by",
	"will deliver",
	"will send",
	"i promise",
	"i commit",
	"commitment",
	"follow up",
	"follow-up",
	"send the",
	"deliver the",
	"ship by",
	"i'll send",
	"i'll share",
	"will share",
	"let me send",
	"let me prepare",
	"will prepare",
	"will review",
	"promise to review",
	"i'll review",
	"action item:",
	"todo:",
}

var negativeKeywords = []string{
	"no action needed",
	"fyi only",
	"fyi ",
	"temporary",
	"wip",
	"just sharing",
}
