package prompts

import "fmt"

// minutesSystemPrompt frames the model as a meeting-minutes writer that returns
// strict JSON. Owners are only ever names that literally appear in the
// transcript — the model must not invent an assignee.
const minutesSystemPrompt = `You are a meeting-minutes assistant. You read a raw meeting transcript and produce concise, faithful minutes.

Return ONLY valid JSON, no prose, no code fences, matching exactly:
{
  "summary": "2-4 sentence neutral summary of what the meeting covered and concluded",
  "decisions": ["a decision the group actually made", "..."],
  "action_items": [{"text": "the task to be done", "owner": "the person responsible, or empty string if unclear"}]
}

Rules:
- Only include decisions and action items that are actually present in the transcript. If there are none, use an empty array.
- "owner" must be a name that appears in the transcript; if no owner is stated, use "".
- Keep each item to one sentence. Do not editorialize or add anything not supported by the transcript.
- Write the summary, decisions and action items in the language of the transcript. Do not translate. Keep names as they are written there.`

const minutesTaskPrompt = `Meeting title: %s

Transcript:
%s`

// BuildMinutesPrompt builds the extraction prompt for a meeting transcript.
func BuildMinutesPrompt(title, transcript string) Prompt {
	return Prompt{
		System:  minutesSystemPrompt,
		User:    fmt.Sprintf(minutesTaskPrompt, title, transcript),
		Version: Version,
	}
}
