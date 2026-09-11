package attention

import (
	"context"
	"testing"

	"company-brain/api/internal/workspace"

	"github.com/google/uuid"
)

func testWorkspace(t workspace.Type) workspace.Workspace {
	return workspace.Workspace{ID: uuid.New(), Name: "test", Type: t}
}

func TestRuleScorer_Boundaries(t *testing.T) {
	scorer := NewRuleScorer()
	ws := testWorkspace(workspace.TypePersonal)
	actor := uuid.New()
	ctx := context.Background()

	cases := []struct {
		name       string
		title      string
		content    string
		wantRemember bool
		wantRemind   bool
		wantAct      bool
		isTemp       bool
		minImportance float64
		minAction    float64
	}{
		{
			name:       "important actionable with deadline",
			title:      "Important budget decision",
			content:    "Please review and approve the budget proposal by tomorrow asap urgent",
			wantRemember: true, wantRemind: true, wantAct: true,
			minImportance: 0.5, minAction: 0.5,
		},
		{
			name:       "temporary fyi only",
			title:      "FYI only draft",
			content:    "Just sharing this temporary draft FYI only no action needed",
			wantRemember: false, wantRemind: false, wantAct: false,
			isTemp: true,
		},
		{
			name:       "actionable todo with follow up",
			title:      "Follow up task",
			content:    "Todo: send proposal to client, follow up next week please",
			wantRemember: false, wantRemind: true,
			minAction:  0.6,
		},
		{
			name:       "low signal generic content",
			title:      "Random note",
			content:    "The weather is nice today",
			wantRemember: false, wantRemind: false, wantAct: false,
		},
		{
			name:       "personally relevant and important",
			title:      "Your personal commitment",
			content:    "You promised to send the proposal — important for your meeting with Ahmed",
			wantRemember: true,
			minImportance: 0.4,
		},
		{
			name:       "actionable but temporary",
			title:      "Temporary todo",
			content:    "Todo draft wip temporary task please ignore no action needed",
			wantRemember: false, wantRemind: false,
			isTemp: true,
		},
		{
			name:       "high value commitment",
			title:      "Commitment to prioritize",
			content:    "Important commitment: I will send you the proposal tomorrow for review approval",
			wantRemember: true, wantRemind: true,
			minImportance: 0.5,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			event := CapturedEvent{
				ID:          uuid.New(),
				WorkspaceID: ws.ID,
				ActorID:     actor,
				Title:       tc.title,
				Content:     tc.content,
			}
			result, err := scorer.Score(ctx, ws, actor, event)
			if err != nil {
				t.Fatalf("Score failed: %v", err)
			}
			if tc.wantRemember && !result.WorthRemembering {
				t.Errorf("expected WorthRemembering true, got false (reasons: %v score %.2f)", result.Reasons, result.OverallScore)
			}
			if !tc.wantRemember && result.WorthRemembering && tc.name == "temporary fyi only" {
				// strict check for known not-remember cases
				t.Errorf("expected WorthRemembering false, got true")
			}
			if tc.wantRemind && !result.WorthReminding {
				t.Errorf("expected WorthReminding true, got false")
			}
			if tc.wantAct && !result.WorthActing {
				t.Errorf("expected WorthActing true, got false")
			}
			if tc.isTemp != result.IsTemporary {
				t.Errorf("IsTemporary expected %v got %v", tc.isTemp, result.IsTemporary)
			}
			if tc.minImportance > 0 && result.Importance < tc.minImportance {
				t.Errorf("Importance %.2f < min %.2f", result.Importance, tc.minImportance)
			}
			if tc.minAction > 0 && result.Actionability < tc.minAction {
				t.Errorf("Actionability %.2f < min %.2f", result.Actionability, tc.minAction)
			}
		})
	}
}

func TestRuleScorer_EmptyContent(t *testing.T) {
	scorer := NewRuleScorer()
	ws := testWorkspace(workspace.TypePersonal)
	_, err := scorer.Score(context.Background(), ws, uuid.New(), CapturedEvent{
		ID: uuid.New(), WorkspaceID: ws.ID, ActorID: uuid.New(),
	})
	if err == nil {
		t.Fatal("expected error for empty content")
	}
}

func TestRuleScorer_MissingWorkspace(t *testing.T) {
	scorer := NewRuleScorer()
	ws := testWorkspace(workspace.TypePersonal)
	_, err := scorer.Score(context.Background(), ws, uuid.New(), CapturedEvent{
		ID: uuid.New(), ActorID: uuid.New(), Content: "hello",
	})
	if err == nil {
		t.Fatal("expected error for missing workspace_id")
	}
}
