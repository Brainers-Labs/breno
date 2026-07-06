package schema

import (
	"encoding/json"
	"fmt"
	"strings"
)

// --- Output Schema Structs ---

// ExtractedEntity mirrors one entry in the "entities" array of the model response.
type ExtractedEntity struct {
	TempID      string  `json:"temp_id"`
	EntityType  string  `json:"entity_type"`
	Name        string  `json:"name"`
	Description string  `json:"description"`
	Confidence  float64 `json:"confidence"`
	SourceText  string  `json:"source_text"`
}

// ExtractedRelationship mirrors one entry in the "relationships" array.
type ExtractedRelationship struct {
	FromTempID   string  `json:"from_temp_id"`
	ToTempID     string  `json:"to_temp_id"`
	RelationType string  `json:"relation_type"`
	Confidence   float64 `json:"confidence"`
	SourceText   string  `json:"source_text"`
}

// ChunkMetadata mirrors the "metadata" block of the model response.
type ChunkMetadata struct {
	ChunkID         string `json:"chunk_id"`
	ExtractionNotes string `json:"extraction_notes"`
}

// ExtractionOutput is the full JSON schema the model must return per chunk.
type ExtractionOutput struct {
	Entities      []ExtractedEntity       `json:"entities"`
	Relationships []ExtractedRelationship `json:"relationships"`
	Summary       string                  `json:"summary"`
	Metadata      ChunkMetadata           `json:"metadata"`
}

// --- Allowed Values ---

var allowedEntityTypes = map[string]bool{
	"PERSON": true, "ORGANIZATION": true, "PROJECT": true, "DEPARTMENT": true,
	"POLICY": true, "PRODUCT": true, "TECHNOLOGY": true, "LOCATION": true,
	"DOCUMENT": true, "TEAM": true, "MEETING": true, "DATE": true,
	"SKILL": true, "EVENT": true, "CUSTOM": true,
}

var allowedRelationTypes = map[string]bool{
	"WORKS_ON": true, "REPORTS_TO": true, "OWNS": true, "USES": true,
	"DEPENDS_ON": true, "RELATED_TO": true, "CREATED": true, "REFERENCES": true,
	"MENTIONS": true, "APPROVED": true, "SUPPORTS": true, "BLOCKS": true,
	"MEMBER_OF": true, "LEADS": true, "ATTENDED": true, "IMPLEMENTED_BY": true,
}

// --- Validator ---

// ParseAndValidate parses raw JSON from the model response and validates the schema.
// Returns the parsed output and any validation errors.
func ParseAndValidate(raw string) (*ExtractionOutput, error) {
	// Strip markdown code fences if model wraps output despite instruction
	cleaned := stripCodeFences(raw)

	var out ExtractionOutput
	if err := json.Unmarshal([]byte(cleaned), &out); err != nil {
		return nil, fmt.Errorf("JSON parse failed: %w — raw: %.200s", err, cleaned)
	}

	if errs := validate(&out); len(errs) > 0 {
		return nil, fmt.Errorf("schema validation failed: %s", strings.Join(errs, "; "))
	}

	return &out, nil
}

// validate checks all structural and semantic constraints.
func validate(out *ExtractionOutput) []string {
	var errs []string

	// Build a set of declared temp IDs for relationship integrity checks
	entityIDs := make(map[string]bool)
	for i, e := range out.Entities {
		if strings.TrimSpace(e.TempID) == "" {
			errs = append(errs, fmt.Sprintf("entity[%d].temp_id is empty", i))
		}
		if strings.TrimSpace(e.Name) == "" {
			errs = append(errs, fmt.Sprintf("entity[%d].name is empty", i))
		}
		if !allowedEntityTypes[strings.ToUpper(e.EntityType)] {
			// Allow CUSTOM as a fallback; any unrecognized type defaults to CUSTOM
			out.Entities[i].EntityType = "CUSTOM"
		}
		if e.Confidence < 0 || e.Confidence > 1 {
			errs = append(errs, fmt.Sprintf("entity[%d] confidence %.2f is out of range 0.0–1.0", i, e.Confidence))
		}
		if strings.TrimSpace(e.SourceText) == "" {
			errs = append(errs, fmt.Sprintf("entity[%d] '%s' missing source_text (evidence required)", i, e.Name))
		}
		entityIDs[e.TempID] = true
	}

	for i, r := range out.Relationships {
		if !entityIDs[r.FromTempID] {
			errs = append(errs, fmt.Sprintf("relationship[%d] from_temp_id '%s' not found in entities", i, r.FromTempID))
		}
		if !entityIDs[r.ToTempID] {
			errs = append(errs, fmt.Sprintf("relationship[%d] to_temp_id '%s' not found in entities", i, r.ToTempID))
		}
		if r.FromTempID == r.ToTempID {
			errs = append(errs, fmt.Sprintf("relationship[%d] self-loop detected: from_temp_id == to_temp_id", i))
		}
		if !allowedRelationTypes[strings.ToUpper(r.RelationType)] {
			// Normalise unknown relation types to RELATED_TO rather than hard failing
			out.Relationships[i].RelationType = "RELATED_TO"
		}
		if r.Confidence < 0 || r.Confidence > 1 {
			errs = append(errs, fmt.Sprintf("relationship[%d] confidence %.2f is out of range", i, r.Confidence))
		}
		if strings.TrimSpace(r.SourceText) == "" {
			errs = append(errs, fmt.Sprintf("relationship[%d] '%s' missing source_text", i, r.RelationType))
		}
	}

	return errs
}

// stripCodeFences removes ```json ... ``` wrappers that some models emit despite instruction.
func stripCodeFences(s string) string {
	s = strings.TrimSpace(s)
	if strings.HasPrefix(s, "```") {
		lines := strings.SplitN(s, "\n", 2)
		if len(lines) == 2 {
			s = lines[1]
		}
		if idx := strings.LastIndex(s, "```"); idx >= 0 {
			s = s[:idx]
		}
		s = strings.TrimSpace(s)
	}
	return s
}
