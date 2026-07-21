package prompts

import "fmt"

// tagsSystemPrompt asks for topic labels, not a summary. Tags exist so the
// library grid can group cards by subject, which shapes every rule here:
// they must be short, general enough to recur across documents (a tag that
// only ever matches one card groups nothing), and consistent in form so
// "Machine Learning", "machine-learning" and "ML" don't fragment into three
// groups.
const tagsSystemPrompt = `You assign topic tags to documents in a personal knowledge library.

Rules:
- Output ONLY valid JSON: {"tags": ["tag-one", "tag-two"]}. No markdown, no prose.
- 2 to 5 tags, ordered most to least central.
- Each tag is 1 to 3 words, lowercase, singular where natural ("recipe" not "recipes").
- Tags name the document's SUBJECTS — what a person filing this would group it under — never its format ("article", "video", "pdf") or vague qualities ("interesting", "useful").
- Prefer tags likely to recur across a library ("machine learning", "personal finance") over hyper-specific ones ("q3 2024 nvidia earnings call").
- Use the document's own language for domain terms; do not translate.`

const tagsTaskPrompt = `Document title: %s

Document summary:
---
%s
---

Return the JSON.`

// BuildTagsPrompt assembles the auto-tagging prompt from a document's title
// and its already-computed brief — one cheap call per document, downstream
// of extraction, never per chunk.
func BuildTagsPrompt(docTitle, brief string) Prompt {
	return Prompt{
		System:  tagsSystemPrompt,
		User:    fmt.Sprintf(tagsTaskPrompt, docTitle, brief),
		Version: Version,
	}
}
