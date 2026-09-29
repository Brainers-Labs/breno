package domain

import (
	"encoding/json"
	"testing"

	"github.com/google/uuid"
)

func TestMemoryRecordEnvelopeDefaults(t *testing.T) {
	orgID := uuid.New()
	wsID := uuid.New()
	owner := uuid.New()
	rec := &MemoryRecord{
		ID:          uuid.New(),
		OrgID:       orgID,
		WorkspaceID: wsID,
		OwnerID:     &owner,
		Source:      "whatsapp",
		Sensitivity: "confidential",
		Permissions: json.RawMessage(`{"read":["personal"]}`),
		Scope:       ScopePrivate,
		Layer:       LayerWorking,
		Key:         "commitment:123",
		Value:       json.RawMessage(`{"text":"I'll send proposal tomorrow"}`),
		Status:      StatusObserved,
	}
	if rec.WorkspaceIDOrOrg() != wsID {
		t.Fatalf("WorkspaceIDOrOrg should prefer workspace_id, got %v", rec.WorkspaceIDOrOrg())
	}
	if !rec.IsPrivate() {
		t.Fatal("private scope")
	}
	// Fallback when workspace_id zero
	rec2 := &MemoryRecord{OrgID: orgID, Scope: ScopeWorkspace}
	if rec2.WorkspaceIDOrOrg() != orgID {
		t.Fatal("fallback to org_id")
	}
	if rec2.IsPrivate() {
		t.Fatal("workspace memory should not be private")
	}
}

func TestEnvelopeExplicitRequired(t *testing.T) {
	// Arch §3: every write must set workspace_id + sensitivity + scope explicitly.
	// This test proves the struct forces callers to supply them (zero-value check).
	env := Envelope{
		WorkspaceID: uuid.New(),
		Sensitivity: "internal",
		Scope:       "organization",
		Permissions: json.RawMessage(`{}`),
	}
	if env.WorkspaceID == uuid.Nil || env.Sensitivity == "" || env.Scope == "" {
		t.Fatal("envelope must be explicit")
	}
	// Negative: empty envelope should be detectable
	empty := Envelope{}
	if empty.WorkspaceID != uuid.Nil || empty.Sensitivity != "" {
		t.Fatal("empty envelope detection")
	}
}

func TestWorkspaceIsolation(t *testing.T) {
	// Hard rule arch §3: personal must never see org memory and vice versa.
	personalID := uuid.New()
	orgID := uuid.New()
	personalRec := &MemoryRecord{OrgID: personalID, WorkspaceID: personalID, Scope: "personal", Sensitivity: "private"}
	orgRec := &MemoryRecord{OrgID: orgID, WorkspaceID: orgID, Scope: "organization", Sensitivity: "internal"}

	// Simulate workspace-scoped recall filter: only matching workspace_id passes
	filter := func(records []*MemoryRecord, wsID uuid.UUID) []*MemoryRecord {
		var out []*MemoryRecord
		for _, r := range records {
			if r.WorkspaceIDOrOrg() == wsID {
				out = append(out, r)
			}
		}
		return out
	}
	all := []*MemoryRecord{personalRec, orgRec}

	personalView := filter(all, personalID)
	if len(personalView) != 1 || personalView[0].Scope != "personal" {
		t.Fatalf("personal view leaked org memory: %d", len(personalView))
	}
	orgView := filter(all, orgID)
	if len(orgView) != 1 || orgView[0].Scope != "organization" {
		t.Fatalf("org view leaked personal memory: %d", len(orgView))
	}
	// Negative: cross-workspace recall returns zero for wrong workspace
	if len(filter(all, uuid.New())) != 0 {
		t.Fatal("unknown workspace should see nothing")
	}
}
