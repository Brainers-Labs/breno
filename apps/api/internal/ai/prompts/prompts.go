package prompts

import "fmt"

// Version tracks the active prompt version.
// Increment this whenever the system or task prompt is modified.
// This enables reproducibility: every analysis result stores its prompt version.
const Version = "v1.0"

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
  "summary": "One paragraph summarising the key knowledge in this chunk",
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

// BuildChunkPrompt assembles the full system + user prompt for a given chunk.
func BuildChunkPrompt(chunkID, docTitle, chunkText string) Prompt {
	system := systemPrompt + "\n\n" + "EXAMPLES:\n" + fewShotExamples

	user := fmt.Sprintf(taskPrompt,
		chunkID,
		docTitle,
		chunkText,
		chunkID,
	)

	return Prompt{
		System:  system,
		User:    user,
		Version: Version,
	}
}
