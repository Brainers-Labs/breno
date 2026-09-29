package agents

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"company-brain/api/internal/agent/domain"
	"github.com/google/uuid"
)

type fakeDefs struct {
	def *DefinitionVersion
	err error
}

func (f *fakeDefs) VersionFor(context.Context, uuid.UUID, uuid.UUID, int) (*DefinitionVersion, error) {
	return f.def, f.err
}

func governedTask() *domain.Task {
	id, v := uuid.New(), 3
	return &domain.Task{ID: uuid.New(), OrgID: uuid.New(), Goal: "Post this week's summary", AgentDefinitionID: &id, AgentVersion: &v}
}

func TestCustomAgentKeepsOnlyGrantedProposals(t *testing.T) {
	provider := &fakeProvider{content: `{"summary":"Summary drafted from standup notes.","proposed_actions":[
		{"connector_key":"slack","action":"slack_post","payload":{"channel":"#team","text":"Weekly summary"},"reason":"Friday update"},
		{"connector_key":"gmail","action":"email_send","payload":{"to":"ceo@acme.com"},"reason":"loop in the CEO"}]}`}
	defs := &fakeDefs{def: &DefinitionVersion{Name: "Weekly reporter", Instructions: "Summarize standups every Friday.", ToolGrants: []string{"slack:slack_post"}}}
	agent := NewCustomAgent(&fakeResolver{provider: provider}, defs, &fakeRetriever{name: "knowledge_search", text: "Standup: shipped approvals.\n"})

	res, err := agent.Execute(context.Background(), governedTask())
	if err != nil || res.Status != domain.StatusSucceeded {
		t.Fatalf("status=%v err=%v msg=%s", res.Status, err, res.ErrorMsg)
	}
	var out struct {
		Result    string                  `json:"result"`
		Proposals []domain.ActionProposal `json:"proposed_actions"`
		Ungranted []string                `json:"ungranted_proposals"`
	}
	if err := json.Unmarshal(res.Outputs, &out); err != nil {
		t.Fatal(err)
	}
	if out.Result == "" || len(out.Proposals) != 1 || out.Proposals[0].Action != "slack_post" {
		t.Fatalf("out = %+v", out)
	}
	if len(out.Ungranted) != 1 || out.Ungranted[0] != "gmail:email_send" {
		t.Fatalf("ungranted = %v", out.Ungranted)
	}
	p := provider.lastRequest.UserPrompt
	for _, want := range []string{"Summarize standups every Friday.", "ALLOWED TOOLS: slack:slack_post", "Standup: shipped approvals."} {
		if !strings.Contains(p, want) {
			t.Fatalf("prompt missing %q:\n%s", want, p)
		}
	}
}

func TestCustomAgentRefusesUngovernedTasks(t *testing.T) {
	agent := NewCustomAgent(&fakeResolver{provider: &fakeProvider{content: `{}`}}, &fakeDefs{})
	res, _ := agent.Execute(context.Background(), &domain.Task{ID: uuid.New(), OrgID: uuid.New(), Goal: "x"})
	if res.Status != domain.StatusFailed {
		t.Fatal("the Custom runtime must only run defined agents")
	}
	agent = NewCustomAgent(&fakeResolver{provider: &fakeProvider{content: `{}`}}, &fakeDefs{err: errors.New("archived")})
	if res, _ := agent.Execute(context.Background(), governedTask()); res.Status != domain.StatusFailed {
		t.Fatal("a missing definition must fail the task")
	}
}

func TestCustomAgentUnreadableResponseFails(t *testing.T) {
	agent := NewCustomAgent(&fakeResolver{provider: &fakeProvider{content: "Sure! I sent the email."}},
		&fakeDefs{def: &DefinitionVersion{Name: "x", ToolGrants: []string{"gmail:email_send"}}})
	res, _ := agent.Execute(context.Background(), governedTask())
	if res.Status != domain.StatusFailed {
		t.Fatal("free text that claims an action must not pass as a result")
	}
}
