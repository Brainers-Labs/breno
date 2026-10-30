package application

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"company-brain/api/internal/agent/domain"
	memoryApp "company-brain/api/internal/intelligence/memory/application"

	"github.com/google/uuid"
)

// templateRepo extends MockRepo with one seeded template and its published
// version — the seeded weekly-org-digest shape routines fire.
type templateRepo struct {
	*MockRepo
	org      uuid.UUID
	template *domain.WorkflowTemplate
	version  *domain.WorkflowVersion
}

func (r *templateRepo) GetTemplate(ctx context.Context, orgID, id uuid.UUID) (*domain.WorkflowTemplate, error) {
	if r.template != nil && r.template.ID == id && r.template.OrgID == orgID {
		t := *r.template
		return &t, nil
	}
	return nil, errors.New("template not found")
}

func (r *templateRepo) GetActiveVersion(ctx context.Context, templateID uuid.UUID) (*domain.WorkflowVersion, error) {
	if r.version != nil && r.version.WorkflowTemplateID == templateID {
		v := *r.version
		return &v, nil
	}
	return nil, errors.New("no active version")
}

// GetVersionByID serves the template's version, not the mock's default.
func (r *templateRepo) GetVersionByID(ctx context.Context, versionID uuid.UUID) (*domain.WorkflowVersion, error) {
	if r.version != nil && r.version.ID == versionID {
		v := *r.version
		return &v, nil
	}
	return nil, errors.New("version not found")
}

func newTemplateEngine(t *testing.T) (*WorkflowEngine, *templateRepo, uuid.UUID) {
	t.Helper()
	repo := &templateRepo{MockRepo: NewMockRepo(), org: uuid.New()}
	registry := NewAgentRegistry()
	registry.Register(&MockAgent{name: "TestAgent", role: "Tester"})
	memRepo := &MockMemoryRepo{}
	memEngine := memoryApp.NewMemoryEngine(memRepo, nil, memoryApp.NewEventBus(), 30.0)
	return NewWorkflowEngine(repo, registry, memEngine), repo, repo.org
}

// A routine can fire a template by id: the run uses the template's current
// published version, carries the routine's instructions in the context the
// first step reads, and nothing about the scheduled submission weakens the
// definition (the steps come from the version, not the caller).
func TestSubmitTemplate_FiresPublishedVersion(t *testing.T) {
	engine, repo, org := newTemplateEngine(t)
	tplID := uuid.New()
	repo.template = &domain.WorkflowTemplate{ID: tplID, OrgID: org, Name: "weekly-org-digest"}
	repo.version = &domain.WorkflowVersion{ID: uuid.New(), WorkflowTemplateID: tplID,
		Definition: json.RawMessage(`{"steps":[{"node_id":"research","agent_name":"TestAgent","goal":"research"}]}`)}

	run, err := engine.SubmitTemplate(context.Background(), org, tplID,
		map[string]interface{}{"routine_instructions": "the weekly digest"}, map[string]interface{}{"kind": "routine"})
	if err != nil {
		t.Fatalf("submit: %v", err)
	}
	// The published version's steps were scaffolded — not the mock's default.
	got, _ := repo.GetRun(context.Background(), org, run.ID)
	if got == nil || got.WorkflowVersionID != repo.version.ID {
		t.Fatalf("run not on the template's published version: %+v", got)
	}
	if !jsonTracksInstructions(got.Context) {
		t.Errorf("run context lost the routine instructions: %s", got.Context)
	}
	steps, _ := repo.ListSteps(context.Background(), run.ID)
	if len(steps) != 1 || steps[0].NodeID != "research" {
		t.Fatalf("scaffolded steps: %+v", steps)
	}
}

func jsonTracksInstructions(ctx json.RawMessage) bool {
	var m map[string]interface{}
	return json.Unmarshal(ctx, &m) == nil && m["routine_instructions"] == "the weekly digest"
}

// A template from another workspace (or a deleted one) refuses; so does a
// template without a published version. These are the errors the routines
// scheduler maps to pausing the routine.
func TestSubmitTemplate_RefusalErrors(t *testing.T) {
	engine, repo, org := newTemplateEngine(t)
	foreign := uuid.New()
	if _, err := engine.SubmitTemplate(context.Background(), org, foreign, nil, nil); !errors.Is(err, ErrTemplateNotFound) {
		t.Errorf("foreign template: %v", err)
	}
	tplID := uuid.New()
	repo.template = &domain.WorkflowTemplate{ID: tplID, OrgID: org, Name: "no-version"}
	if _, err := engine.SubmitTemplate(context.Background(), org, tplID, nil, nil); !errors.Is(err, ErrTemplateNotActive) {
		t.Errorf("template without a published version: %v", err)
	}
}

// TemplateRunState settles only on Succeeded/Failed — a run suspended at
// its HumanApproval keeps the wait going, which is exactly the pause the
// routine needs to stay open.
func TestTemplateRunState_WaitsForSuspension(t *testing.T) {
	engine, repo, org := newTemplateEngine(t)
	runID := uuid.New()
	_ = repo.SaveRun(context.Background(), &domain.WorkflowRun{ID: runID, OrgID: org, WorkflowVersionID: uuid.New(), Status: domain.RunSuspended})

	if status, settled, err := engine.TemplateRunState(context.Background(), org, runID); err != nil || settled || status != "Suspended" {
		t.Errorf("suspended run reported settled: %s %v %v", status, settled, err)
	}

	stored, _ := repo.GetRunByID(context.Background(), runID)
	stored.Status = domain.RunRunning
	_ = repo.SaveRun(context.Background(), stored)
	if _, settled, _ := engine.TemplateRunState(context.Background(), org, runID); settled {
		t.Errorf("running run reported settled")
	}

	stored.Status = domain.RunSucceeded
	_ = repo.SaveRun(context.Background(), stored)
	if status, settled, _ := engine.TemplateRunState(context.Background(), org, runID); !settled || status != "Succeeded" {
		t.Errorf("succeeded run reported unsettled: %s %v", status, settled)
	}
}

// TemplateInfo only answers for templates in the asking workspace.
func TestTemplateInfo_OrgChecked(t *testing.T) {
	engine, repo, org := newTemplateEngine(t)
	tplID := uuid.New()
	repo.template = &domain.WorkflowTemplate{ID: tplID, OrgID: uuid.New(), Name: "other-org"}
	if _, err := engine.TemplateInfo(context.Background(), org, tplID); !errors.Is(err, ErrTemplateNotFound) {
		t.Errorf("template from another org: %v", err)
	}
	repo.template.OrgID = org
	name, err := engine.TemplateInfo(context.Background(), org, tplID)
	if err != nil || name != "other-org" {
		t.Errorf("own template: %s %v", name, err)
	}
}
