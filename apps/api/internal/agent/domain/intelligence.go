package domain

import (
	"encoding/json"
	"time"

	"github.com/google/uuid"
)

type GoalStatus string

const (
	GoalCreated   GoalStatus = "Created"
	GoalReasoning GoalStatus = "Reasoning"
	GoalPlanning  GoalStatus = "Planning"
	GoalExecuting GoalStatus = "Executing"
	GoalSucceeded GoalStatus = "Succeeded"
	GoalFailed    GoalStatus = "Failed"
)

type Goal struct {
	ID             uuid.UUID       `json:"id"`
	OrgID          uuid.UUID       `json:"org_id"`
	Title          string          `json:"title"`
	Priority       string          `json:"priority"`
	Deadline       *time.Time      `json:"deadline"`
	BusinessValue  float64         `json:"business_value"`
	SuccessMetrics json.RawMessage `json:"success_metrics"`
	Constraints    json.RawMessage `json:"constraints"`
	Owner          string          `json:"owner"`
	Status         GoalStatus      `json:"status"`
	CreatedAt      time.Time       `json:"created_at"`
	UpdatedAt      time.Time       `json:"updated_at"`
}

type Decision struct {
	ID                   uuid.UUID       `json:"id"`
	OrgID                uuid.UUID       `json:"org_id"`
	GoalID               *uuid.UUID      `json:"goal_id"`
	ProblemStatement     string          `json:"problem_statement"`
	ReasoningChain       json.RawMessage `json:"reasoning_chain"`
	AlternativesGraph    json.RawMessage `json:"alternatives_graph"`
	CostFunction         json.RawMessage `json:"cost_function"`
	ChosenStrategy       string          `json:"chosen_strategy"`
	ConfidenceMetrics    json.RawMessage `json:"confidence_metrics"`
	Outcome              *string         `json:"outcome"`
	ObservabilityMetrics json.RawMessage `json:"observability_metrics"`
	CreatedAt            time.Time       `json:"created_at"`
}

type Plan struct {
	ID                   uuid.UUID       `json:"id"`
	OrgID                uuid.UUID       `json:"org_id"`
	GoalID               uuid.UUID       `json:"goal_id"`
	DecisionID           uuid.UUID       `json:"decision_id"`
	Version              int             `json:"version"`
	PlanGraph            json.RawMessage `json:"plan_graph"`
	Objectives           json.RawMessage `json:"objectives"`
	Assumptions          json.RawMessage `json:"assumptions"`
	Risks                json.RawMessage `json:"risks"`
	ExplainabilityNotes  json.RawMessage `json:"explainability_notes"`
	CreatedAt            time.Time       `json:"created_at"`
}

type Reflection struct {
	ID                      uuid.UUID       `json:"id"`
	OrgID                   uuid.UUID       `json:"org_id"`
	WorkflowRunID           uuid.UUID       `json:"workflow_run_id"`
	TimelineStage           string          `json:"timeline_stage"`
	PredictionAccuracy      float64         `json:"prediction_accuracy"`
	ExecutionAccuracy       float64         `json:"execution_accuracy"`
	DecisionAccuracy        float64         `json:"decision_accuracy"`
	PlanningAccuracy        float64         `json:"planning_accuracy"`
	GroundingScore          float64         `json:"grounding_score"`
	CounterfactualAnalysis  json.RawMessage `json:"counterfactual_analysis"`
	OrganizationalKnowledge json.RawMessage `json:"organizational_knowledge"`
	CreatedAt               time.Time       `json:"created_at"`
}
