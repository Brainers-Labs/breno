package search

import (
	"crypto/sha256"
	_ "embed"
	"encoding/hex"
	"strings"
)

//go:embed prompts/system_prompt.txt
var systemPromptTemplate string

//go:embed prompts/citation_prompt.txt
var citationPromptTemplate string

//go:embed prompts/answer_prompt.txt
var answerPromptTemplate string

//go:embed prompts/followup_prompt.txt
var followupPromptTemplate string

//go:embed prompts/conversational_prompt.txt
var conversationalPromptTemplate string

type PromptBuilder struct {
	version string
}

func NewPromptBuilder() *PromptBuilder {
	return &PromptBuilder{version: computePromptVersion()}
}

// computePromptVersion derives a content-addressed version from all prompt
// templates. This is the prompt registry (H3.6): any edit to a template
// yields a new version id that flows into search_history.prompt_version and
// the reasoning traces, so "prompt_version" is meaningful instead of a
// hardcoded "v1.0".
func computePromptVersion() string {
	h := sha256.New()
	for _, t := range []string{systemPromptTemplate, citationPromptTemplate, answerPromptTemplate, followupPromptTemplate, conversationalPromptTemplate} {
		h.Write([]byte(t))
		h.Write([]byte{0}) // separator
	}
	return "prompt-" + hex.EncodeToString(h.Sum(nil))[:12]
}

// Version returns the content-addressed prompt version.
func (b *PromptBuilder) Version() string { return b.version }

func (b *PromptBuilder) BuildSystemPrompt() string {
	return systemPromptTemplate + "\n\n" + citationPromptTemplate
}

func (b *PromptBuilder) BuildAnswerPrompt(question, contextText string) string {
	res := strings.ReplaceAll(answerPromptTemplate, "{question}", question)
	res = strings.ReplaceAll(res, "{context}", contextText)
	return res
}

func (b *PromptBuilder) BuildFollowupPrompt(contextText string) string {
	return strings.ReplaceAll(followupPromptTemplate, "{context}", contextText)
}

// BuildConversationalPrompt is the fallback counterpart to BuildAnswerPrompt
// for every question that reaches it without groundable evidence — small
// talk, platform questions, and genuine questions that came up empty alike.
// No context section, no citation requirement. attemptedWeb tells the model
// whether a live web search was already tried and still came back empty, so
// it doesn't suggest a web search that just failed.
func (b *PromptBuilder) BuildConversationalPrompt(question string, attemptedWeb bool) string {
	webNote := ""
	if attemptedWeb {
		webNote = ", and a live web search for it just now didn't return anything useful either"
	}
	res := strings.ReplaceAll(conversationalPromptTemplate, "{question}", question)
	res = strings.ReplaceAll(res, "{web_note}", webNote)
	return res
}
