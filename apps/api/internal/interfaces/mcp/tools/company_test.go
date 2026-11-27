package tools

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"company-brain/api/internal/interfaces/mcp/registry"
	"company-brain/api/internal/interfaces/mcp/server"

	"github.com/google/uuid"
)

type fakeCompanyReader struct {
	gotOrg  uuid.UUID
	gotUser uuid.UUID
	out     *CompanyContext
	err     error
}

func (f *fakeCompanyReader) Context(_ context.Context, orgID, userID uuid.UUID) (*CompanyContext, error) {
	f.gotOrg = orgID
	f.gotUser = userID
	return f.out, f.err
}

func TestCompanyContextTool(t *testing.T) {
	org, user := uuid.New(), uuid.New()
	reader := &fakeCompanyReader{out: &CompanyContext{
		Workspace: WorkspaceSummary{ID: org.String(), Name: "Acme"},
		Caller:    CallerSummary{UserID: user.String(), Role: "owner"},
		Counts:    CompanyCounts{Members: 7, Spaces: 3, Sources: 4},
	}}
	reg := registry.NewToolRegistry()
	RegisterCompanyTools(reg, CompanyDeps{Reader: reader})

	ctx := server.ContextWithSession(context.Background(), server.NewScopedSession(org, user, []string{"read"}))
	got, err := reg.ExecuteTool(ctx, "company_context", json.RawMessage(`{}`))
	if err != nil {
		t.Fatalf("execute: %v", err)
	}
	out, ok := got.(*CompanyContext)
	if !ok {
		t.Fatalf("result type = %T", got)
	}
	if out.Workspace.Name != "Acme" || out.Caller.Role != "owner" || out.Counts.Members != 7 {
		t.Fatalf("unexpected context: %+v", out)
	}
	if reader.gotOrg != org || reader.gotUser != user {
		t.Fatalf("reader got org=%s user=%s", reader.gotOrg, reader.gotUser)
	}
}

func TestCompanyContextRequiresSession(t *testing.T) {
	reg := registry.NewToolRegistry()
	RegisterCompanyTools(reg, CompanyDeps{Reader: &fakeCompanyReader{out: &CompanyContext{}}})
	if _, err := reg.ExecuteTool(context.Background(), "company_context", json.RawMessage(`{}`)); err == nil {
		t.Fatal("expected an error without an authenticated session")
	}
}

func TestCompanyContextPropagatesReaderError(t *testing.T) {
	org, user := uuid.New(), uuid.New()
	reg := registry.NewToolRegistry()
	RegisterCompanyTools(reg, CompanyDeps{Reader: &fakeCompanyReader{err: errors.New("db down")}})
	ctx := server.ContextWithSession(context.Background(), server.NewScopedSession(org, user, []string{"read"}))
	if _, err := reg.ExecuteTool(ctx, "company_context", json.RawMessage(`{}`)); err == nil {
		t.Fatal("expected the reader error")
	}
}

func TestCompanyContextReadScope(t *testing.T) {
	org, user := uuid.New(), uuid.New()
	if !server.NewScopedSession(org, user, []string{"read"}).AllowsTool("company_context") {
		t.Fatal("read scope should allow company_context")
	}
	if server.NewScopedSession(org, user, []string{"write"}).AllowsTool("company_context") {
		t.Fatal("write-only scope must not allow company_context")
	}
}
