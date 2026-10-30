package application

import (
	"context"
	"errors"

	"company-brain/api/internal/agent/domain"

	"github.com/google/uuid"
)

// Template errors the routines scheduler maps to permanent failures: a
// template that is gone or has no published version won't fix itself, so
// the routine pauses instead of failing every night. Any other error may
// be transient and is reported as a plain failed run.
var (
	ErrTemplateNotFound  = errors.New("workflow template not found")
	ErrTemplateNotActive = errors.New("workflow template has no published version")
)

// SubmitTemplate starts one run of a template's current published version
// in the workspace. Nothing about a scheduled submission weakens the
// definition: steps are scaffolded exactly as for a manual run, and a
// HumanApproval node files its gate as always. The routine rides inside
// trigger (routine_id, doer) and initialCtx (its instructions).
func (e *WorkflowEngine) SubmitTemplate(ctx context.Context, orgID, templateID uuid.UUID, initialCtx map[string]interface{}, trigger map[string]interface{}) (*domain.WorkflowRun, error) {
	orgTemplate, err := e.repo.GetTemplate(ctx, orgID, templateID)
	if err != nil || orgTemplate == nil {
		return nil, ErrTemplateNotFound
	}
	version, err := e.repo.GetActiveVersion(ctx, templateID)
	if err != nil || version == nil {
		return nil, ErrTemplateNotActive
	}
	return e.SubmitRun(ctx, orgID, version.ID, initialCtx, trigger)
}

// TemplateInfo reads one template's name in the workspace (org-checked),
// for routine validation: a routine may only target a template that
// exists in its own workspace.
func (e *WorkflowEngine) TemplateInfo(ctx context.Context, orgID, templateID uuid.UUID) (string, error) {
	t, err := e.repo.GetTemplate(ctx, orgID, templateID)
	if err != nil || t == nil {
		return "", ErrTemplateNotFound
	}
	return t.Name, nil
}

// TemplateRunState reports one workflow run's status and whether it has
// settled. A suspended run is not settled: it is waiting at its
// HumanApproval gate, and the routine that fired it stays open with it.
func (e *WorkflowEngine) TemplateRunState(ctx context.Context, orgID, runID uuid.UUID) (string, bool, error) {
	run, err := e.repo.GetRun(ctx, orgID, runID)
	if err != nil || run == nil {
		return "", false, errors.New("workflow run not found")
	}
	switch run.Status {
	case domain.RunSucceeded, domain.RunFailed:
		return string(run.Status), true, nil
	default:
		return string(run.Status), false, nil
	}
}
