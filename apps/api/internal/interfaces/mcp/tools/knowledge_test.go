package tools

import (
	"context"
	"encoding/json"
	"testing"

	"company-brain/api/internal/domain/entities"
	"company-brain/api/internal/interfaces/mcp/registry"
	"company-brain/api/internal/interfaces/mcp/server"

	"github.com/google/uuid"
)

type fakeDocRepo struct {
	byID map[string]*entities.Document
}

func (f *fakeDocRepo) Create(_ context.Context, _ *entities.Document) error { return nil }
func (f *fakeDocRepo) GetByID(_ context.Context, id string) (*entities.Document, error) {
	if d, ok := f.byID[id]; ok {
		return d, nil
	}
	return nil, nil
}
func (f *fakeDocRepo) GetByIDForOrg(_ context.Context, id, orgID string) (*entities.Document, error) {
	d, ok := f.byID[id]
	if !ok || d.OrgID != orgID {
		return nil, nil
	}
	return d, nil
}
func (f *fakeDocRepo) GetByHash(_ context.Context, _ string) (*entities.Document, error) {
	return nil, nil
}
func (f *fakeDocRepo) GetBySourceURL(_ context.Context, _, _ string) (*entities.Document, error) {
	return nil, nil
}
func (f *fakeDocRepo) ListByOrg(_ context.Context, orgID string) ([]*entities.Document, error) {
	var out []*entities.Document
	for _, d := range f.byID {
		if d.OrgID == orgID {
			out = append(out, d)
		}
	}
	return out, nil
}
func (f *fakeDocRepo) ListByOrgPage(_ context.Context, orgID string, _, _ int) ([]*entities.Document, error) {
	return f.ListByOrg(context.Background(), orgID)
}
func (f *fakeDocRepo) ListByOrgPaginated(_ context.Context, orgID, _ string, _ int) ([]*entities.Document, string, error) {
	docs, _ := f.ListByOrg(context.Background(), orgID)
	return docs, "", nil
}
func (f *fakeDocRepo) Update(_ context.Context, _ *entities.Document) error        { return nil }
func (f *fakeDocRepo) UpdateTags(_ context.Context, _, _ string, _ []string) error { return nil }
func (f *fakeDocRepo) Delete(_ context.Context, _ string) error                    { return nil }
func (f *fakeDocRepo) CreateShare(_ context.Context, _ string) (string, error)     { return "", nil }
func (f *fakeDocRepo) GetByShareToken(_ context.Context, _ string) (*entities.Document, error) {
	return nil, nil
}
func (f *fakeDocRepo) CreateLink(_ context.Context, _, _, _, _ string) error { return nil }
func (f *fakeDocRepo) DeleteLink(_ context.Context, _, _, _ string) error    { return nil }
func (f *fakeDocRepo) LinkedDocumentIDs(_ context.Context, _, _ string) ([]string, error) {
	return nil, nil
}

type fakeEnforcer struct {
	allowed map[uuid.UUID]map[string]bool
}

func (f *fakeEnforcer) EnforceRead(_ context.Context, _, actorID uuid.UUID, _ []uuid.UUID, sens string) error {
	if sens == "" {
		sens = "internal"
	}
	if sens == "public" || sens == "internal" {
		return nil
	}
	if m, ok := f.allowed[actorID]; ok && m[sens] {
		return nil
	}
	return &enforcerDenied{sens: sens}
}

type enforcerDenied struct{ sens string }

func (e *enforcerDenied) Error() string {
	return "forbidden: sensitivity \"" + e.sens + "\" not granted"
}

func ctxWithSession(orgID, userID uuid.UUID) context.Context {
	sess := server.NewSession(orgID, userID)
	return server.ContextWithSession(context.Background(), sess)
}

func TestKnowledgeListDocumentsWorkspaceIsolation(t *testing.T) {
	personalID := uuid.New()
	orgID := uuid.New()
	docP := &entities.Document{ID: "doc-p", OrgID: personalID.String(), Title: "Personal Plan", Sensitivity: "internal"}
	docO := &entities.Document{ID: "doc-o", OrgID: orgID.String(), Title: "Org Roadmap", Sensitivity: "internal"}
	repo := &fakeDocRepo{byID: map[string]*entities.Document{"doc-p": docP, "doc-o": docO}}
	reg := registry.NewToolRegistry()
	RegisterKnowledgeTools(reg, KnowledgeDeps{Docs: repo, LabelEnforcer: &fakeEnforcer{allowed: map[uuid.UUID]map[string]bool{}}})

	personalUser := uuid.New()
	orgUser := uuid.New()

	// Personal sees only personal.
	resP, err := reg.ExecuteTool(ctxWithSession(personalID, personalUser), "list_documents", json.RawMessage(`{}`))
	if err != nil {
		t.Fatalf("personal list: %v", err)
	}
	txtP, _ := resP.(string)
	var outP []map[string]interface{}
	_ = json.Unmarshal([]byte(txtP), &outP)
	if len(outP) != 1 || outP[0]["id"] != "doc-p" {
		t.Fatalf("personal expected 1 doc-p, got %v", outP)
	}

	// Org sees only org.
	resO, err := reg.ExecuteTool(ctxWithSession(orgID, orgUser), "list_documents", json.RawMessage(`{}`))
	if err != nil {
		t.Fatalf("org list: %v", err)
	}
	txtO, _ := resO.(string)
	var outO []map[string]interface{}
	_ = json.Unmarshal([]byte(txtO), &outO)
	if len(outO) != 1 || outO[0]["id"] != "doc-o" {
		t.Fatalf("org expected 1 doc-o, got %v", outO)
	}

	// Unknown workspace sees nothing.
	resU, _ := reg.ExecuteTool(ctxWithSession(uuid.New(), uuid.New()), "list_documents", json.RawMessage(`{}`))
	txtU, _ := resU.(string)
	var outU []map[string]interface{}
	_ = json.Unmarshal([]byte(txtU), &outU)
	if len(outU) != 0 {
		t.Fatalf("unknown workspace expected 0, got %v", outU)
	}
}

func TestKnowledgeReadDocumentSensitivityDenied(t *testing.T) {
	orgID := uuid.New()
	staffID := uuid.New()
	hrID := uuid.New()
	doc := &entities.Document{ID: "doc-conf", OrgID: orgID.String(), Title: "Salary", Sensitivity: "confidential"}
	repo := &fakeDocRepo{byID: map[string]*entities.Document{"doc-conf": doc}}
	enforcer := &fakeEnforcer{allowed: map[uuid.UUID]map[string]bool{hrID: {"confidential": true}}}
	reg := registry.NewToolRegistry()
	RegisterKnowledgeTools(reg, KnowledgeDeps{Docs: repo, LabelEnforcer: enforcer})

	// Staff without grant -> 403
	_, err := reg.ExecuteTool(ctxWithSession(orgID, staffID), "read_document", json.RawMessage(`{"document_id":"doc-conf"}`))
	if err == nil {
		t.Fatalf("staff should be denied confidential")
	}
	if err.Error() != "forbidden: sensitivity \"confidential\" not granted" {
		t.Fatalf("unexpected error: %v", err)
	}

	// HR with grant -> allowed
	res, err := reg.ExecuteTool(ctxWithSession(orgID, hrID), "read_document", json.RawMessage(`{"document_id":"doc-conf"}`))
	if err != nil {
		t.Fatalf("HR should be allowed: %v", err)
	}
	if res == nil {
		t.Fatalf("HR expected result")
	}

	// Cross-workspace: doc belongs to org, personal session tries to read -> not found
	personalID := uuid.New()
	_, err = reg.ExecuteTool(ctxWithSession(personalID, staffID), "read_document", json.RawMessage(`{"document_id":"doc-conf"}`))
	if err == nil || err.Error() != "document not found" {
		t.Fatalf("cross-workspace should be not found, got %v", err)
	}
}

func TestKnowledgeListDocumentsSensitivityFiltering(t *testing.T) {
	orgID := uuid.New()
	user := uuid.New()
	docs := map[string]*entities.Document{
		"d1": {ID: "d1", OrgID: orgID.String(), Title: "Public", Sensitivity: "public"},
		"d2": {ID: "d2", OrgID: orgID.String(), Title: "Confidential", Sensitivity: "confidential"},
	}
	repo := &fakeDocRepo{byID: docs}
	reg := registry.NewToolRegistry()
	RegisterKnowledgeTools(reg, KnowledgeDeps{Docs: repo, LabelEnforcer: &fakeEnforcer{allowed: map[uuid.UUID]map[string]bool{}}})
	res, _ := reg.ExecuteTool(ctxWithSession(orgID, user), "list_documents", json.RawMessage(`{}`))
	txt, _ := res.(string)
	var out []map[string]interface{}
	_ = json.Unmarshal([]byte(txt), &out)
	if len(out) != 1 || out[0]["id"] != "d1" {
		t.Fatalf("staff should see only public, got %v", out)
	}
}

func TestKnowledgeAskAndExportRequireService(t *testing.T) {
	orgID := uuid.New()
	user := uuid.New()
	reg := registry.NewToolRegistry()
	RegisterKnowledgeTools(reg, KnowledgeDeps{Docs: &fakeDocRepo{byID: map[string]*entities.Document{}}})
	_, err := reg.ExecuteTool(ctxWithSession(orgID, user), "ask_knowledge", json.RawMessage(`{"question":"hello"}`))
	if err == nil || err.Error() != "answer service not configured" {
		t.Fatalf("ask without service should error, got %v", err)
	}
	_, err = reg.ExecuteTool(ctxWithSession(orgID, user), "export_knowledge", json.RawMessage(`{}`))
	if err == nil || err.Error() != "portability service not configured" {
		t.Fatalf("export without service should error, got %v", err)
	}
}

func TestKnowledgeAskEmptyQuestion(t *testing.T) {
	orgID := uuid.New()
	user := uuid.New()
	reg := registry.NewToolRegistry()
	RegisterKnowledgeTools(reg, KnowledgeDeps{Docs: &fakeDocRepo{byID: map[string]*entities.Document{}}})
	_, err := reg.ExecuteTool(ctxWithSession(orgID, user), "ask_knowledge", json.RawMessage(`{"question":""}`))
	if err == nil || err.Error() != "a question is required" {
		t.Fatalf("empty question should error, got %v", err)
	}
}
