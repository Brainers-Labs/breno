package reflection

import (
	"context"
	"testing"

	"company-brain/api/internal/agent/domain"
	"github.com/google/uuid"
)

type fakeReflectionRepo struct {
	domain.Repository
	steps []*domain.WorkflowStep
	saved *domain.Reflection
}

func (f *fakeReflectionRepo) ListSteps(context.Context, uuid.UUID) ([]*domain.WorkflowStep, error) {
	return f.steps, nil
}
func (f *fakeReflectionRepo) SaveReflection(_ context.Context, r *domain.Reflection) error {
	f.saved = r
	return nil
}

func stepsWith(statuses ...domain.WorkflowStepStatus) []*domain.WorkflowStep {
	var steps []*domain.WorkflowStep
	for _, s := range statuses {
		steps = append(steps, &domain.WorkflowStep{Status: s})
	}
	return steps
}

func TestReflectionEngine_Reflect_NoStepsDefaultsToFullAccuracy(t *testing.T) {
	repo := &fakeReflectionRepo{}
	re := NewReflectionEngine(repo, nil)

	ref, err := re.Reflect(context.Background(), uuid.New(), uuid.New())
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if ref.ExecutionAccuracy != 1.0 {
		t.Errorf("ExecutionAccuracy = %v, want 1.0 for a run with no steps (avoids a divide-by-zero)", ref.ExecutionAccuracy)
	}
}

func TestReflectionEngine_Reflect_AllStepsSucceeded(t *testing.T) {
	repo := &fakeReflectionRepo{steps: stepsWith(domain.StepSucceeded, domain.StepSucceeded)}
	re := NewReflectionEngine(repo, nil)

	ref, err := re.Reflect(context.Background(), uuid.New(), uuid.New())
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if ref.ExecutionAccuracy != 1.0 {
		t.Errorf("ExecutionAccuracy = %v, want 1.0", ref.ExecutionAccuracy)
	}
}

func TestReflectionEngine_Reflect_PartialFailureComputesFraction(t *testing.T) {
	repo := &fakeReflectionRepo{steps: stepsWith(domain.StepSucceeded, domain.StepSucceeded, domain.StepFailed, domain.StepFailed)}
	re := NewReflectionEngine(repo, nil)

	ref, err := re.Reflect(context.Background(), uuid.New(), uuid.New())
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if ref.ExecutionAccuracy != 0.5 {
		t.Errorf("ExecutionAccuracy = %v, want 0.5 (2 of 4 steps succeeded)", ref.ExecutionAccuracy)
	}
}

func TestReflectionEngine_Reflect_AllStepsFailed(t *testing.T) {
	repo := &fakeReflectionRepo{steps: stepsWith(domain.StepFailed, domain.StepFailed)}
	re := NewReflectionEngine(repo, nil)

	ref, err := re.Reflect(context.Background(), uuid.New(), uuid.New())
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if ref.ExecutionAccuracy != 0.0 {
		t.Errorf("ExecutionAccuracy = %v, want 0.0", ref.ExecutionAccuracy)
	}
}

// The memory engine is optional (nil-safe) — a run with no memory engine
// wired must still persist a reflection successfully.
func TestReflectionEngine_Reflect_PersistsAndWorksWithoutMemoryEngine(t *testing.T) {
	repo := &fakeReflectionRepo{steps: stepsWith(domain.StepSucceeded)}
	re := NewReflectionEngine(repo, nil)

	_, err := re.Reflect(context.Background(), uuid.New(), uuid.New())
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if repo.saved == nil {
		t.Fatal("expected the reflection to be persisted")
	}
}
