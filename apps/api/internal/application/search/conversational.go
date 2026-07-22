package search

import (
	"regexp"
	"strings"
)

// conversationalPhrases are casual/small-talk/platform-meta questions that
// have nothing to fabricate or hallucinate about — there is no organizational
// claim being made, so the evidence-first refusal (quality.go) doesn't apply.
// Deliberately a plain substring list rather than an ML classifier: false
// negatives just fall through to the existing evidence-first refusal
// (unchanged behavior), and false positives cost nothing riskier than a
// friendly reply with no citations, since the system prompt already
// instructs the model never to present platform/small-talk answers as if
// they were drawn from the user's own saved knowledge.
var conversationalPhrases = []string{
	"how are you", "how's it going", "hows it going", "what's up", "whats up",
	"good morning", "good afternoon", "good evening", "good night",
	"how is the weather", "how's the weather", "hows the weather", "what's the weather", "whats the weather",
	"tell me a joke", "thank you", "thanks", "who are you", "what are you",
	"what is arvix", "what's arvix", "whats arvix", "who made you", "who built you", "who made arvix", "who built arvix",
	"who is brainers labs", "what is brainers labs",
	"why should i subscribe", "why subscribe", "what's the benefit", "what are the benefits",
	"how do i use", "how does this work", "what can you do", "what do you do",
	"how do i navigate", "how do i get started", "help me get started",
	"your capabilities", "what are you capable of", "what can arvix do", "what features",
	"search the web", "browse the web", "search the internet", "access the internet",
}

// Greetings are often addressed to the assistant by name ("Hello Arvix",
// "Hey Arvix!") or a generic address term ("hi there") — the greeting word
// must anchor the start, but an optional address word may follow it.
var greetingRe = regexp.MustCompile(`^(hi|hey|hello|yo|sup)[\s!.,]*(arvix|there|everyone|team)?[\s!.,]*$`)

// capabilityQuestionRe catches questions addressed directly to the assistant
// about what it can do ("can you search the web", "do you have access to
// Slack", "are you able to..."). This only ever runs after the evidence-first
// threshold has already failed to find grounded evidence (see answer_service.go),
// so treating a broad range of these as conversational never hides a real,
// evidence-backed answer — it only swaps a blunt "insufficient information"
// refusal for a helpful answer about what Arvix can do. Per direction: Arvix
// should answer every question about its own capabilities, and reserve the
// strict citation-or-refuse behavior for actual claims about the user's saved
// organizational knowledge.
var capabilityQuestionRe = regexp.MustCompile(`^(can|could|do|does|are|is|will|would)\s+(you|arvix)\b`)

// isConversational reports whether a question is casual/small-talk, a
// platform-meta question, or a question about Arvix's own capabilities,
// rather than a request grounded in the user's saved knowledge.
func isConversational(question string) bool {
	q := strings.ToLower(strings.TrimSpace(question))
	if q == "" {
		return false
	}
	if greetingRe.MatchString(q) || capabilityQuestionRe.MatchString(q) {
		return true
	}
	for _, phrase := range conversationalPhrases {
		if strings.Contains(q, phrase) {
			return true
		}
	}
	return false
}
