package graph

import (
	"fmt"
	"time"

	"github.com/neo4j/neo4j-go-driver/v5/neo4j"
	"company-brain/api/internal/domain/graph"
)

type Mapper struct{}

func NewMapper() *Mapper {
	return &Mapper{}
}

func (m *Mapper) ToDomainEntity(node neo4j.Node) (*graph.Entity, error) {
	props := node.GetProperties()

	id, _ := props["id"].(string)
	orgID, _ := props["org_id"].(string)
	entityType, _ := props["type"].(string)
	name, _ := props["name"].(string)
	canonicalName, _ := props["canonical_name"].(string)
	description, _ := props["description"].(string)
	confidence, _ := props["confidence"].(float64)
	docCount, _ := props["doc_count"].(int64)
	evidenceCount, _ := props["evidence_count"].(int64)
	statusStr, _ := props["status"].(string)
	processingVersion, _ := props["processing_version"].(string)

	createdAt := m.parseTime(props["created_at"])
	updatedAt := m.parseTime(props["updated_at"])

	return &graph.Entity{
		ID:                id,
		OrgID:             orgID,
		Type:              entityType,
		Name:              name,
		CanonicalName:     canonicalName,
		Description:       description,
		Confidence:        confidence,
		DocCount:          int(docCount),
		EvidenceCount:     int(evidenceCount),
		Status:            graph.ProjectionStatus(statusStr),
		CreatedAt:         createdAt,
		UpdatedAt:         updatedAt,
		ProcessingVersion: processingVersion,
	}, nil
}

func (m *Mapper) ToDomainRelationship(rel neo4j.Relationship, fromID, toID string) (*graph.Relationship, error) {
	props := rel.GetProperties()

	id, _ := props["id"].(string)
	confidence, _ := props["confidence"].(float64)
	statusStr, _ := props["status"].(string)
	docCount, _ := props["doc_count"].(int64)

	var supportingEvidence []string
	if rawEv, ok := props["supporting_evidence"].([]interface{}); ok {
		for _, v := range rawEv {
			if s, ok := v.(string); ok {
				supportingEvidence = append(supportingEvidence, s)
			}
		}
	}

	var docIDs []string
	if rawDocs, ok := props["doc_ids"].([]interface{}); ok {
		for _, v := range rawDocs {
			if s, ok := v.(string); ok {
				docIDs = append(docIDs, s)
			}
		}
	}

	createdAt := m.parseTime(props["created_at"])
	updatedAt := m.parseTime(props["updated_at"])

	return &graph.Relationship{
		ID:                 id,
		Type:               rel.Type,
		Confidence:         confidence,
		FromEntityID:       fromID,
		ToEntityID:         toID,
		SupportingEvidence: supportingEvidence,
		DocIDs:             docIDs,
		DocCount:           int(docCount),
		Status:             graph.ProjectionStatus(statusStr),
		CreatedAt:          createdAt,
		UpdatedAt:          updatedAt,
	}, nil
}

func (m *Mapper) ToDomainEvidence(rel neo4j.Relationship, targetNode neo4j.Node) (*graph.Evidence, error) {
	props := rel.GetProperties()

	id, _ := props["id"].(string)
	sourceText, _ := props["source_text"].(string)
	chunkID, _ := props["chunk_id"].(string)
	confidence, _ := props["confidence"].(float64)
	runID, _ := props["extraction_run"].(string)
	promptVersion, _ := props["prompt_version"].(string)
	modelVersion, _ := props["model_version"].(string)

	targetProps := targetNode.GetProperties()
	docID, _ := targetProps["id"].(string)

	createdAt := m.parseTime(props["created_at"])

	var charRange *graph.CharacterRange
	if start, ok := props["char_start"].(int64); ok {
		if end, ok := props["char_end"].(int64); ok {
			charRange = &graph.CharacterRange{
				Start: int(start),
				End:   int(end),
			}
		}
	}

	return &graph.Evidence{
		ID:             id,
		SourceType:     "DOCUMENT",
		DocumentID:     docID,
		ChunkID:        chunkID,
		CharacterRange: charRange,
		SourceText:     sourceText,
		Confidence:     confidence,
		ExtractionRun:  runID,
		PromptVersion:  promptVersion,
		ModelVersion:   modelVersion,
		CreatedAt:      createdAt,
	}, nil
}

func (m *Mapper) parseTime(val interface{}) time.Time {
	if val == nil {
		return time.Time{}
	}
	switch t := val.(type) {
	case time.Time:
		return t
	case neo4j.LocalDateTime:
		return t.Time()
	case string:
		parsed, err := time.Parse(time.RFC3339, t)
		if err == nil {
			return parsed
		}
	}
	fmt.Printf("Mapper warning: unexpected time property format: %T (%v)\n", val, val)
	return time.Time{}
}
