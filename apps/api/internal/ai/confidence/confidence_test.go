package confidence_test

import (
	"testing"

	"company-brain/api/internal/ai/confidence"
	"company-brain/api/internal/ai/schema"
)

func makeOutput(entities []schema.ExtractedEntity, rels []schema.ExtractedRelationship, summary string) *schema.ExtractionOutput {
	return &schema.ExtractionOutput{
		Entities:      entities,
		Relationships: rels,
		Summary:       summary,
		Metadata:      schema.ChunkMetadata{ChunkID: "chunk_0"},
	}
}

func TestCompute_FullOutput(t *testing.T) {
	out := makeOutput(
		[]schema.ExtractedEntity{
			{TempID: "e1", Name: "Alice", EntityType: "PERSON", Confidence: 0.95, SourceText: "Alice works here"},
			{TempID: "e2", Name: "TechCorp", EntityType: "ORGANIZATION", Confidence: 0.90, SourceText: "she works at TechCorp"},
		},
		[]schema.ExtractedRelationship{
			{FromTempID: "e1", ToTempID: "e2", RelationType: "WORKS_ON", Confidence: 0.88, SourceText: "Alice works at TechCorp"},
		},
		"Alice works at TechCorp.",
	)
	score := confidence.Compute(out, true)
	if score.Overall <= 0 || score.Overall > 1 {
		t.Errorf("overall score out of range: %.3f", score.Overall)
	}
	if score.EvidenceQuality != 1.0 {
		t.Errorf("expected EvidenceQuality=1.0 when all entities have source_text, got %.3f", score.EvidenceQuality)
	}
	if score.ValidationScore != 1.0 {
		t.Errorf("expected ValidationScore=1.0 for passed validation, got %.3f", score.ValidationScore)
	}
}

func TestCompute_EmptyEntities(t *testing.T) {
	out := makeOutput(nil, nil, "")
	score := confidence.Compute(out, true)
	if score.ModelScore != 0.0 {
		t.Errorf("expected ModelScore=0 for empty output, got %.3f", score.ModelScore)
	}
	if score.Overall < 0 || score.Overall > 1 {
		t.Errorf("overall score out of range: %.3f", score.Overall)
	}
}

func TestCompute_PartialEvidence(t *testing.T) {
	out := makeOutput(
		[]schema.ExtractedEntity{
			{TempID: "e1", Name: "Alice", EntityType: "PERSON", Confidence: 0.9, SourceText: "Alice works here"},
			{TempID: "e2", Name: "Bob", EntityType: "PERSON", Confidence: 0.8, SourceText: ""}, // missing evidence
		},
		nil, "Alice and Bob.",
	)
	score := confidence.Compute(out, true)
	// Only 1 of 2 entities has source_text → EvidenceQuality = 0.5
	if score.EvidenceQuality != 0.5 {
		t.Errorf("expected EvidenceQuality=0.5 for partial evidence, got %.3f", score.EvidenceQuality)
	}
}

func TestCompute_ValidationFailed(t *testing.T) {
	out := makeOutput(
		[]schema.ExtractedEntity{
			{TempID: "e1", Name: "Alice", EntityType: "PERSON", Confidence: 0.9, SourceText: "Alice"},
		},
		nil, "Alice.",
	)
	passed := confidence.Compute(out, true)
	failed := confidence.Compute(out, false)
	if failed.ValidationScore >= passed.ValidationScore {
		t.Error("failed validation should produce lower ValidationScore than passed")
	}
}

func TestAggregate_MultipleScores(t *testing.T) {
	scores := []confidence.Score{
		{Overall: 0.8},
		{Overall: 0.6},
		{Overall: 0.9},
	}
	agg := confidence.Aggregate(scores)
	expected := (0.8 + 0.6 + 0.9) / 3.0
	if abs(agg-expected) > 0.001 {
		t.Errorf("expected aggregate %.3f, got %.3f", expected, agg)
	}
}

func TestAggregate_Empty(t *testing.T) {
	agg := confidence.Aggregate(nil)
	if agg != 0.0 {
		t.Errorf("expected aggregate 0.0 for empty scores, got %.3f", agg)
	}
}

func TestCompute_OverallBounded(t *testing.T) {
	// Test that the score never exceeds 1.0
	out := makeOutput(
		[]schema.ExtractedEntity{
			{TempID: "e1", Name: "X", EntityType: "PERSON", Confidence: 1.0, SourceText: "X"},
		},
		nil, "X exists.",
	)
	score := confidence.Compute(out, true)
	if score.Overall > 1.0 {
		t.Errorf("overall score exceeded 1.0: %.3f", score.Overall)
	}
}

func abs(x float64) float64 {
	if x < 0 {
		return -x
	}
	return x
}
