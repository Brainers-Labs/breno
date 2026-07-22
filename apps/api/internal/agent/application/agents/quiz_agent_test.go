package agents

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"company-brain/api/internal/agent/domain"
	"github.com/google/uuid"
)

func TestQuizAgent_GroundedGoal_ProducesQuestions(t *testing.T) {
	provider := &fakeProvider{content: `{"questions": [{"question": "What does Cyndra do?", "options": ["Messaging", "Payments", "Storage", "Search"], "correct_index": 0, "difficulty": "easy"}]}`}
	agent := NewQuizAgent(&fakeResolver{provider: provider}, &fakeRetriever{name: "knowledge_search", text: "Cyndra is a messaging product.\n"})

	task := &domain.Task{ID: uuid.New(), OrgID: uuid.New(), Goal: "quiz me on Cyndra"}
	result, err := agent.Execute(context.Background(), task)
	if err != nil {
		t.Fatalf("Execute returned error: %v", err)
	}
	if result.Status != domain.StatusSucceeded {
		t.Fatalf("expected StatusSucceeded, got %s (err_msg=%s)", result.Status, result.ErrorMsg)
	}

	var out struct {
		Result string `json:"result"`
	}
	if err := json.Unmarshal(result.Outputs, &out); err != nil {
		t.Fatalf("unmarshal outputs: %v", err)
	}
	if out.Result == "" {
		t.Error("expected a non-empty result")
	}
}

func TestQuizAgent_NoEvidence_DoesNotFabricateQuestions(t *testing.T) {
	provider := &fakeProvider{content: `{"questions": []}`}
	// No retrievers at all: evidence.Len() == 0 path.
	agent := NewQuizAgent(&fakeResolver{provider: provider})

	task := &domain.Task{ID: uuid.New(), OrgID: uuid.New(), Goal: "quiz me on something nobody saved"}
	result, err := agent.Execute(context.Background(), task)
	if err != nil || result.Status != domain.StatusSucceeded {
		t.Fatalf("expected success even with no evidence, got status=%v err=%v msg=%s", result.Status, err, result.ErrorMsg)
	}
	if !strings.Contains(provider.lastRequest.UserPrompt, "No saved knowledge was found") {
		t.Errorf("expected the no-evidence prompt to be used, got:\n%s", provider.lastRequest.UserPrompt)
	}
}
