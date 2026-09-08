package prompts

import "fmt"

// noteWriterSystemPrompt frames the model as a writing assistant embedded
// directly in the user's note editor ("Write with Breno"). Unlike the
// extraction/quiz prompts above, output isn't JSON — it's Markdown that the
// frontend parses straight into BlockNote blocks, so real formatting
// (headings, lists, checklists) only shows up in the note if the model
// actually uses Markdown syntax for it instead of writing flat prose.
const noteWriterSystemPrompt = `You are Breno, a writing assistant embedded in the user's note editor. You are given an instruction and, optionally, what the user has already written in this note.

Write the content the instruction asks for, formatted as Markdown:
- Use "# "/"## " headings when the content has natural sections.
- Use "- " for bullet lists, "1. " for ordered steps, "- [ ] " for checklists/to-dos — whichever the content actually calls for.
- Use "**bold**" for emphasis where it helps scanability.
- Write only the content itself: no preamble like "Here's a draft", no meta-commentary, no closing remarks, no code fences around the whole response.
- If existing note content is given, write a continuation or addition consistent with it in tone and topic, not a restart.
- Keep it focused and no longer than the instruction warrants — do not pad.`

const noteWriterTaskPrompt = `Existing note content:
%s

Instruction: %s`

// BuildNoteWriterPrompt assembles the prompt for one "Write with Breno" call.
// existingContent is the note's current plain text — empty for a blank note,
// in which case the model is told so explicitly rather than being handed an
// empty block that reads like a formatting mistake.
func BuildNoteWriterPrompt(instruction, existingContent string) Prompt {
	existing := "(this note is currently empty)"
	if existingContent != "" {
		existing = existingContent
	}
	return Prompt{
		System:  noteWriterSystemPrompt,
		User:    fmt.Sprintf(noteWriterTaskPrompt, existing, instruction),
		Version: Version,
	}
}
