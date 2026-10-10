package integration

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	domainSearch "company-brain/api/internal/domain/search"
	"company-brain/api/internal/governance/access"
	"company-brain/api/internal/infrastructure/database/postgres"
	dochttp "company-brain/api/internal/interfaces/http"
	"company-brain/api/internal/interfaces/mcp/server"
	"github.com/google/uuid"
)

// TestReadAccess_PrivateItems: a private item (visibility 'private',
// created_by = granted) reaches its owner through every read path — every
// retrieval arm, the ask pipeline's prompt and citations, memory recall, MCP
// list/read/ask/export and REST export — and no one else: not a plain
// member, not a workspace admin with every label grant and space role.
func TestReadAccess_PrivateItems(t *testing.T) {
	f := seedReadAccess(t)
	s := buildReadAccessStack(f)
	users := []uuid.UUID{f.plain, f.granted, f.admin}
	owner := f.granted
	priv := f.docPriv.String()

	expect := func(t *testing.T, what string, u uuid.UUID, present bool) {
		t.Helper()
		if present != (u == owner) {
			t.Errorf("%s: private item present=%v for %s, want %v", what, present, f.name(u), u == owner)
		}
	}

	t.Run("retrieval arms", func(t *testing.T) {
		for _, u := range users {
			c := f.caller(u)
			sq := &domainSearch.StructuredQuery{OriginalQuery: "Zebra", OrgID: f.org.String(), UserID: c.UserID, RoleIDs: c.RoleIDs,
				Metadata: map[string]string{"topic": "zebra"}, Entities: []string{"ZEBRA"}, Limit: 10}
			ctx := postgres.WithOrgID(context.Background(), f.org)
			k, err := s.keyword.Retrieve(ctx, sq)
			if err != nil {
				t.Fatal(err)
			}
			expect(t, "keyword", u, docSet(k)[priv])
			sem, err := s.semantic.Retrieve(ctx, sq)
			if err != nil {
				t.Fatal(err)
			}
			expect(t, "semantic", u, docSet(sem)[priv])
			m, err := s.metadata.Retrieve(ctx, sq)
			if err != nil {
				t.Fatal(err)
			}
			expect(t, "metadata", u, docSet(m)[priv])
			g, err := s.graph.Retrieve(ctx, sq)
			if err != nil {
				t.Fatal(err)
			}
			expect(t, "graph", u, docSet(g)[priv])
			readable, err := s.checker.ReadableDocs(ctx, c, []string{priv})
			if err != nil {
				t.Fatal(err)
			}
			expect(t, "checker", u, readable[priv])
		}
	})

	t.Run("ask pipeline and memory recall", func(t *testing.T) {
		for _, u := range users {
			s.llm.reset()
			_, cites, err := s.answer.Ask(f.httpCtx(u), f.org.String(), "Zebra", "", "", "", nil, u.String(), "")
			if err != nil {
				t.Fatal(err)
			}
			prompts := s.llm.all()
			expect(t, "ask prompt", u, strings.Contains(prompts, markPriv))
			expect(t, "ask citations", u, docSet(cites)[priv])
			expect(t, "memory mirror of the private item", u, strings.Contains(prompts, "MEM-PRIV-MARK"))
		}
	})

	t.Run("MCP", func(t *testing.T) {
		for _, u := range users {
			ctx := server.ContextWithSession(postgres.WithOrgID(context.Background(), f.org), server.NewScopedSession(f.org, u, nil))
			s.llm.reset()
			res, err := s.reg.ExecuteTool(ctx, "ask_knowledge", json.RawMessage(`{"question":"Zebra"}`))
			if err != nil {
				t.Fatal(err)
			}
			expect(t, "MCP ask_knowledge", u, strings.Contains(res.(string), priv) || strings.Contains(s.llm.all(), markPriv))
			lst, err := s.reg.ExecuteTool(ctx, "list_documents", json.RawMessage(`{}`))
			if err != nil {
				t.Fatal(err)
			}
			expect(t, "MCP list_documents", u, strings.Contains(lst.(string), "Private Title"))
			_, rerr := s.reg.ExecuteTool(ctx, "read_document", json.RawMessage(`{"document_id":"`+priv+`"}`))
			expect(t, "MCP read_document", u, rerr == nil)
			exp, err := s.reg.ExecuteTool(ctx, "export_knowledge", json.RawMessage(`{}`))
			if err != nil {
				t.Fatal(err)
			}
			expect(t, "MCP export_knowledge", u, strings.Contains(exp.(string), markPriv))
		}
	})

	t.Run("REST export", func(t *testing.T) {
		h := dochttp.NewPortabilityHandler(s.port)
		for _, u := range users {
			b, err := s.port.Export(f.httpCtx(u), f.caller(u), nil)
			if err != nil {
				t.Fatal(err)
			}
			raw, _ := json.Marshal(b)
			expect(t, "Export", u, strings.Contains(string(raw), markPriv))

			req := httptest.NewRequest(http.MethodPost, "/api/v1/knowledge/export", strings.NewReader(`{}`)).WithContext(f.httpCtx(u))
			rec := httptest.NewRecorder()
			h.Export(rec, req)
			expect(t, "POST /knowledge/export", u, strings.Contains(rec.Body.String(), markPriv))
		}
	})

	// Spot check: the owner-only clause is what keeps the admin out. With it
	// removed from the predicate the admin (space member, every grant) would
	// read the item — so this proves the rule, not the fixture.
	t.Run("rule is load-bearing", func(t *testing.T) {
		var adminWouldRead bool
		withoutPrivate := strings.Replace(access.DocReadPredicate("d", 3, 4), "d.visibility IS DISTINCT FROM 'private' OR", "TRUE OR", 1)
		if withoutPrivate == access.DocReadPredicate("d", 3, 4) {
			t.Fatal("private clause not found in the read predicate")
		}
		c := f.caller(f.admin)
		err := f.pool.QueryRow(postgres.WithOrgID(context.Background(), f.org), `SELECT EXISTS (SELECT 1 FROM documents d WHERE d.id = $1 AND d.org_id = $2 AND `+withoutPrivate+`)`,
			f.docPriv, f.org, c.UserArg(), c.RolesArg()).Scan(&adminWouldRead)
		if err != nil {
			t.Fatal(err)
		}
		if !adminWouldRead {
			t.Fatal("fixture: without the private clause the admin should be able to read the item")
		}
	})
}
