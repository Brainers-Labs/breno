package prompts

import "fmt"

// MeetingAnalysisVersion changes whenever the meeting analysis prompt does, so a
// stored analysis says which wording produced it.
const MeetingAnalysisVersion = "meeting-analysis-v1"

const meetingAnalysisSystemPrompt = `You analyse a meeting transcript and list what was said, with the exact words that support each point.

Each transcript line starts with its number in brackets, like [L12]. Return ONLY valid JSON, no prose and no code fences:
{
  "findings": [
    {
      "kind": "issue | decision | commitment | proposal | suggestion | feedback | question | answer | announcement | correction | risk",
      "topic": "the agenda topic or issue this belongs to, in a few words",
      "text": "one or two sentences stating the point",
      "analysis": "only for kind issue: what is at stake, the positions taken and how it ended; otherwise an empty string",
      "speaker": "who said it, exactly as named in the transcript, or an empty string",
      "owner": "who is responsible, or an empty string",
      "owner_certain": true or false,
      "confidence": "high | medium | low",
      "quote": "words copied EXACTLY from one transcript line or consecutive lines",
      "line_start": 12,
      "line_end": 14
    }
  ]
}

Kinds:
- issue: a problem or subject the group discussed. Give one per distinct issue.
- decision: something the group agreed or settled.
- commitment: someone took on, or was given, a task.
- proposal: a plan or intention put forward for the group.
- suggestion: a recommendation or idea offered.
- feedback: an opinion about work, a result or a person's contribution.
- question: something asked. answer: the reply to a question (put the question in the same topic).
- announcement: information shared with the group.
- correction: something said earlier is corrected or changed.
- risk: a concern about what may go wrong.

Rules:
- Use only what the transcript says. Never invent a point, a name or a number.
- "quote" must be copied character for character from the transcript, in the language it was spoken. Do not translate, shorten with "..." or fix grammar. Keep it to the shortest words that support the point.
- "line_start" and "line_end" are the [L] numbers of the lines the quote is on.
- "owner" is filled only when the transcript states it outright: the speaker says they will do it, or a named person is told to. Set "owner_certain" to true only then. If you have to guess, leave "owner" empty and "owner_certain" false.
- Write "topic", "text" and "analysis" in the language of the transcript.
- Skip greetings, small talk and filler.
- "confidence" is how sure you are the point was made as stated: high when it is explicit, medium when it is implied, low when it is uncertain.
- If the section has nothing worth listing, return {"findings": []}.`

const meetingAnalysisTaskPrompt = `Meeting title: %s
Meeting date: %s

Transcript section (lines %d to %d):
%s`

// BuildMeetingAnalysisPrompt builds the prompt for one window of numbered
// transcript lines.
func BuildMeetingAnalysisPrompt(title, date string, firstLine, lastLine int, numbered string) Prompt {
	return Prompt{
		System:  meetingAnalysisSystemPrompt,
		User:    fmt.Sprintf(meetingAnalysisTaskPrompt, title, date, firstLine, lastLine, numbered),
		Version: MeetingAnalysisVersion,
	}
}
