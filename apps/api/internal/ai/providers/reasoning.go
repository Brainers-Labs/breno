package providers

import (
	"os"
	"strings"
)

// Gemini's current models "think" before they answer, and over the OpenAI-compatible
// endpoint the hidden thinking tokens are counted against max_tokens. With the answer
// budget of 512 tokens, a question over a few sources used up nearly all of it thinking
// and the visible answer stopped after about a hundred characters (finish_reason "length").
// Asking for low reasoning effort keeps the thinking short: complete answers, in about
// half the time.

// IsGeminiBase reports whether an OpenAI-compatible base URL is Google's Gemini endpoint.
func IsGeminiBase(baseURL string) bool {
	return strings.Contains(strings.ToLower(baseURL), "generativelanguage.googleapis.com")
}

// GeminiReasoningEffort is the reasoning_effort to send to Gemini: "low" unless
// GEMINI_REASONING_EFFORT says otherwise ("none", "medium", "high"). "off" sends nothing,
// leaving the model's own default.
func GeminiReasoningEffort() string {
	v := strings.ToLower(strings.TrimSpace(os.Getenv("GEMINI_REASONING_EFFORT")))
	switch v {
	case "":
		return "low"
	case "off":
		return ""
	}
	return v
}
