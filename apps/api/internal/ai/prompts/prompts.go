package prompts

import (
	"fmt"
	"strings"
)

// Version tracks the active prompt version.
// Increment this whenever the system or task prompt is modified.
// This enables reproducibility: every analysis result stores its prompt version.
// v1.1 — the summary instruction varies with the capture depth selector.
const Version = "v1.1"

// Depth is the summary depth a capture was requested at. It changes only the
// summary instruction: entity and relationship extraction is depth-independent,
// because the graph should not get thinner just because the reader wanted a
// shorter write-up.
type Depth string

const (
	DepthConcise   Depth = "concise"
	DepthDetailed  Depth = "detailed"
	DepthFullNotes Depth = "full-notes"
)

// ParseDepth maps a request value to a known depth, falling back to detailed.
func ParseDepth(s string) Depth {
	switch Depth(s) {
	case DepthConcise, DepthDetailed, DepthFullNotes:
		return Depth(s)
	default:
		return DepthDetailed
	}
}

// summaryInstruction is the per-depth text substituted into the schema's
// "summary" field.
func (d Depth) summaryInstruction() string {
	switch d {
	case DepthConcise:
		return "One or two sentences capturing only the single most important point of this chunk"
	case DepthFullNotes:
		return "Structured study notes for this chunk: the key claims as terse bullet points prefixed with '- ', each on its own line, preserving specific figures, names and definitions verbatim"
	default:
		return "One paragraph summarising the key knowledge in this chunk"
	}
}

// systemPrompt is the role definition sent at every LLM call.
// It instructs the model to act as a knowledge extraction engine
// and enforces strict JSON-only output.
const systemPrompt = `You are a structured knowledge extraction engine for an enterprise intelligence platform.

Your task is to analyze business documents and extract structured knowledge in strict JSON format.

Rules:
- Output ONLY valid JSON matching the schema below. No markdown. No prose. No code blocks.
- Extract only facts that are EXPLICITLY stated in the provided text.
- Never hallucinate entities, relationships, or evidence.
- Every entity and relationship must include a verbatim "source_text" quote from the input.
- Assign a confidence score (0.0–1.0) to every extraction.
- If no entities are found, return empty arrays.
- entity_type must be one of: PERSON, ORGANIZATION, PROJECT, DEPARTMENT, POLICY, PRODUCT, TECHNOLOGY, LOCATION, DOCUMENT, TEAM, MEETING, DATE, SKILL, EVENT, CUSTOM
- relation_type must be one of: WORKS_ON, REPORTS_TO, OWNS, USES, DEPENDS_ON, RELATED_TO, CREATED, REFERENCES, MENTIONS, APPROVED, SUPPORTS, BLOCKS, MEMBER_OF, LEADS, ATTENDED, IMPLEMENTED_BY`

// taskPrompt is the per-chunk instruction template.
const taskPrompt = `Extract all knowledge from the following document chunk. Return ONLY valid JSON.

Document chunk ID: %s
Document title: %s

--- BEGIN TEXT ---
%s
--- END TEXT ---

Return JSON matching this exact schema:
{
  "entities": [
    {
      "temp_id": "e1",
      "entity_type": "PERSON",
      "name": "Jane Smith",
      "description": "Brief description of this entity",
      "confidence": 0.95,
      "source_text": "verbatim quote from the text above"
    }
  ],
  "relationships": [
    {
      "from_temp_id": "e1",
      "to_temp_id": "e2",
      "relation_type": "WORKS_ON",
      "confidence": 0.87,
      "source_text": "verbatim quote from the text above"
    }
  ],
  "summary": "%s",
  "metadata": {
    "chunk_id": "%s",
    "extraction_notes": "Any ambiguities or low-confidence observations"
  }
}`

// fewShotExamples is prepended to reinforce the expected output format.
const fewShotExamples = `
EXAMPLE INPUT:
"Sarah Chen leads the Data Platform team. She reports to CTO Michael Torres. The team is currently working on Project Nexus, a real-time analytics pipeline built with Apache Kafka and Go."

EXAMPLE OUTPUT:
{
  "entities": [
    {"temp_id":"e1","entity_type":"PERSON","name":"Sarah Chen","description":"Leads the Data Platform team","confidence":0.98,"source_text":"Sarah Chen leads the Data Platform team"},
    {"temp_id":"e2","entity_type":"TEAM","name":"Data Platform","description":"Engineering team focused on data infrastructure","confidence":0.95,"source_text":"the Data Platform team"},
    {"temp_id":"e3","entity_type":"PERSON","name":"Michael Torres","description":"CTO, Sarah Chen reports to him","confidence":0.97,"source_text":"reports to CTO Michael Torres"},
    {"temp_id":"e4","entity_type":"PROJECT","name":"Project Nexus","description":"Real-time analytics pipeline","confidence":0.96,"source_text":"Project Nexus, a real-time analytics pipeline"},
    {"temp_id":"e5","entity_type":"TECHNOLOGY","name":"Apache Kafka","description":"Used in Project Nexus","confidence":0.99,"source_text":"built with Apache Kafka and Go"},
    {"temp_id":"e6","entity_type":"TECHNOLOGY","name":"Go","description":"Programming language used in Project Nexus","confidence":0.99,"source_text":"built with Apache Kafka and Go"}
  ],
  "relationships": [
    {"from_temp_id":"e1","to_temp_id":"e2","relation_type":"LEADS","confidence":0.98,"source_text":"Sarah Chen leads the Data Platform team"},
    {"from_temp_id":"e1","to_temp_id":"e3","relation_type":"REPORTS_TO","confidence":0.97,"source_text":"She reports to CTO Michael Torres"},
    {"from_temp_id":"e2","to_temp_id":"e4","relation_type":"WORKS_ON","confidence":0.96,"source_text":"The team is currently working on Project Nexus"},
    {"from_temp_id":"e4","to_temp_id":"e5","relation_type":"USES","confidence":0.99,"source_text":"built with Apache Kafka and Go"},
    {"from_temp_id":"e4","to_temp_id":"e6","relation_type":"USES","confidence":0.99,"source_text":"built with Apache Kafka and Go"}
  ],
  "summary": "Sarah Chen leads the Data Platform team and reports to CTO Michael Torres. The team is building Project Nexus, a real-time analytics pipeline using Apache Kafka and Go.",
  "metadata": {"chunk_id":"chunk_0","extraction_notes":"All entities and relationships have high confidence with direct textual support."}
}`

// Prompt assembles a complete prompt for a single chunk extraction call.
type Prompt struct {
	System  string
	User    string
	Version string
}

// briefSystemPrompt turns per-chunk summaries into the document's brief.
//
// Chunking is our implementation detail, and it leaks: each chunk summary opens
// with "This chunk describes…", so concatenating them produced a stuttering
// wall of text that named a concept the reader has never heard of. A card face
// shows this text, so it has to read as one piece about the document.
const briefSystemPrompt = `You are writing the summary card for a document that has already been analysed.

You will be given the summaries of each section of one document, in order.

Rules:
- Write about the DOCUMENT, never about "chunks", "sections", "excerpts" or the analysis process. The reader does not know the document was split up.
- Open with a title line: a short, specific headline for the document in sentence case. No markdown heading marks.
- Then the body, in the requested shape.
- Use only what the section summaries state. Add nothing.
- Merge repetition: the same point made in several sections is one point.
- No preamble, no sign-off, no "this document".`

// briefTaskPrompt is the per-document instruction template.
const briefTaskPrompt = `Document title: %s

Section summaries, in order:
---
%s
---

Write the summary card. %s

Format exactly:
<title line>
<blank line>
<body>`

// BuildBriefPrompt assembles the reduce prompt that turns section summaries
// into one brief at the requested depth.
func BuildBriefPrompt(docTitle string, sectionSummaries []string, depth Depth) Prompt {
	return Prompt{
		System:  briefSystemPrompt,
		User:    fmt.Sprintf(briefTaskPrompt, docTitle, strings.Join(sectionSummaries, "\n\n"), depth.briefInstruction()),
		Version: Version,
	}
}

// briefInstruction is the per-depth body shape for the document brief.
func (d Depth) briefInstruction() string {
	switch d {
	case DepthConcise:
		return "The body is two or three sentences carrying only what matters most."
	case DepthFullNotes:
		return "The body is study notes: bullet points prefixed with '- ', grouped under short '## ' subheadings where the material divides naturally, preserving specific figures, names and definitions."
	default:
		return "The body is 3 to 6 bullet points prefixed with '- ', each a complete, specific statement."
	}
}

// BuildChunkPrompt assembles the full system + user prompt for a given chunk at
// the default summary depth.
func BuildChunkPrompt(chunkID, docTitle, chunkText string) Prompt {
	return BuildChunkPromptAtDepth(chunkID, docTitle, chunkText, DepthDetailed)
}

// BuildChunkPromptAtDepth assembles the full system + user prompt for a given
// chunk, with the summary written at the requested depth.
func BuildChunkPromptAtDepth(chunkID, docTitle, chunkText string, depth Depth) Prompt {
	system := systemPrompt + "\n\n" + "EXAMPLES:\n" + fewShotExamples

	user := fmt.Sprintf(taskPrompt,
		chunkID,
		docTitle,
		chunkText,
		depth.summaryInstruction(),
		chunkID,
	)

	return Prompt{
		System:  system,
		User:    user,
		Version: Version,
	}
}
