package integration

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	appGraph "company-brain/api/internal/application/graph"
	appHygiene "company-brain/api/internal/application/hygiene"
	appSpaces "company-brain/api/internal/application/spaces"
	connApp "company-brain/api/internal/connector/application"
	"company-brain/api/internal/connector/domain"
	connInfra "company-brain/api/internal/connector/infrastructure"
	connIface "company-brain/api/internal/connector/interfaces"
	"company-brain/api/internal/infrastructure/database/postgres"
	dochttp "company-brain/api/internal/interfaces/http"
	"company-brain/api/internal/middleware"
	"company-brain/api/internal/security"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

// TestKnowledgeMutationPermissions drives the real route table (the same
// KnowledgeRoutes / GraphHandler.RegisterRoutes / ConnectorHandler.
// RegisterRoutes the server mounts) behind the real Authenticate middleware,
// with live memberships, and checks every role against the knowledge write
// rule (spaces.WriteRule) and the manager-only gates.
func TestKnowledgeMutationPermissions(t *testing.T) {
	pool := testPool(t)
	client := &postgres.Client{Pool: pool}
	log := slog.New(slog.NewTextHandler(io.Discard, nil))

	org := uuid.New()
	ctx := orgScope(org)
	users := map[string]uuid.UUID{
		"owner": uuid.New(), "admin": uuid.New(), "member": uuid.New(), "viewer": uuid.New(),
		// outsider: a member with no role in the restricted space.
		"outsider": uuid.New(),
		// contrib / spaceviewer: members holding that role in the restricted space.
		"contrib": uuid.New(), "spaceviewer": uuid.New(),
	}
	wsRole := map[string]string{
		"owner": "owner", "admin": "admin", "member": "member", "viewer": "viewer",
		"outsider": "member", "contrib": "member", "spaceviewer": "member",
	}
	restricted, open := uuid.New(), uuid.New()
	var allUsers []uuid.UUID
	for _, id := range users {
		allUsers = append(allUsers, id)
	}
	t.Cleanup(func() {
		c := orgScope(org)
		_, _ = pool.Exec(c, `DELETE FROM knowledge_shares WHERE org_id = $1`, org)
		_, _ = pool.Exec(c, `DELETE FROM documents WHERE org_id = $1`, org)
		_, _ = pool.Exec(c, `DELETE FROM knowledge_space_members WHERE space_id = ANY($1)`, []uuid.UUID{restricted, open})
		_, _ = pool.Exec(c, `DELETE FROM knowledge_spaces WHERE org_id = $1`, org)
		_, _ = pool.Exec(c, `DELETE FROM connectors WHERE org_id = $1`, org)
		_, _ = pool.Exec(c, `DELETE FROM organization_members WHERE org_id = $1`, org)
		_, _ = pool.Exec(c, `DELETE FROM organizations WHERE id = $1`, org)
		_, _ = pool.Exec(c, `DELETE FROM users WHERE id = ANY($1)`, allUsers)
	})

	mustExec(t, context.Background(), pool, `INSERT INTO organizations (id, name) VALUES ($1, 'Knowledge RBAC')`, org)
	for name, id := range users {
		mustExec(t, context.Background(), pool, `INSERT INTO users (id, email, status) VALUES ($1, $2, 'active')`, id, id.String()+"@example.test")
		mustExec(t, context.Background(), pool, `INSERT INTO organization_members (org_id, user_id, role) VALUES ($1, $2, $3)`, org, id, wsRole[name])
	}
	mustExec(t, orgScope(org), pool, `INSERT INTO knowledge_spaces (id, org_id, slug, name, visibility, created_by) VALUES
		($1, $3, $5, 'Restricted', 'restricted', $4),
		($2, $3, $6, 'Open', 'open', $4)`, restricted, open, org, users["owner"], "r-"+restricted.String()[:8], "o-"+open.String()[:8])
	mustExec(t, context.Background(), pool, `INSERT INTO knowledge_space_members (space_id, user_id, role) VALUES
		($1, $2, 'owner'), ($1, $3, 'contributor'), ($1, $4, 'viewer'), ($5, $2, 'owner')`,
		restricted, users["owner"], users["contrib"], users["spaceviewer"], open)

	newDoc := func(space *uuid.UUID) string {
		t.Helper()
		id := uuid.New()
		mustExec(t, orgScope(org), pool, `INSERT INTO documents (id, org_id, title, content_hash, storage_path, status, space_id)
			VALUES ($1, $2, 'Doc', $3, '', 'completed', $4)`, id, org, "h-"+id.String(), space)
		return id.String()
	}

	// The server's route table, minus rate limiting / idempotency.
	spacesSvc := appSpaces.NewService(client, log)
	docH := dochttp.NewDocumentHandler(nil, postgres.NewDocumentRepository(client), postgres.NewProcessingJobRepository(client), nil, log)
	docH.SetSpaces(spacesSvc)
	graphH := dochttp.NewGraphHandler(nil, nil, nil, nil, log)
	graphH.SetMergeService(appGraph.NewMergeService(client, log))
	connRepo := connInfra.NewPostgresConnectorRepository(pool)
	connH := connIface.NewConnectorHandler(connRepo, nil, connApp.NewConnectorRegistry(), nil, log)

	jwt, err := security.NewJWTProvider("integration-test-secret-that-is-long-enough")
	if err != nil {
		t.Fatal(err)
	}
	auth := middleware.NewAuthMiddleware(jwt, client, nil)
	router := chi.NewRouter()
	router.Route("/api/v1", func(r chi.Router) {
		r.Use(auth.Authenticate)
		dochttp.KnowledgeRoutes{
			Documents:   docH,
			Spaces:      dochttp.NewSpacesHandler(spacesSvc),
			Hygiene:     dochttp.NewHygieneHandler(appHygiene.NewService(client, log)),
			Collections: dochttp.NewCollectionsHandler(nil),
			Manage:      middleware.RequireManager,
		}.Mount(r)
		r.Route("/graph", func(r chi.Router) { graphH.RegisterRoutes(r, middleware.RequireManager) })
		r.Route("/connectors", func(r chi.Router) { connH.RegisterRoutes(r, middleware.RequireManager) })
	})

	call := func(who, method, path string, body any) (int, string) {
		t.Helper()
		tok, err := jwt.GenerateToken(security.JWTClaims{UserID: users[who], OrganizationID: org, Role: "member"})
		if err != nil {
			t.Fatal(err)
		}
		var rd io.Reader
		if body != nil {
			b, _ := json.Marshal(body)
			rd = strings.NewReader(string(b))
		}
		req := httptest.NewRequest(method, "/api/v1"+path, rd)
		req.Header.Set("Authorization", "Bearer "+tok)
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		return rec.Code, rec.Body.String()
	}
	expect := func(name string, got int, body string, want int) {
		t.Helper()
		if got != want {
			t.Errorf("%s: status %d, want %d (body %s)", name, got, want, body)
		}
		if want == http.StatusForbidden && !strings.Contains(body, `"code"`) {
			t.Errorf("%s: 403 without the error envelope: %s", name, body)
		}
	}
	notForbidden := func(name string, got int, body string) {
		t.Helper()
		if got == http.StatusForbidden || got == http.StatusUnauthorized {
			t.Errorf("%s: status %d, want allowed (body %s)", name, got, body)
		}
	}
	r, o := restricted, open

	t.Run("delete", func(t *testing.T) {
		cases := []struct {
			who   string
			space *uuid.UUID
			want  int
		}{
			// Commons items: managers only.
			{"owner", nil, 200}, {"admin", nil, 200}, {"member", nil, 403}, {"viewer", nil, 403}, {"outsider", nil, 403},
			// Restricted space: readers with owner/contributor role, or managers who can read it.
			{"owner", &r, 200}, {"contrib", &r, 200}, {"spaceviewer", &r, 403}, {"viewer", &r, 403},
			{"outsider", &r, 404}, {"admin", &r, 404},
			// Open space: readable by all, deletable by managers / space contributors.
			{"member", &o, 403}, {"admin", &o, 200},
		}
		for _, c := range cases {
			doc := newDoc(c.space)
			code, body := call(c.who, http.MethodDelete, "/documents/"+doc, nil)
			expect(c.who+" delete in "+spaceName(c.space, r, o), code, body, c.want)
			var gone bool
			_ = pool.QueryRow(ctx, `SELECT deleted_at IS NOT NULL FROM documents WHERE id = $1`, doc).Scan(&gone)
			if c.want != 200 && gone {
				t.Errorf("%s: document deleted despite %d", c.who, code)
			}
		}
	})

	t.Run("update tags", func(t *testing.T) {
		cases := []struct {
			who   string
			space *uuid.UUID
			want  int
		}{
			{"owner", nil, 200}, {"admin", nil, 200}, {"member", nil, 200}, {"outsider", nil, 200}, {"viewer", nil, 403},
			{"contrib", &r, 200}, {"owner", &r, 200}, {"spaceviewer", &r, 403}, {"outsider", &r, 404}, {"admin", &r, 404},
			{"member", &o, 403}, {"admin", &o, 200},
		}
		for _, c := range cases {
			doc := newDoc(c.space)
			code, body := call(c.who, http.MethodPatch, "/documents/"+doc+"/tags", map[string]any{"tags": []string{"x"}})
			expect(c.who+" tags in "+spaceName(c.space, r, o), code, body, c.want)
		}
	})

	t.Run("share", func(t *testing.T) {
		cases := []struct {
			who   string
			space *uuid.UUID
			want  int
		}{
			{"member", nil, 201}, {"viewer", nil, 403},
			{"contrib", &r, 201}, {"spaceviewer", &r, 403}, {"outsider", &r, 404}, {"admin", &r, 404},
		}
		for _, c := range cases {
			doc := newDoc(c.space)
			code, body := call(c.who, http.MethodPost, "/documents/"+doc+"/shares", map[string]string{"user_id": users["member"].String()})
			expect(c.who+" share in "+spaceName(c.space, r, o), code, body, c.want)
		}
		// Revoking is scoped to the document named in the path.
		docA, docB := newDoc(nil), newDoc(nil)
		code, body := call("member", http.MethodPost, "/documents/"+docA+"/shares", map[string]string{"user_id": users["outsider"].String()})
		expect("member share A", code, body, 201)
		var sh struct {
			Data struct {
				ID string `json:"id"`
			} `json:"data"`
		}
		_ = json.Unmarshal([]byte(body), &sh)
		_, _ = call("member", http.MethodDelete, "/documents/"+docB+"/shares/"+sh.Data.ID, nil)
		var still bool
		_ = pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM knowledge_shares WHERE object_id = $1)`, docA).Scan(&still)
		if !still {
			t.Error("revoking through another document removed the share")
		}
	})

	t.Run("assign to space", func(t *testing.T) {
		rs := restricted.String()
		cases := []struct {
			name, who string
			space     *uuid.UUID
			target    string
			want      int
		}{
			{"commons→restricted", "contrib", nil, rs, 200},
			{"commons→restricted", "member", nil, rs, 403},
			{"commons→restricted", "admin", nil, rs, 200},
			{"commons→restricted", "viewer", nil, rs, 403},
			{"restricted→commons", "contrib", &r, "", 200},
			{"restricted→commons", "spaceviewer", &r, "", 403},
			{"restricted→commons", "outsider", &r, "", 404},
		}
		for _, c := range cases {
			doc := newDoc(c.space)
			code, body := call(c.who, http.MethodPut, "/documents/"+doc+"/space", map[string]string{"space_id": c.target})
			expect(c.who+" assign "+c.name, code, body, c.want)
		}
	})

	t.Run("connectors", func(t *testing.T) {
		create := map[string]any{"name": "x", "provider_name": "no-such-provider"}
		for _, who := range []string{"owner", "admin"} {
			code, body := call(who, http.MethodPost, "/connectors/", create)
			notForbidden(who+" create connector", code, body)
		}
		for _, who := range []string{"member", "viewer"} {
			code, body := call(who, http.MethodPost, "/connectors/", create)
			expect(who+" create connector", code, body, 403)
		}
		for _, who := range []string{"member", "viewer"} {
			code, body := call(who, http.MethodGet, "/connectors/", nil)
			expect(who+" list connectors", code, body, 200)
		}

		mk := func() string {
			c := &domain.Connector{ID: uuid.NewString(), OrgID: org.String(), Name: "gh", ProviderName: "github",
				State: domain.StateDisconnected, SyncPolicy: domain.SyncPolicyManualOnly, Enabled: true,
				CreatedAt: time.Now(), UpdatedAt: time.Now()}
			if err := connRepo.CreateConnector(ctx, c); err != nil {
				t.Fatalf("seed connector: %v", err)
			}
			return c.ID
		}
		id := mk()
		for _, who := range []string{"member", "viewer"} {
			code, body := call(who, http.MethodDelete, "/connectors/"+id, nil)
			expect(who+" delete connector", code, body, 403)
		}
		code, body := call("admin", http.MethodDelete, "/connectors/"+id, nil)
		expect("admin delete connector", code, body, 200)
		code, body = call("owner", http.MethodDelete, "/connectors/"+mk(), nil)
		expect("owner delete connector", code, body, 200)
	})

	t.Run("hygiene run", func(t *testing.T) {
		for who, want := range map[string]int{"owner": 200, "admin": 200, "member": 403, "viewer": 403} {
			code, body := call(who, http.MethodPost, "/hygiene/run", nil)
			expect(who+" hygiene run", code, body, want)
		}
	})

	t.Run("graph merge and discovery", func(t *testing.T) {
		path := "/graph/merge-candidates/" + uuid.NewString() + "/reject"
		for _, who := range []string{"owner", "admin"} {
			code, body := call(who, http.MethodPost, path, nil)
			notForbidden(who+" graph merge", code, body)
		}
		for _, who := range []string{"member", "viewer", "outsider"} {
			code, body := call(who, http.MethodPost, path, nil)
			expect(who+" graph merge", code, body, 403)
			code, body = call(who, http.MethodPost, "/graph/discovery/run", nil)
			expect(who+" discovery run", code, body, 403)
			code, body = call(who, http.MethodPost, "/graph/relationship-candidates/"+uuid.NewString()+"/approve", nil)
			expect(who+" relationship approval", code, body, 403)
		}
	})
}

func spaceName(s *uuid.UUID, restricted, open uuid.UUID) string {
	switch {
	case s == nil:
		return "commons"
	case *s == restricted:
		return "restricted space"
	case *s == open:
		return "open space"
	}
	return "space"
}
