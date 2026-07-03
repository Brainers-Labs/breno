package schema_test

import (
	"testing"

	"company-brain/api/internal/ai/schema"
)

const validOutput = `{
	"entities": [
		{
			"temp_id": "e1",
			"entity_type": "PERSON",
			"name": "Jane Smith",
			"description": "Senior Engineer",
			"confidence": 0.95,
			"source_text": "Jane Smith leads the infrastructure team"
		},
		{
			"temp_id": "e2",
			"entity_type": "TEAM",
			"name": "Infrastructure",
			"description": "Platform engineering team",
			"confidence": 0.90,
			"source_text": "leads the infrastructure team"
		}
	],
	"relationships": [
		{
			"from_temp_id": "e1",
			"to_temp_id": "e2",
			"relation_type": "LEADS",
			"confidence": 0.93,
			"source_text": "Jane Smith leads the infrastructure team"
		}
	],
	"summary": "Jane Smith leads the Infrastructure team.",
	"metadata": {"chunk_id": "chunk_0", "extraction_notes": ""}
}`

func TestParseAndValidate_ValidOutput(t *testing.T) {
	out, err := schema.ParseAndValidate(validOutput)
	if err != nil {
		t.Fatalf("expected no error for valid output, got: %v", err)
	}
	if len(out.Entities) != 2 {
		t.Errorf("expected 2 entities, got %d", len(out.Entities))
	}
	if len(out.Relationships) != 1 {
		t.Errorf("expected 1 relationship, got %d", len(out.Relationships))
	}
}

func TestParseAndValidate_MissingSourceText(t *testing.T) {
	input := `{
		"entities": [{"temp_id":"e1","entity_type":"PERSON","name":"Alice","description":"","confidence":0.9,"source_text":""}],
		"relationships": [],
		"summary": "Alice is a person.",
		"metadata": {"chunk_id":"chunk_0","extraction_notes":""}
	}`
	_, err := schema.ParseAndValidate(input)
	if err == nil {
		t.Error("expected validation error for missing source_text, got nil")
	}
}

func TestParseAndValidate_InvalidRelationshipReference(t *testing.T) {
	input := `{
		"entities": [{"temp_id":"e1","entity_type":"PERSON","name":"Bob","description":"","confidence":0.9,"source_text":"Bob works here"}],
		"relationships": [{"from_temp_id":"e1","to_temp_id":"e99","relation_type":"WORKS_ON","confidence":0.8,"source_text":"Bob works here"}],
		"summary": "Bob works somewhere.",
		"metadata": {"chunk_id":"chunk_0","extraction_notes":""}
	}`
	_, err := schema.ParseAndValidate(input)
	if err == nil {
		t.Error("expected validation error for unknown to_temp_id, got nil")
	}
}

func TestParseAndValidate_SelfLoopRelationship(t *testing.T) {
	input := `{
		"entities": [{"temp_id":"e1","entity_type":"PERSON","name":"Alice","description":"","confidence":0.9,"source_text":"Alice here"}],
		"relationships": [{"from_temp_id":"e1","to_temp_id":"e1","relation_type":"WORKS_ON","confidence":0.8,"source_text":"Alice here"}],
		"summary": "Alice.",
		"metadata": {"chunk_id":"chunk_0","extraction_notes":""}
	}`
	_, err := schema.ParseAndValidate(input)
	if err == nil {
		t.Error("expected validation error for self-loop relationship, got nil")
	}
}

func TestParseAndValidate_InvalidJSON(t *testing.T) {
	_, err := schema.ParseAndValidate("{invalid json!!}")
	if err == nil {
		t.Error("expected parse error for invalid JSON, got nil")
	}
}

func TestParseAndValidate_StripsCodeFences(t *testing.T) {
	wrapped := "```json\n" + validOutput + "\n```"
	out, err := schema.ParseAndValidate(wrapped)
	if err != nil {
		t.Fatalf("expected no error after stripping code fences, got: %v", err)
	}
	if len(out.Entities) != 2 {
		t.Errorf("expected 2 entities after stripping code fences, got %d", len(out.Entities))
	}
}

func TestParseAndValidate_EmptyEntities(t *testing.T) {
	input := `{
		"entities": [],
		"relationships": [],
		"summary": "No entities found.",
		"metadata": {"chunk_id":"chunk_0","extraction_notes":"document has no named entities"}
	}`
	out, err := schema.ParseAndValidate(input)
	if err != nil {
		t.Fatalf("expected no error for empty entities, got: %v", err)
	}
	if len(out.Entities) != 0 {
		t.Errorf("expected 0 entities, got %d", len(out.Entities))
	}
}

func TestParseAndValidate_UnknownEntityTypeNormalized(t *testing.T) {
	input := `{
		"entities": [{"temp_id":"e1","entity_type":"SPACESHIP","name":"Apollo","description":"","confidence":0.9,"source_text":"Apollo mission"}],
		"relationships": [],
		"summary": "Apollo is a spaceship.",
		"metadata": {"chunk_id":"chunk_0","extraction_notes":""}
	}`
	out, err := schema.ParseAndValidate(input)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if out.Entities[0].EntityType != "CUSTOM" {
		t.Errorf("expected unknown entity type to be normalized to CUSTOM, got %s", out.Entities[0].EntityType)
	}
}

func TestParseAndValidate_ConfidenceOutOfRange(t *testing.T) {
	input := `{
		"entities": [{"temp_id":"e1","entity_type":"PERSON","name":"Alice","description":"","confidence":1.5,"source_text":"Alice works here"}],
		"relationships": [],
		"summary": "Alice.",
		"metadata": {"chunk_id":"chunk_0","extraction_notes":""}
	}`
	_, err := schema.ParseAndValidate(input)
	if err == nil {
		t.Error("expected validation error for confidence > 1.0, got nil")
	}
}
