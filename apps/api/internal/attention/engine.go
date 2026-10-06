package attention

import (
	"context"
	"encoding/json"
	"log/slog"

	"company-brain/api/internal/workspace"

	"github.com/google/uuid"
)

// MembershipChecker verifies actor membership in a workspace.
type MembershipChecker interface {
	IsMember(ctx context.Context, userID, workspaceID uuid.UUID) (bool, error)
}

// NotificationSink creates suggestion/preparation notifications (level 1-2).
type NotificationSink interface {
	Schedule(ctx context.Context, workspaceID, userID uuid.UUID, title, message string) error
}

// WorkflowGate suspends workflow for levels 2-3 via the existing workflow engine.
type WorkflowGate interface {
	RequestApproval(ctx context.Context, workspaceID, actorID uuid.UUID, event CapturedEvent, decision AutonomyDecision) error
}

// Engine ties Scorer + Ladder + workspace boundary + optional approval gate.
type Engine struct {
	scorer        Scorer
	membership    MembershipChecker
	notifications NotificationSink
	workflowGate  WorkflowGate
	log           *slog.Logger
}

// NewEngine creates an attention engine.
func NewEngine(scorer Scorer, membership MembershipChecker, log *slog.Logger) *Engine {
	if log == nil {
		log = slog.Default()
	}
	return &Engine{scorer: scorer, membership: membership, log: log}
}

func (e *Engine) SetNotificationSink(s NotificationSink) { e.notifications = s }
func (e *Engine) SetWorkflowGate(g WorkflowGate)         { e.workflowGate = g }

// EvaluateResult is the full routing result for one captured event.
type EvaluateResult struct {
	Score    ScoreResult      `json:"score"`
	Decision AutonomyDecision `json:"decision"`
	Routed   string           `json:"routed"`
}

// Evaluate scores and routes a captured event under strict workspace
// isolation (arch §6). Every call is explicit about workspace_id, actor,
// permissions, scope (arch §4).
func (e *Engine) Evaluate(ctx context.Context, ws workspace.Workspace, actorID uuid.UUID, event CapturedEvent) (*EvaluateResult, error) {
	if err := e.checkBoundary(ctx, ws, actorID, event); err != nil {
		return nil, err
	}
	score, err := e.scorer.Score(ctx, ws, actorID, event)
	if err != nil {
		return nil, err
	}
	decision := Decide(score, nil)
	routed, err := e.route(ctx, ws, actorID, event, score, decision)
	if err != nil {
		return nil, err
	}
	e.log.Info("attention evaluated",
		slog.String("workspace_id", ws.ID.String()),
		slog.String("actor_id", actorID.String()),
		slog.Int("level", int(decision.Level)),
		slog.Float64("overall_score", score.OverallScore),
		slog.String("routed", routed),
	)
	return &EvaluateResult{Score: score, Decision: decision, Routed: routed}, nil
}

// EvaluateWithPrefs allows caller-supplied user prefs for ladder override.
func (e *Engine) EvaluateWithPrefs(ctx context.Context, ws workspace.Workspace, actorID uuid.UUID, event CapturedEvent, prefs map[string]int) (*EvaluateResult, error) {
	if err := e.checkBoundary(ctx, ws, actorID, event); err != nil {
		return nil, err
	}
	score, err := e.scorer.Score(ctx, ws, actorID, event)
	if err != nil {
		return nil, err
	}
	decision := Decide(score, prefs)
	routed, err := e.route(ctx, ws, actorID, event, score, decision)
	if err != nil {
		return nil, err
	}
	return &EvaluateResult{Score: score, Decision: decision, Routed: routed}, nil
}

func (e *Engine) checkBoundary(ctx context.Context, ws workspace.Workspace, actorID uuid.UUID, event CapturedEvent) error {
	if err := event.Validate(); err != nil {
		return err
	}
	if event.WorkspaceID != ws.ID {
		e.log.Warn("workspace boundary violation",
			slog.String("event_workspace", event.WorkspaceID.String()),
			slog.String("request_workspace", ws.ID.String()),
		)
		return ErrWorkspaceBoundary
	}
	if actorID == uuid.Nil {
		return ErrMissingActor
	}
	if e.membership != nil {
		ok, err := e.membership.IsMember(ctx, actorID, ws.ID)
		if err != nil {
			return err
		}
		if !ok {
			return ErrNotMember
		}
	}
	// Enforce explicit scope derivation — personal event never scored
	// with organization context and vice versa is already guaranteed by
	// the WorkspaceID equality check above, plus scope field on envelope.
	return nil
}

func (e *Engine) route(ctx context.Context, ws workspace.Workspace, actorID uuid.UUID, event CapturedEvent, score ScoreResult, decision AutonomyDecision) (string, error) {
	if decision.Level > LevelAskApproval {
		return "", ErrUnsupportedLevel
	}
	switch decision.Level {
	case LevelObserve:
		return "observe", nil
	case LevelSuggest:
		if e.notifications != nil {
			title := "Suggestion: " + event.Title
			if title == "Suggestion: " {
				title = "Suggestion"
			}
			msg, _ := json.Marshal(map[string]interface{}{
				"event_id": event.ID.String(),
				"reason":   decision.Reason,
				"score":    score.OverallScore,
			})
			_ = e.notifications.Schedule(ctx, ws.ID, actorID, title, string(msg))
		}
		return "suggest", nil
	case LevelPrepare, LevelAskApproval:
		// Attention levels decide how loudly to surface an event, not whether
		// anything may run: connector actions are authorized only by
		// actionpolicy + approvals (ADR-013).
		if e.workflowGate != nil {
			if err := e.workflowGate.RequestApproval(ctx, ws.ID, actorID, event, decision); err != nil {
				return "", err
			}
		} else if e.notifications != nil {
			title := "Needs your attention: " + event.Title
			if event.Title == "" {
				title = "Needs your attention"
			}
			msg, _ := json.Marshal(map[string]interface{}{
				"event_id": event.ID.String(),
				"reason":   decision.Reason,
				"score":    score.OverallScore,
			})
			_ = e.notifications.Schedule(ctx, ws.ID, actorID, title, string(msg))
		}
		if decision.Level == LevelPrepare {
			return "prepare", nil
		}
		return "ask_approval", nil
	default:
		return "observe", nil
	}
}
