package attention

import (
	"fmt"

	"company-brain/api/internal/workspace"
)

// LadderLevel declares the autonomy rung (vision §3.2 Layer 4).
// Levels 4-5 are [PRE-MVP] — do NOT implement.
type LadderLevel int

const (
	LevelObserve     LadderLevel = 0
	LevelSuggest     LadderLevel = 1
	LevelPrepare     LadderLevel = 2
	LevelAskApproval LadderLevel = 3
)

// AutonomyDecision is the ladder output for a scored event.
type AutonomyDecision struct {
	Level            LadderLevel `json:"level"`
	Reason           string      `json:"reason"`
	RequiresApproval bool        `json:"requires_approval"`
}

// Decide maps a ScoreResult + workspace type + user preference overrides
// to an autonomy level. UserPrefs may contain per-level thresholds or
// max-level caps keyed as "max_level" (0-3).
func Decide(score ScoreResult, workspaceType workspace.Type, userPrefs map[string]int) AutonomyDecision {
	level := decideLevel(score)
	reason := levelReason(level, score)

	// User preference override: cap max level.
	if userPrefs != nil {
		if maxL, ok := userPrefs["max_level"]; ok {
			capped := LadderLevel(maxL)
			if capped < 0 {
				capped = LevelObserve
			}
			if capped > LevelAskApproval {
				capped = LevelAskApproval
			}
			if level > capped {
				level = capped
				reason = fmt.Sprintf("capped by user preference max_level=%d", capped)
			}
		}
		// Direct level override per score bucket (optional).
		if lvl, ok := userPrefs["force_level"]; ok && lvl >= 0 && lvl <= 3 {
			level = LadderLevel(lvl)
			reason = "forced by user preference"
		}
	}

	// Workspace-type nuance: personal workspace is more permissive for
	// suggest/prepare (same thresholds), organization is stricter — but
	// for Phase 2 we keep the heuristic identical and only log the type.
	// Future phases may tighten org thresholds.
	_ = workspaceType

	return AutonomyDecision{
		Level:            level,
		Reason:           reason,
		RequiresApproval: level >= LevelPrepare,
	}
}

func decideLevel(s ScoreResult) LadderLevel {
	// Level 3: highly actionable + important + worth acting
	if s.WorthActing && s.OverallScore >= 0.6 {
		return LevelAskApproval
	}
	// Level 2: actionable and worth reminding → draft/prepare
	if s.WorthReminding && s.OverallScore >= 0.45 {
		return LevelPrepare
	}
	// Level 1: worth remembering or moderate score → suggest
	if s.WorthRemembering && s.OverallScore >= 0.3 {
		return LevelSuggest
	}
	return LevelObserve
}

func levelReason(l LadderLevel, s ScoreResult) string {
	switch l {
	case LevelAskApproval:
		return "high actionability and importance — requires approval"
	case LevelPrepare:
		return "actionable with deadline — prepare draft"
	case LevelSuggest:
		return "relevant and worth remembering — suggest"
	default:
		return "low score or temporary — observe only"
	}
}
