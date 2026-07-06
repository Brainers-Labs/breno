package decision

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/google/uuid"
	"company-brain/api/internal/agent/domain"
)

type DecisionEngine struct {
	repo domain.Repository
}

func NewDecisionEngine(repo domain.Repository) *DecisionEngine {
	return &DecisionEngine{repo: repo}
}

func (de *DecisionEngine) EvaluateDecision(ctx context.Context, orgID uuid.UUID, decisionID uuid.UUID) (*domain.Decision, error) {
	d, err := de.repo.GetDecision(ctx, orgID, decisionID)
	if err != nil {
		return nil, fmt.Errorf("decision not found: %w", err)
	}

	// Parse alternatives
	var alternatives []struct {
		Strategy   string  `json:"strategy"`
		Risk       float64 `json:"risk"`
		Cost       float64 `json:"cost"`
		Time       float64 `json:"time"`
		Confidence float64 `json:"confidence"`
		Alignment  float64 `json:"alignment"`
		Score      float64 `json:"score"`
		Rationale  string  `json:"rationale"`
	}
	_ = json.Unmarshal(d.AlternativesGraph, &alternatives)

	// Calculate scores using Cost Function: Score = Value - Risk - Cost - Time + Confidence + Alignment
	// Business Value defaults to 1.0 here for calculation baselines
	const businessValue = 1.0

	maxScore := -999.0
	chosen := ""
	for i, alt := range alternatives {
		score := businessValue - alt.Risk - alt.Cost - alt.Time + alt.Confidence + alt.Alignment
		alternatives[i].Score = score
		if score > maxScore {
			maxScore = score
			chosen = alt.Strategy
		}
	}

	// Re-marshal alternatives and update decision
	altsGraph, _ := json.Marshal(alternatives)
	costFunc := map[string]interface{}{
		"formula":        "Score = BusinessValue (1.0) - Risk - Cost - Time + Confidence + Alignment",
		"business_value": businessValue,
	}
	costFuncBytes, _ := json.Marshal(costFunc)

	d.AlternativesGraph = altsGraph
	d.CostFunction = costFuncBytes
	d.ChosenStrategy = chosen

	// Set output path string
	outcomeStr := fmt.Sprintf("Selected strategy: %s with optimal cost-function score.", chosen)
	d.Outcome = &outcomeStr

	if errSave := de.repo.SaveDecision(ctx, d); errSave != nil {
		return nil, fmt.Errorf("failed to save evaluated decision: %w", errSave)
	}

	return d, nil
}
