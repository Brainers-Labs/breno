package actions

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"company-brain/api/internal/shared/types"
	"company-brain/api/internal/workspace"

	"github.com/google/uuid"
)

type fakeLLM struct {
	response string
}

func (f *fakeLLM) GenerateText(ctx context.Context, systemPrompt, userPrompt string) (string, error) {
	return f.response, nil
}

func TestDraftServiceWithLLM(t *testing.T) {
	ctx := context.Background()
	llmJSON := `{"to":"bob@example.com","subject":"Draft from LLM","body":"Generated content"}`
	draftSvc := NewDraftService(&fakeLLM{response: "```json\n" + llmJSON + "\n```"})

	payload, err := draftSvc.GenerateDraft(ctx, "gmail", "email_send", "Draft email to Bob", "Discuss roadmap")
	if err != nil {
		t.Fatalf("generate draft failed: %v", err)
	}

	var m map[string]string
	if err := json.Unmarshal(payload, &m); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if m["to"] != "bob@example.com" || m["subject"] != "Draft from LLM" {
		t.Fatalf("unexpected draft content: %v", m)
	}
}

func TestPrepareActionServiceAndHandler(t *testing.T) {
	orgID := uuid.New()
	actor := uuid.New()
	ws := workspace.Workspace{ID: orgID, Type: workspace.TypeOrganization, Name: "Acme"}
	members := map[string]bool{actor.String() + ":" + orgID.String(): true}
	wsMap := map[uuid.UUID]workspace.Workspace{orgID: ws}
	audit := &fakeAudit{}
	wf := &fakeWorkflow{}

	svc, _, _ := setupService(members, wsMap, false, audit, wf)
	h := NewHandler(svc, nil)

	// Prepare an action at Level 2
	body := `{"workspace_id":"` + orgID.String() + `","connector_key":"slack","action":"slack_post","prompt":"Announce launch","context":"All systems nominal"}`
	req := httptest.NewRequest(http.MethodPost, "/actions/prepare", bytes.NewBufferString(body))
	rc := &types.RequestContext{Identity: &types.Identity{UserID: actor, OrganizationID: orgID}}
	req = req.WithContext(types.ToContext(req.Context(), rc))
	w := httptest.NewRecorder()

	h.Prepare(w, req)
	if w.Code != http.StatusAccepted {
		t.Fatalf("prepare got status %d %s", w.Code, w.Body.String())
	}

	var resp struct {
		Success bool   `json:"success"`
		Data    Action `json:"data"`
	}
	if err := json.NewDecoder(w.Body).Decode(&resp); err != nil {
		t.Fatalf("decode: %v", err)
	}

	a := resp.Data
	if a.LadderLevel != 2 {
		t.Fatalf("expected ladder level 2, got %d", a.LadderLevel)
	}
	if a.Status != StatusRequiresApproval {
		t.Fatalf("expected StatusRequiresApproval for prepared action, got %s", a.Status)
	}
	if wf.called == 0 {
		t.Fatalf("expected workflow gate RequestApproval to be called for Level 2 prepared action")
	}
}
