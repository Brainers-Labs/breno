package planning

import (
	"context"
	"testing"

	"company-brain/api/internal/agent/domain"
	"github.com/google/uuid"
)

type fakePlanningRepo struct {
	domain.Repository
	goal      *domain.Goal
	goalErr   error
	existing  []*domain.Plan
	savedGoal *domain.Goal
	savedPlan *domain.Plan
}

func (f *fakePlanningRepo) GetGoalByID(context.Context, uuid.UUID) (*domain.Goal, error) {
	return f.goal, f.goalErr
}
func (f *fakePlanningRepo) SaveGoal(_ context.Context, g *domain.Goal) error {
	f.savedGoal = g
	return nil
}
func (f *fakePlanningRepo) ListPlansByGoal(context.Context, uuid.UUID, uuid.UUID) ([]*domain.Plan, error) {
	return f.existing, nil
}
func (f *fakePlanningRepo) SavePlan(_ context.Context, p *domain.Plan) error {
	f.savedPlan = p
	return nil
}

func TestPlanningEngine_GeneratePlan_FirstVersionIsOne(t *testing.T) {
	orgID := uuid.New()
	goalID := uuid.New()
	repo := &fakePlanningRepo{goal: &domain.Goal{ID: goalID, OrgID: orgID}}
	pe := NewPlanningEngine(repo)

	plan, err := pe.GeneratePlan(context.Background(), goalID, uuid.New(), "default")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if plan.Version != 1 {
		t.Errorf("Version = %d, want 1 for a goal with no prior plans", plan.Version)
	}
	if repo.savedPlan == nil {
		t.Fatal("expected the plan to be persisted")
	}
}

// Versioning is documented as immutable: each generation is a new version
// built on the most recent one, per existing[0].Version + 1 — this locks in
// that arithmetic.
func TestPlanningEngine_GeneratePlan_IncrementsFromLatestExistingVersion(t *testing.T) {
	orgID := uuid.New()
	goalID := uuid.New()
	repo := &fakePlanningRepo{
		goal:     &domain.Goal{ID: goalID, OrgID: orgID},
		existing: []*domain.Plan{{Version: 4}},
	}
	pe := NewPlanningEngine(repo)

	plan, err := pe.GeneratePlan(context.Background(), goalID, uuid.New(), "default")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if plan.Version != 5 {
		t.Errorf("Version = %d, want 5 (existing[0].Version=4 + 1)", plan.Version)
	}
}

// A goal lookup failure degrades to a synthetic fallback goal rather than
// failing the whole planning request — confirms that documented behavior
// rather than just trusting the comment.
func TestPlanningEngine_GeneratePlan_FallsBackWhenGoalNotFound(t *testing.T) {
	goalID := uuid.New()
	repo := &fakePlanningRepo{goalErr: errPlanningTestNotFound}
	pe := NewPlanningEngine(repo)

	plan, err := pe.GeneratePlan(context.Background(), goalID, uuid.New(), "default")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if plan == nil {
		t.Fatal("expected a plan even when the goal lookup failed")
	}
	if repo.savedGoal == nil || repo.savedGoal.Title != "Fallback Goal" {
		t.Errorf("expected the synthetic fallback goal to be saved, got %+v", repo.savedGoal)
	}
}

var errPlanningTestNotFound = &planningTestErr{}

type planningTestErr struct{}

func (*planningTestErr) Error() string { return "not found" }
