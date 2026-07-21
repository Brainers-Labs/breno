package decision

import (
	"context"
	"encoding/json"
	"testing"

	"company-brain/api/internal/agent/domain"
	"github.com/google/uuid"
)

// fakeDecisionRepo embeds the (nil) full agent Repository interface and
// overrides only GetDecision/SaveDecision — the two this engine calls.
type fakeDecisionRepo struct {
	domain.Repository
	get    *domain.Decision
	getErr error
	saved  *domain.Decision
}

func (f *fakeDecisionRepo) GetDecision(context.Context, uuid.UUID, uuid.UUID) (*domain.Decision, error) {
	return f.get, f.getErr
}
func (f *fakeDecisionRepo) SaveDecision(_ context.Context, d *domain.Decision) error {
	f.saved = d
	return nil
}

type alt struct {
	Strategy   string  `json:"strategy"`
	Risk       float64 `json:"risk"`
	Cost       float64 `json:"cost"`
	Time       float64 `json:"time"`
	Confidence float64 `json:"confidence"`
	Alignment  float64 `json:"alignment"`
	Score      float64 `json:"score"`
	Rationale  string  `json:"rationale"`
}

// The actual business rule under test: Score = 1.0 (BusinessValue) - Risk -
// Cost - Time + Confidence + Alignment, and the highest-scoring alternative
// is chosen. This is the only real logic in the whole decision package —
// everything else is a DB round-trip.
func TestDecisionEngine_EvaluateDecision_ChoosesHighestScoringAlternative(t *testing.T) {
	alternatives := []alt{
		{Strategy: "cautious", Risk: 0.1, Cost: 0.2, Time: 0.1, Confidence: 0.8, Alignment: 0.9},   // 1 - .1-.2-.1 + .8+.9 = 2.3
		{Strategy: "aggressive", Risk: 0.9, Cost: 0.1, Time: 0.1, Confidence: 0.5, Alignment: 0.3}, // 1 - .9-.1-.1 + .5+.3 = 0.7
	}
	graph, _ := json.Marshal(alternatives)

	orgID := uuid.New()
	decisionID := uuid.New()
	repo := &fakeDecisionRepo{get: &domain.Decision{
		ID: decisionID, OrgID: orgID, AlternativesGraph: graph,
	}}
	engine := NewDecisionEngine(repo)

	result, err := engine.EvaluateDecision(context.Background(), orgID, decisionID)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if result.ChosenStrategy != "cautious" {
		t.Errorf("ChosenStrategy = %q, want %q (higher composite score)", result.ChosenStrategy, "cautious")
	}
	if result.Outcome == nil || *result.Outcome == "" {
		t.Error("expected a non-empty Outcome summary")
	}
	if repo.saved == nil {
		t.Fatal("expected the evaluated decision to be persisted")
	}
	if repo.saved.ChosenStrategy != "cautious" {
		t.Errorf("persisted ChosenStrategy = %q, want cautious", repo.saved.ChosenStrategy)
	}

	var savedAlts []alt
	if err := json.Unmarshal(repo.saved.AlternativesGraph, &savedAlts); err != nil {
		t.Fatalf("failed to decode persisted alternatives: %v", err)
	}
	if len(savedAlts) != 2 || savedAlts[0].Score <= savedAlts[1].Score {
		t.Errorf("expected the persisted alternatives to carry computed scores with cautious ranked higher, got %+v", savedAlts)
	}
}

func TestDecisionEngine_EvaluateDecision_NotFoundPropagatesError(t *testing.T) {
	repo := &fakeDecisionRepo{getErr: errDecisionTestNotFound}
	engine := NewDecisionEngine(repo)

	_, err := engine.EvaluateDecision(context.Background(), uuid.New(), uuid.New())
	if err == nil {
		t.Error("expected an error when the decision isn't found")
	}
}

var errDecisionTestNotFound = &decisionTestErr{}

type decisionTestErr struct{}

func (*decisionTestErr) Error() string { return "not found" }
