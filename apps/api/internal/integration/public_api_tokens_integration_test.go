package integration

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"company-brain/api/internal/application/platform"
	"company-brain/api/internal/application/portability"
	appSearch "company-brain/api/internal/application/search"
	appSpaces "company-brain/api/internal/application/spaces"
	connApp "company-brain/api/internal/connector/application"
	connInfra "company-brain/api/internal/connector/infrastructure"
	connIface "company-brain/api/internal/connector/interfaces"
	"company-brain/api/internal/governance/access"
	"company-brain/api/internal/governance/labels"
	"company-brain/api/internal/infrastructure/database/postgres"
	infraSearch "company-brain/api/internal/infrastructure/search"
	"company-brain/api/internal/integrations"
	dochttp "company-brain/api/internal/interfaces/http"
	"company-brain/api/internal/metering"
	"company-brain/api/internal/middleware"
	"company-brain/api/internal/security"
	"company-brain/api/internal/shared/response"
	"company-brain/api/internal/trust"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

type memCounter struct {
	mu sync.Mutex
	n  map[string]int64
}

func (m *memCounter) Incr(_ context.Context, key string, _ time.Duration) (int64, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.n == nil {
		m.n = map[string]int64{}
	}
	m.n[key]++
	return m.n[key], nil
}

// publicAPIServer is the server's public route tables behind the real
// Authenticate middleware with personal access tokens enabled.
type publicAPIServer struct {
	router http.Handler
	audit  *recordingAudit
}

func newPublicAPIServer(t *testing.T, f *readAccessFixture, perToken int64) *publicAPIServer {
	t.Helper()
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	// The read-access fixture's retrieval/answer/export stack, without the
	// MCP registry (not part of the REST surface).
	checker := access.NewChecker(f.pool)
	keyword := appSearch.NewKeywordRetriever(f.client)
	semantic := appSearch.NewSemanticRetriever(stubEmbedder{}, infraSearch.NewPostgresSimilarityProvider(f.client))
	metadata := appSearch.NewMetadataRetriever(f.client)
	graph := appSearch.NewGraphRetriever(stubGraph{f: f}, checker)
	hybrid := appSearch.NewHybridRetriever(keyword, semantic, graph, metadata)
	llm := &recordingLLM{}
	engine := trust.NewTrustEngine(f.client, llm, log)
	answer := appSearch.NewAnswerService(appSearch.NewQueryAnalyzer(), hybrid, appSearch.NewRankingService(f.client),
		appSearch.NewContextBuilder(f.client), appSearch.NewPromptBuilder(), llm,
		infraSearch.NewPostgresSearchRepository(f.client), appSearch.NewAnalyticsService(log), engine, trust.NewTelemetryCollector(engine, log))
	port := portability.NewService(f.client, postgres.NewDocumentRepository(f.client), postgres.NewEvidenceRepository(f.client),
		postgres.NewAIEntityRepository(f.client), postgres.NewAIRelationshipRepository(f.client), postgres.NewAIAnalysisResultRepository(f.client), &fakeIngestor{})

	docRepo := postgres.NewDocumentRepository(f.client)
	docH := dochttp.NewDocumentHandler(nil, docRepo, postgres.NewProcessingJobRepository(f.client), nil, log)
	docH.SetSpaces(appSpaces.NewService(f.client, log))
	docH.SetEvidenceRepo(postgres.NewEvidenceRepository(f.client))
	docH.SetLabelEnforcer(labels.NewEnforcer(labels.NewService(labels.NewRepositoryWithPool(f.pool)), log))

	searchH := dochttp.NewSearchHandler(answer, hybrid, appSearch.NewQueryAnalyzer(), infraSearch.NewPostgresSearchRepository(f.client), &metering.Service{})
	portH := dochttp.NewPortabilityHandler(port)
	integH := integrations.NewHandler(integrations.NewService(nil, integrations.NewRepository(f.pool), nil), nil)
	connH := connIface.NewConnectorHandler(connInfra.NewPostgresConnectorRepository(f.pool), nil, connApp.NewConnectorRegistry(), nil, log)

	jwt, err := security.NewJWTProvider("integration-test-secret-that-is-long-enough")
	if err != nil {
		t.Fatal(err)
	}
	auth := middleware.NewAuthMiddleware(jwt, f.client, nil)
	tokens := platform.NewMCPTokenService(f.client)
	audit := &recordingAudit{}
	auth.SetAPITokens(middleware.APITokenConfig{
		Verify: func(ctx context.Context, raw string) (uuid.UUID, uuid.UUID, []string, error) {
			id, err := tokens.VerifyToken(ctx, raw)
			if err != nil {
				return uuid.Nil, uuid.Nil, nil, err
			}
			return id.OrgID, id.UserID, id.Scopes, nil
		},
		Limiter:       middleware.NewRateLimiterWithStore(&memCounter{}, log),
		Audit:         audit,
		PerTokenLimit: perToken,
	})
	ok := func(w http.ResponseWriter, r *http.Request) {
		response.JSON(w, http.StatusOK, "admin surface reached", nil)
	}

	r := chi.NewRouter()
	r.Route("/api/v1", func(r chi.Router) {
		r.Use(auth.Authenticate)
		dochttp.KnowledgeRoutes{
			Documents:   docH,
			Capture:     dochttp.NewCaptureHandler(nil),
			Spaces:      dochttp.NewSpacesHandler(appSpaces.NewService(f.client, log)),
			Collections: dochttp.NewCollectionsHandler(nil),
			Manage:      middleware.RequireManager,
		}.Mount(r)
		r.Route("/search", func(r chi.Router) { searchH.RegisterRoutes(r) })
		r.Route("/knowledge", func(r chi.Router) { portH.RegisterRoutes(r) })
		r.Route("/integrations", func(r chi.Router) { integH.RegisterRoutes(r) })
		r.Route("/connectors", func(r chi.Router) { connH.RegisterRoutes(r, middleware.RequireManager) })
		// Administration stand-ins: the refusal happens in Authenticate.
		r.Get("/users", ok)
		r.Get("/settings", ok)
		r.Get("/mcp/tokens", ok)
	})
	return &publicAPIServer{router: r, audit: audit}
}

// mintToken stores a token the way MCPTokenService.CreateToken does
// (sha256 of the raw value) with any scopes, including write.
func mintToken(t *testing.T, f *readAccessFixture, user uuid.UUID, scopes ...string) (raw string, id uuid.UUID) {
	t.Helper()
	raw = middleware.APITokenPrefix + strings.ReplaceAll(uuid.NewString()+uuid.NewString(), "-", "")
	sum := sha256.Sum256([]byte(raw))
	if err := f.pool.QueryRow(context.Background(), `
		INSERT INTO mcp_access_tokens (org_id, user_id, name, token_hash, scopes)
		VALUES ($1, $2, 'api test', $3, $4) RETURNING id`,
		f.org, user, hex.EncodeToString(sum[:]), scopes).Scan(&id); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = f.pool.Exec(context.Background(), `DELETE FROM mcp_access_tokens WHERE id = $1`, id) })
	return raw, id
}

func (s *publicAPIServer) call(t *testing.T, token, method, path string, body any) (int, string, http.Header) {
	t.Helper()
	var rd io.Reader
	ct := "application/json"
	switch b := body.(type) {
	case nil:
	case string:
		rd = strings.NewReader(b)
	case *bytes.Buffer:
		rd = b
		ct = "multipart/form-data; boundary=x"
	default:
		j, _ := json.Marshal(b)
		rd = bytes.NewReader(j)
	}
	req := httptest.NewRequest(method, "/api/v1"+path, rd)
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", ct)
	rec := httptest.NewRecorder()
	s.router.ServeHTTP(rec, req)
	return rec.Code, rec.Body.String(), rec.Header()
}

// TestPublicAPI_TokenREST drives the public REST subset with personal access
// tokens: right scope works, wrong scope 403, non-public routes refuse
// tokens, the read rule applies to the token's owner, revocation and
// membership removal take effect at once, and the per-token limit returns 429.
func TestPublicAPI_TokenREST(t *testing.T) {
	f := seedReadAccess(t)
	srv := newPublicAPIServer(t, f, 1000)
	ctx := context.Background()

	readPlain, _ := mintToken(t, f, f.plain, "read")
	readGranted, _ := mintToken(t, f, f.granted, "read")
	askTok, _ := mintToken(t, f, f.plain, "ask")
	exportPlain, _ := mintToken(t, f, f.plain, "export")
	writeGranted, _ := mintToken(t, f, f.granted, "write", "read")
	writePlain, _ := mintToken(t, f, f.plain, "write")

	// Notes for the write scope: one owned by `granted`, one by `plain`.
	noteMine, noteTheirs := uuid.New(), uuid.New()
	for _, n := range []struct {
		id, owner uuid.UUID
	}{{noteMine, f.granted}, {noteTheirs, f.plain}} {
		mustExec(t, orgScope(f.org), f.pool, `INSERT INTO documents (id, org_id, title, content_hash, storage_path, status, created_by, source_type)
			VALUES ($1,$2,'Note',$3,'notes/n.md','completed',$4,'note')`, n.id, f.org, "hn-"+n.id.String(), n.owner)
		mustExec(t, orgScope(f.org), f.pool, `INSERT INTO evidence (id, doc_id, extracted_text, confidence_score, metadata) VALUES ($1,$2,'old text',1,'{}')`, uuid.New(), n.id)
	}

	marks := []string{markNormal, markConf, markSpace, markPriv}
	expectMarks := func(name, body string, want ...string) {
		t.Helper()
		wanted := map[string]bool{}
		for _, w := range want {
			wanted[w] = true
		}
		for _, m := range marks {
			if strings.Contains(body, m) != wanted[m] {
				t.Errorf("%s: mark %s present=%v, want %v", name, m, strings.Contains(body, m), wanted[m])
			}
		}
	}
	expectIDs := func(name, body string, present []uuid.UUID, absent []uuid.UUID) {
		t.Helper()
		for _, id := range present {
			if !strings.Contains(body, id.String()) {
				t.Errorf("%s: %s missing", name, id)
			}
		}
		for _, id := range absent {
			if strings.Contains(body, id.String()) {
				t.Errorf("%s: %s leaked", name, id)
			}
		}
	}
	want := func(name string, got, code int, body string) {
		t.Helper()
		if got != code {
			t.Errorf("%s: status %d, want %d (%s)", name, got, code, body)
		}
	}

	t.Run("read scope", func(t *testing.T) {
		code, body, _ := srv.call(t, readPlain, "GET", "/documents?limit=50", nil)
		want("list", code, 200, body)
		expectIDs("list (plain)", body, []uuid.UUID{f.docNormal}, []uuid.UUID{f.docConf, f.docS, f.docPriv})

		code, body, _ = srv.call(t, readGranted, "GET", "/documents/cards", nil)
		want("cards", code, 200, body)
		expectIDs("cards (granted)", body, []uuid.UUID{f.docNormal, f.docConf, f.docS, f.docPriv}, nil)

		code, body, _ = srv.call(t, readPlain, "GET", "/documents?q=normal", nil)
		want("filtered list", code, 200, body)
		expectIDs("filter q", body, []uuid.UUID{f.docNormal}, []uuid.UUID{noteTheirs})
		code, body, _ = srv.call(t, readPlain, "GET", "/documents?updated_since=nope", nil)
		want("bad filter", code, 400, body)

		code, body, _ = srv.call(t, readPlain, "GET", "/documents/"+f.docNormal.String(), nil)
		want("get", code, 200, body)
		for _, id := range []uuid.UUID{f.docConf, f.docS, f.docPriv} {
			if code, body, _ := srv.call(t, readPlain, "GET", "/documents/"+id.String(), nil); code == 200 {
				t.Errorf("plain token read restricted %s: %s", id, body)
			}
			if code, body, _ := srv.call(t, readPlain, "GET", "/documents/"+id.String()+"/text", nil); code == 200 {
				t.Errorf("plain token read text of %s: %s", id, body)
			}
		}
		code, body, _ = srv.call(t, readGranted, "GET", "/documents/"+f.docConf.String()+"/text", nil)
		want("granted text", code, 200, body)
		expectMarks("granted text", body, markConf)

		code, body, _ = srv.call(t, readGranted, "GET", "/documents/"+noteMine.String()+"/content", nil)
		want("content", code, 200, body)

		code, body, _ = srv.call(t, readPlain, "POST", "/search/query", map[string]string{"query": "Zebra"})
		want("query", code, 200, body)
		expectMarks("query (plain)", body, markNormal)
		code, body, _ = srv.call(t, readGranted, "POST", "/search/query", map[string]string{"query": "Zebra"})
		want("query granted", code, 200, body)
		expectMarks("query (granted)", body, markNormal, markConf, markSpace, markPriv)

		code, body, _ = srv.call(t, readPlain, "GET", "/connectors", nil)
		want("connectors", code, 200, body)
		code, body, _ = srv.call(t, readPlain, "GET", "/integrations/connections", nil)
		want("connections", code, 200, body)
	})

	t.Run("wrong scope", func(t *testing.T) {
		cases := []struct{ tok, method, path string }{
			{readPlain, "POST", "/search/ask"},
			{readPlain, "GET", "/search/ask/stream?question=x"},
			{readPlain, "POST", "/knowledge/export"},
			{readPlain, "POST", "/knowledge/export/zip"},
			{readPlain, "POST", "/documents/capture"},
			{readPlain, "POST", "/documents/upload"},
			{readPlain, "PATCH", "/documents/" + noteTheirs.String() + "/content"},
			{askTok, "GET", "/documents"},
			{askTok, "POST", "/search/query"},
			{exportPlain, "GET", "/connectors"},
			{writePlain, "GET", "/integrations/connections"},
		}
		for _, c := range cases {
			code, body, _ := srv.call(t, c.tok, c.method, c.path, map[string]string{})
			if code != 403 || !strings.Contains(body, "INSUFFICIENT_SCOPE") {
				t.Errorf("%s %s: %d %s, want 403 INSUFFICIENT_SCOPE", c.method, c.path, code, body)
			}
		}
	})

	t.Run("ask scope", func(t *testing.T) {
		code, body, _ := srv.call(t, askTok, "POST", "/search/ask", map[string]string{"question": "What about Zebra?"})
		want("ask", code, 200, body)
		expectMarks("ask (plain)", body, markNormal)
	})

	t.Run("export scope", func(t *testing.T) {
		code, body, _ := srv.call(t, exportPlain, "POST", "/knowledge/export", map[string]any{})
		want("export", code, 200, body)
		expectMarks("export (plain)", body, markNormal)
		code, body, hdr := srv.call(t, exportPlain, "POST", "/knowledge/export/zip", map[string]any{})
		want("export zip", code, 200, "")
		if hdr.Get("Content-Type") != "application/zip" {
			t.Errorf("zip content type %q", hdr.Get("Content-Type"))
		}
		for _, m := range []string{markConf, markSpace, markPriv} {
			if strings.Contains(body, m) {
				t.Errorf("zip leaked %s", m)
			}
		}
	})

	t.Run("write scope", func(t *testing.T) {
		code, body, _ := srv.call(t, writeGranted, "PATCH", "/documents/"+noteMine.String()+"/content", map[string]string{"plain_text": "new text via API"})
		want("edit own note", code, 200, body)
		var text string
		_ = f.pool.QueryRow(orgScope(f.org), `SELECT extracted_text FROM evidence WHERE doc_id = $1`, noteMine).Scan(&text)
		if text != "new text via API" {
			t.Errorf("note text = %q", text)
		}
		code, body, _ = srv.call(t, writeGranted, "PATCH", "/documents/"+noteTheirs.String()+"/content", map[string]string{"plain_text": "hijack"})
		if code != 403 || !strings.Contains(body, "TOKEN_OWN_NOTES_ONLY") {
			t.Errorf("edit teammate's note: %d %s", code, body)
		}
		// Reaching the handlers proves the token passed auth (the bodies
		// are invalid, so nothing is ingested).
		code, body, _ = srv.call(t, writePlain, "POST", "/documents/capture", "{not json")
		if code != 400 || !strings.Contains(body, "INVALID_BODY") {
			t.Errorf("capture: %d %s", code, body)
		}
		code, body, _ = srv.call(t, writePlain, "POST", "/documents/upload", bytes.NewBufferString("garbage"))
		if code != 400 || !strings.Contains(body, "INVALID_FORM") {
			t.Errorf("upload: %d %s", code, body)
		}
	})

	t.Run("write and export are audited", func(t *testing.T) {
		srv.audit.mu.Lock()
		defer srv.audit.mu.Unlock()
		joined := strings.Join(srv.audit.actions, "\n")
		for _, w := range []string{
			"api_token POST /api/v1/knowledge/export success",
			"api_token POST /api/v1/knowledge/export/zip success",
			"api_token PATCH /api/v1/documents/" + noteMine.String() + "/content success",
			"api_token PATCH /api/v1/documents/" + noteTheirs.String() + "/content failure",
		} {
			if !strings.Contains(joined, w) {
				t.Errorf("audit log lacks %q:\n%s", w, joined)
			}
		}
		if strings.Contains(joined, "/search/query") || strings.Contains(joined, "GET /api/v1/documents") {
			t.Errorf("read calls should not be audited:\n%s", joined)
		}
	})

	t.Run("non-public routes refuse tokens", func(t *testing.T) {
		all, _ := mintToken(t, f, f.admin, "read", "ask", "export", "write")
		victim := uuid.New()
		mustExec(t, orgScope(f.org), f.pool, `INSERT INTO documents (id, org_id, title, content_hash, storage_path, status) VALUES ($1,$2,'Victim',$3,'','completed')`, victim, f.org, "hv-"+victim.String())
		for _, c := range []struct{ method, path string }{
			{"DELETE", "/documents/" + victim.String()},
			{"PATCH", "/documents/" + victim.String()},
			{"PUT", "/documents/" + victim.String() + "/space"},
			{"GET", "/documents/trash"},
			{"POST", "/knowledge/import"},
			{"POST", "/knowledge/share"},
			{"POST", "/connectors"},
			{"DELETE", "/integrations/connections/" + uuid.NewString()},
			{"POST", "/spaces"},
			{"GET", "/users"},
			{"GET", "/settings"},
			{"GET", "/mcp/tokens"},
		} {
			code, body, _ := srv.call(t, all, c.method, c.path, map[string]any{})
			if code != 403 || !strings.Contains(body, "this endpoint requires a signed-in session") {
				t.Errorf("%s %s: %d %s, want 403 session required", c.method, c.path, code, body)
			}
		}
		var gone bool
		_ = f.pool.QueryRow(orgScope(f.org), `SELECT deleted_at IS NOT NULL FROM documents WHERE id = $1`, victim).Scan(&gone)
		if gone {
			t.Error("a token deleted a document")
		}
	})

	t.Run("revocation and membership removal", func(t *testing.T) {
		tok, id := mintToken(t, f, f.plain, "read")
		if code, body, _ := srv.call(t, tok, "GET", "/documents", nil); code != 200 {
			t.Fatalf("fresh token: %d %s", code, body)
		}
		if err := platform.NewMCPTokenService(f.client).RevokeToken(ctx, f.org, f.plain, id); err != nil {
			t.Fatal(err)
		}
		if code, body, _ := srv.call(t, tok, "GET", "/documents", nil); code != 401 || !strings.Contains(body, "INVALID_TOKEN") {
			t.Errorf("revoked token: %d %s", code, body)
		}

		leaver := uuid.New()
		mustExec(t, context.Background(), f.pool, `INSERT INTO users (id, email, status) VALUES ($1, $2, 'active')`, leaver, "leaver-"+leaver.String()[:8]+"@example.com")
		t.Cleanup(func() { _, _ = f.pool.Exec(context.Background(), `DELETE FROM users WHERE id = $1`, leaver) })
		mustExec(t, context.Background(), f.pool, `INSERT INTO organization_members (org_id, user_id, role) VALUES ($1,$2,'member')`, f.org, leaver)
		lt, _ := mintToken(t, f, leaver, "read")
		if code, body, _ := srv.call(t, lt, "GET", "/documents", nil); code != 200 {
			t.Fatalf("member token: %d %s", code, body)
		}
		mustExec(t, context.Background(), f.pool, `UPDATE organization_members SET deleted_at = NOW() WHERE org_id = $1 AND user_id = $2`, f.org, leaver)
		if code, _, _ := srv.call(t, lt, "GET", "/documents", nil); code != 401 {
			t.Errorf("removed member's token: %d, want 401", code)
		}
	})

	t.Run("OAuth-minted tokens are MCP-only", func(t *testing.T) {
		tok, id := mintToken(t, f, f.plain, "read")
		if code, body, _ := srv.call(t, tok, "GET", "/documents", nil); code != 200 {
			t.Fatalf("personal token: %d %s", code, body)
		}
		client, grant := uuid.New(), uuid.New()
		mustExec(t, context.Background(), f.pool, `INSERT INTO oauth_clients (id, client_id, client_name, redirect_uris) VALUES ($1, $2, 'Test connector', '{https://claude.ai/cb}')`, client, "c-"+client.String())
		t.Cleanup(func() { _, _ = f.pool.Exec(context.Background(), `DELETE FROM oauth_clients WHERE id = $1`, client) })
		mustExec(t, context.Background(), f.pool, `INSERT INTO oauth_grants (id, client_id, org_id, user_id, scopes, resource) VALUES ($1,$2,$3,$4,'{read}','https://api.test/api/v1/mcp')`, grant, client, f.org, f.plain)
		mustExec(t, context.Background(), f.pool, `UPDATE mcp_access_tokens SET oauth_grant_id = $1 WHERE id = $2`, grant, id)
		code, body, _ := srv.call(t, tok, "GET", "/documents", nil)
		if code != 401 || !strings.Contains(body, "TOKEN_AUDIENCE_MISMATCH") {
			t.Errorf("OAuth token on REST: %d %s, want 401 TOKEN_AUDIENCE_MISMATCH", code, body)
		}
	})

	t.Run("per-token rate limit", func(t *testing.T) {
		limited := newPublicAPIServer(t, f, 3)
		tok, _ := mintToken(t, f, f.plain, "read")
		other, _ := mintToken(t, f, f.plain, "read")
		for i := 0; i < 3; i++ {
			if code, body, _ := limited.call(t, tok, "GET", "/documents", nil); code != 200 {
				t.Fatalf("call %d: %d %s", i, code, body)
			}
		}
		code, body, hdr := limited.call(t, tok, "GET", "/documents", nil)
		if code != http.StatusTooManyRequests || hdr.Get("Retry-After") == "" {
			t.Errorf("4th call: %d %s (Retry-After %q), want 429", code, body, hdr.Get("Retry-After"))
		}
		if code, _, _ := limited.call(t, other, "GET", "/documents", nil); code != 200 {
			t.Errorf("another token is limited separately: got %d", code)
		}
	})
}
