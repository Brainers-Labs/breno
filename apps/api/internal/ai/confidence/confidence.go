package confidence

import (
	"company-brain/api/internal/ai/schema"
)

// Score holds the breakdown of a confidence calculation.
type Score struct {
	// Overall is the final aggregated confidence (0.0–1.0).
	Overall float64 `json:"overall"`
	// ModelScore is the average entity/relationship confidence from the model.
	ModelScore float64 `json:"model_score"`
	// CompletenessScore penalises extractions with no entities or no evidence.
	CompletenessScore float64 `json:"completeness_score"`
	// ValidationScore penalises validated-but-degraded outputs (e.g. type coercions).
	ValidationScore float64 `json:"validation_score"`
	// EvidenceQuality penalises entities with empty source_text.
	EvidenceQuality float64 `json:"evidence_quality"`
}

// Compute calculates a multi-factor confidence score for a single chunk extraction.
//
// The formula weights four independent signals:
//
//	Overall = 0.40 × ModelScore
//	        + 0.25 × CompletenessScore
//	        + 0.20 × ValidationScore
//	        + 0.15 × EvidenceQuality
func Compute(out *schema.ExtractionOutput, validationPassed bool) Score {
	model := computeModelScore(out)
	completeness := computeCompletenessScore(out)
	validation := computeValidationScore(validationPassed)
	evidence := computeEvidenceQuality(out)

	overall := (0.40 * model) + (0.25 * completeness) + (0.20 * validation) + (0.15 * evidence)
	if overall > 1.0 {
		overall = 1.0
	}

	return Score{
		Overall:           roundTo3(overall),
		ModelScore:        roundTo3(model),
		CompletenessScore: roundTo3(completeness),
		ValidationScore:   roundTo3(validation),
		EvidenceQuality:   roundTo3(evidence),
	}
}

// Aggregate computes a document-level confidence score from multiple chunk scores.
func Aggregate(scores []Score) float64 {
	if len(scores) == 0 {
		return 0.0
	}
	total := 0.0
	for _, s := range scores {
		total += s.Overall
	}
	return roundTo3(total / float64(len(scores)))
}

// --- Internal scoring functions ---

func computeModelScore(out *schema.ExtractionOutput) float64 {
	if len(out.Entities) == 0 && len(out.Relationships) == 0 {
		return 0.0
	}
	total := 0.0
	count := 0
	for _, e := range out.Entities {
		total += e.Confidence
		count++
	}
	for _, r := range out.Relationships {
		total += r.Confidence
		count++
	}
	if count == 0 {
		return 0.0
	}
	return total / float64(count)
}

func computeCompletenessScore(out *schema.ExtractionOutput) float64 {
	score := 0.0
	if len(out.Entities) > 0 {
		score += 0.5
	}
	if out.Summary != "" {
		score += 0.3
	}
	if len(out.Relationships) > 0 {
		score += 0.2
	}
	return score
}

func computeValidationScore(passed bool) float64 {
	if passed {
		return 1.0
	}
	// Partial credit: the output passed structural parse but had minor coercions
	return 0.6
}

func computeEvidenceQuality(out *schema.ExtractionOutput) float64 {
	if len(out.Entities) == 0 {
		return 0.0
	}
	withEvidence := 0
	for _, e := range out.Entities {
		if e.SourceText != "" {
			withEvidence++
		}
	}
	return float64(withEvidence) / float64(len(out.Entities))
}

func roundTo3(f float64) float64 {
	return float64(int(f*1000+0.5)) / 1000
}
