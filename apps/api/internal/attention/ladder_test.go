package attention

import (
	"testing"

	"company-brain/api/internal/workspace"
)

func TestDecide_Levels(t *testing.T) {
	cases := []struct {
		name  string
		score ScoreResult
		want  LadderLevel
		approve bool
	}{
		{
			name: "observe low score",
			score: ScoreResult{OverallScore: 0.2, WorthRemembering: false},
			want: LevelObserve, approve: false,
		},
		{
			name: "suggest worth remembering",
			score: ScoreResult{OverallScore: 0.35, WorthRemembering: true},
			want: LevelSuggest, approve: false,
		},
		{
			name: "prepare actionable",
			score: ScoreResult{OverallScore: 0.5, WorthReminding: true},
			want: LevelPrepare, approve: true,
		},
		{
			name: "ask approval highly actionable",
			score: ScoreResult{OverallScore: 0.7, WorthActing: true, WorthReminding: true},
			want: LevelAskApproval, approve: true,
		},
		{
			name: "suggest boundary exactly 0.3",
			score: ScoreResult{OverallScore: 0.3, WorthRemembering: true},
			want: LevelSuggest,
		},
		{
			name: "observe just below threshold",
			score: ScoreResult{OverallScore: 0.29, WorthRemembering: true},
			want: LevelObserve,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			d := Decide(tc.score, workspace.TypePersonal, nil)
			if d.Level != tc.want {
				t.Errorf("level got %d want %d reason=%s", d.Level, tc.want, d.Reason)
			}
			if d.RequiresApproval != tc.approve {
				t.Errorf("RequiresApproval got %v want %v", d.RequiresApproval, tc.approve)
			}
		})
	}
}

func TestDecide_UserPrefOverride(t *testing.T) {
	score := ScoreResult{OverallScore: 0.8, WorthActing: true, WorthReminding: true}
	// Without prefs, should be level 3
	d := Decide(score, workspace.TypeOrganization, nil)
	if d.Level != LevelAskApproval {
		t.Fatalf("expected 3 got %d", d.Level)
	}
	// Cap to 1
	d2 := Decide(score, workspace.TypeOrganization, map[string]int{"max_level": 1})
	if d2.Level != LevelSuggest {
		t.Errorf("expected capped to 1, got %d", d2.Level)
	}
	// Force level 0
	d3 := Decide(score, workspace.TypePersonal, map[string]int{"force_level": 0})
	if d3.Level != LevelObserve {
		t.Errorf("expected forced 0, got %d", d3.Level)
	}
	// Max 2 should cap ask approval to prepare
	d4 := Decide(score, workspace.TypePersonal, map[string]int{"max_level": 2})
	if d4.Level != LevelPrepare {
		t.Errorf("expected capped to 2, got %d", d4.Level)
	}
}

func TestDecide_WorkspaceTypeDoesNotPanic(t *testing.T) {
	score := ScoreResult{OverallScore: 0.5, WorthReminding: true}
	for _, wt := range []workspace.Type{workspace.TypePersonal, workspace.TypeOrganization} {
		d := Decide(score, wt, nil)
		if d.Level != LevelPrepare {
			t.Errorf("type %s expected level 2 got %d", wt, d.Level)
		}
	}
}
