package search

import (
	_ "embed"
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

type PromptBuilder struct{}

func NewPromptBuilder() *PromptBuilder {
	return &PromptBuilder{}
}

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
