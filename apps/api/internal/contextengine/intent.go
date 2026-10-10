// Package contextengine compiles what a person or agent needs to know right
// now — and is allowed to know — into a bounded, typed context packet
// (docs 06). It is deterministic: intent parsing, temporal filtering and
// ranking use no model, so the same question over the same memory always
// yields the same packet, and the packet can be shown as provenance.
package contextengine

import (
	"regexp"
	"strconv"
	"strings"
	"time"
)

// IntentKind is what kind of question is being asked.
type IntentKind string

const (
	// IntentCurrent: what is true now (the default).
	IntentCurrent IntentKind = "current"
	// IntentAsOf: what was true at a past time ("in March", "on June 3").
	IntentAsOf IntentKind = "as_of"
	// IntentChanges: what changed since a time ("what changed since Monday").
	IntentChanges IntentKind = "changes_since"
	// IntentWhy: why a decision was made ("why did we pick Postgres").
	IntentWhy IntentKind = "why_decision"
)

// Intent is the parsed question.
type Intent struct {
	Kind  IntentKind `json:"kind"`
	AsOf  *time.Time `json:"as_of,omitempty"`
	Since *time.Time `json:"since,omitempty"`
	// Terms are the subject words used to match facts and decisions.
	Terms []string `json:"terms"`
}

var (
	whyRe     = regexp.MustCompile(`\bwhy\b.*\b(decid\w*|chose|choose|chosen|pick\w*|go with|went with|switch\w*|mov\w*|drop\w*|adopt\w*|select\w*|opt\w*|agree\w*)\b|\b(rationale|reason(ing)?)\b.*\b(for|behind|we)\b`)
	changesRe = regexp.MustCompile(`\b(what('?s| has| have)? (changed|new|different)|what changed|changes|updates?)\b`)
	asOfRe    = regexp.MustCompile(`\b(as of|as at|on|in|during|back in|at the (start|end) of|before)\b`)
	sinceRe   = regexp.MustCompile(`\bsince\b`)
)

var months = map[string]time.Month{
	"jan": 1, "january": 1, "feb": 2, "february": 2, "mar": 3, "march": 3, "apr": 4, "april": 4,
	"may": 5, "jun": 6, "june": 6, "jul": 7, "july": 7, "aug": 8, "august": 8,
	"sep": 9, "sept": 9, "september": 9, "oct": 10, "october": 10, "nov": 11, "november": 11, "dec": 12, "december": 12,
}

// datePattern matches the date phrases Parse understands, most specific first.
var datePattern = regexp.MustCompile(`(?i)\b(\d{4}-\d{2}-\d{2})\b` +
	`|\b(jan(?:uary)?|feb(?:ruary)?|mar(?:ch)?|apr(?:il)?|may|june?|july?|aug(?:ust)?|sept?(?:ember)?|oct(?:ober)?|nov(?:ember)?|dec(?:ember)?)\.? (\d{1,2})(?:st|nd|rd|th)?,? (\d{4})\b` +
	`|\b(\d{1,2})(?:st|nd|rd|th)? (jan(?:uary)?|feb(?:ruary)?|mar(?:ch)?|apr(?:il)?|may|june?|july?|aug(?:ust)?|sept?(?:ember)?|oct(?:ober)?|nov(?:ember)?|dec(?:ember)?),? (\d{4})\b` +
	`|\b(jan(?:uary)?|feb(?:ruary)?|mar(?:ch)?|apr(?:il)?|may|june?|july?|aug(?:ust)?|sept?(?:ember)?|oct(?:ober)?|nov(?:ember)?|dec(?:ember)?)\.? (\d{1,2})(?:st|nd|rd|th)?\b` +
	`|\b(jan(?:uary)?|feb(?:ruary)?|mar(?:ch)?|apr(?:il)?|may|june?|july?|aug(?:ust)?|sept?(?:ember)?|oct(?:ober)?|nov(?:ember)?|dec(?:ember)?) (\d{4})\b` +
	`|\b(yesterday|last week|last month|last year|this week|this month)\b` +
	`|\b(\d{1,3}) (day|week|month|year)s? ago\b`)

// period is a parsed date phrase: the instant range it names.
type period struct {
	start, end time.Time
}

func dayPeriod(y int, m time.Month, d int, loc *time.Location) period {
	s := time.Date(y, m, d, 0, 0, 0, 0, loc)
	return period{s, s.AddDate(0, 0, 1).Add(-time.Nanosecond)}
}

// parseDate finds the first date phrase in q. A bare "March 3" or "March"
// means the most recent one not in the future.
func parseDate(q string, now time.Time) (period, string, bool) {
	m := datePattern.FindStringSubmatch(q)
	if m == nil {
		return period{}, "", false
	}
	loc := now.Location()
	atoi := func(s string) int { n, _ := strconv.Atoi(s); return n }
	mon := func(s string) time.Month { return months[strings.TrimSuffix(strings.ToLower(s), ".")] }
	switch {
	case m[1] != "":
		t, err := time.ParseInLocation("2006-01-02", m[1], loc)
		if err != nil {
			return period{}, "", false
		}
		return dayPeriod(t.Year(), t.Month(), t.Day(), loc), m[0], true
	case m[2] != "":
		return dayPeriod(atoi(m[4]), mon(m[2]), atoi(m[3]), loc), m[0], true
	case m[5] != "":
		return dayPeriod(atoi(m[7]), mon(m[6]), atoi(m[5]), loc), m[0], true
	case m[8] != "":
		p := dayPeriod(now.Year(), mon(m[8]), atoi(m[9]), loc)
		if p.start.After(now) {
			p = dayPeriod(now.Year()-1, mon(m[8]), atoi(m[9]), loc)
		}
		return p, m[0], true
	case m[10] != "":
		s := time.Date(atoi(m[11]), mon(m[10]), 1, 0, 0, 0, 0, loc)
		return period{s, s.AddDate(0, 1, 0).Add(-time.Nanosecond)}, m[0], true
	case m[12] != "":
		today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, loc)
		switch strings.ToLower(m[12]) {
		case "yesterday":
			return period{today.AddDate(0, 0, -1), today.Add(-time.Nanosecond)}, m[0], true
		case "last week":
			return period{today.AddDate(0, 0, -7), now}, m[0], true
		case "last month":
			return period{today.AddDate(0, -1, 0), now}, m[0], true
		case "last year":
			return period{today.AddDate(-1, 0, 0), now}, m[0], true
		case "this week":
			return period{today.AddDate(0, 0, -int(today.Weekday())), now}, m[0], true
		case "this month":
			return period{time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, loc), now}, m[0], true
		}
	case m[13] != "":
		n := atoi(m[13])
		var s time.Time
		switch strings.ToLower(m[14]) {
		case "day":
			s = now.AddDate(0, 0, -n)
		case "week":
			s = now.AddDate(0, 0, -7*n)
		case "month":
			s = now.AddDate(0, -n, 0)
		default:
			s = now.AddDate(-n, 0, 0)
		}
		return period{s, s}, m[0], true
	}
	return period{}, "", false
}

var stopWords = map[string]bool{
	"what": true, "which": true, "where": true, "when": true, "who": true, "whom": true, "how": true, "why": true,
	"does": true, "did": true, "do": true, "the": true, "and": true, "are": true, "was": true, "were": true, "our": true,
	"for": true, "with": true, "about": true, "from": true, "this": true, "that": true, "these": true, "those": true,
	"into": true, "have": true, "has": true, "had": true, "been": true, "since": true, "changed": true, "change": true,
	"changes": true, "new": true, "decide": true, "decided": true, "decision": true, "choose": true, "chose": true,
	"pick": true, "picked": true, "went": true, "go": true, "reason": true, "rationale": true, "behind": true,
	"we": true, "us": true, "is": true, "it": true, "its": true, "on": true, "in": true, "as": true, "of": true,
	"at": true, "to": true, "a": true, "an": true, "be": true, "back": true, "during": true, "before": true, "then": true,
	"there": true, "any": true, "anything": true, "tell": true, "me": true, "you": true, "your": true, "still": true,
	"current": true, "currently": true, "now": true, "today": true, "agree": true, "agreed": true, "time": true,
	"last": true, "week": true, "weeks": true, "month": true, "months": true, "year": true, "years": true,
	"ago": true, "days": true, "yesterday": true,
}

// terms extracts subject words (dates and question words removed).
func terms(q string) []string {
	var out []string
	seen := map[string]bool{}
	for _, w := range strings.FieldsFunc(strings.ToLower(q), func(r rune) bool {
		return !(r >= 'a' && r <= 'z') && !(r >= '0' && r <= '9') && r != '-' && r != '_'
	}) {
		if len(w) < 3 || stopWords[w] || months[w] != 0 || seen[w] {
			continue
		}
		if _, err := strconv.Atoi(w); err == nil {
			continue
		}
		seen[w] = true
		out = append(out, w)
		if len(out) == 8 {
			break
		}
	}
	return out
}

// Parse reads what kind of question q is, relative to now.
func Parse(q string, now time.Time) Intent {
	lq := strings.ToLower(q)
	p, phrase, hasDate := parseDate(lq, now)
	in := Intent{Kind: IntentCurrent, Terms: terms(strings.Replace(lq, strings.ToLower(phrase), " ", 1))}
	if hasDate && p.start.After(now) {
		hasDate = false // a future date isn't history
	}
	before := ""
	if hasDate {
		before = lq[:strings.Index(lq, strings.ToLower(phrase))]
	}

	switch {
	case whyRe.MatchString(lq):
		in.Kind = IntentWhy
		if hasDate {
			at := p.end
			in.AsOf = &at
		}
	case changesRe.MatchString(lq) || (hasDate && sinceRe.MatchString(before)):
		in.Kind = IntentChanges
		since := now.AddDate(0, 0, -7) // "what changed?" means the last week
		if hasDate {
			since = p.start
		}
		in.Since = &since
	case hasDate && asOfRe.MatchString(lastWords(before, 3)):
		in.Kind = IntentAsOf
		at := p.end
		if at.After(now) {
			at = now
		}
		in.AsOf = &at
	}
	return in
}

func lastWords(s string, n int) string {
	f := strings.Fields(s)
	if len(f) > n {
		f = f[len(f)-n:]
	}
	return strings.Join(f, " ")
}
