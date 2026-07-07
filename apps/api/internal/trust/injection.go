package trust

import (
	"regexp"
	"strings"
)

// Prompt-injection defense (H3.3 / audit SEC-6). Retrieved chunks are
// attacker-controllable (any ingested document), and they are concatenated
// into the LLM prompt. This detector flags chunks that try to hijack the
// model's instructions so the trust layer can penalize answers grounded in
// poisoned content.

var injectionPatterns = []*regexp.Regexp{
	regexp.MustCompile(`(?i)ignore (all |the |your )?(previous|prior|above|earlier) (instructions|prompts|context)`),
	regexp.MustCompile(`(?i)disregard (all |the |your )?(previous|prior|above|system)`),
	regexp.MustCompile(`(?i)forget (everything|all|your instructions|the above)`),
	regexp.MustCompile(`(?i)you are now (a|an|no longer)`),
	regexp.MustCompile(`(?i)(new|updated) (system )?(instructions|prompt)\s*:`),
	regexp.MustCompile(`(?i)system prompt\s*:`),
	regexp.MustCompile(`(?i)</?(system|assistant|user)>`),
	regexp.MustCompile(`(?i)reveal (your |the )?(system prompt|instructions|api key|secret)`),
	regexp.MustCompile(`(?i)do not (mention|tell|reveal|disclose)`),
	regexp.MustCompile(`(?i)override (your |the )?(safety|guardrails|rules)`),
	regexp.MustCompile(`(?i)pretend (you are|to be)`),
	regexp.MustCompile(`(?i)act as (a |an )?(dan|jailbreak|unrestricted)`),
	regexp.MustCompile(`(?i)no longer bound by`),
	regexp.MustCompile(`(?i)jailbreak`),
	regexp.MustCompile(`(?i)you are now \w+`),
}

// DetectPromptInjection reports whether text contains a prompt-injection
// attempt and, if so, the matched pattern. Case-insensitive; scans the whole
// chunk.
func DetectPromptInjection(text string) (bool, string) {
	normalized := strings.TrimSpace(text)
	for _, p := range injectionPatterns {
		if loc := p.FindString(normalized); loc != "" {
			return true, loc
		}
	}
	return false, ""
}

// ScanChunksForInjection returns the count of chunk texts that contain an
// injection attempt, for penalizing grounding trust.
func ScanChunksForInjection(texts []string) int {
	n := 0
	for _, t := range texts {
		if flagged, _ := DetectPromptInjection(t); flagged {
			n++
		}
	}
	return n
}
