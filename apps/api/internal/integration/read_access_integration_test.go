package integration

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"company-brain/api/internal/ai/providers"
	appGraph "company-brain/api/internal/application/graph"
	"company-brain/api/internal/application/knowledgeapi"
	"company-brain/api/internal/application/portability"
	appSearch "company-brain/api/internal/application/search"
	"company-brain/api/internal/domain/repositories"
	domainSearch "company-brain/api/internal/domain/search"
	"company-brain/api/internal/governance/access"
	"company-brain/api/internal/infrastructure/database/postgres"
	infraSearch "company-brain/api/internal/infrastructure/search"
	memDomain "company-brain/api/internal/intelligence/memory/domain"
	dochttp "company-brain/api/internal/interfaces/http"
	"company-brain/api/internal/interfaces/mcp/registry"
	"company-brain/api/internal/interfaces/mcp/server"
	mcpTools "company-brain/api/internal/interfaces/mcp/tools"
	"company-brain/api/internal/shared/types"
	"company-brain/api/internal/trust"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Markers seeded into each document's text; a marker reaching a caller means
// that document reached them.
const (
	markNormal = "NORMAL-MARK"
	markConf   = "CONF-MARK"
	markSpace  = "SPACE-MARK"
	// markPriv is in a private item owned by `granted` (migration 090):
	// only `granted` may ever see it — not `plain`, not `admin`.
	markPriv = "PRIV-MARK"
)

type readAccessFixture struct {
	pool                     *pgxpool.Pool
	client                   *postgres.Client
	org                      uuid.UUID
	plain, granted, admin    uuid.UUID // plain: no grant, not in space; granted: user grant + space; admin: role grant + space
	docNormal, docConf, docS uuid.UUID
	evNormal, evConf, evS    uuid.UUID
	docPriv, evPriv          uuid.UUID // private item owned by `granted`
}

func seedReadAccess(t *testing.T) *readAccessFixture {
	t.Helper()
	pool := testPool(t)
	f := &readAccessFixture{pool: pool, client: &postgres.Client{Pool: pool}, org: uuid.New(),
		plain: uuid.New(), granted: uuid.New(), admin: uuid.New(),
		docNormal: uuid.New(), docConf: uuid.New(), docS: uuid.New(),
		evNormal: uuid.New(), evConf: uuid.New(), evS: uuid.New(),
		docPriv: uuid.New(), evPriv: uuid.New()}
	sctx := orgScope(f.org)
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), `DELETE FROM organizations WHERE id = $1`, f.org)
		_, _ = pool.Exec(context.Background(), `DELETE FROM users WHERE id = ANY($1)`, []uuid.UUID{f.plain, f.granted, f.admin})
	})
	mustExec(t, sctx, pool, `INSERT INTO organizations (id, name) VALUES ($1, 'Read Access Org')`, f.org)
	for _, u := range []uuid.UUID{f.plain, f.granted, f.admin} {
		mustExec(t, sctx, pool, `INSERT INTO users (id, email, name, status) VALUES ($1, $2, 'U', 'active')`, u, "ra-"+u.String()[:8]+"@example.com")
	}
	mustExec(t, sctx, pool, `INSERT INTO organization_members (org_id, user_id, role) VALUES ($1,$2,'member'),($1,$3,'member'),($1,$4,'admin')`, f.org, f.plain, f.granted, f.admin)

	// Confidential label: user grant to `granted`, role grant to the owner/admin role.
	labelID := uuid.New()
	mustExec(t, sctx, pool, `INSERT INTO knowledge_labels (id, workspace_id, name, sensitivity) VALUES ($1,$2,'Confidential','confidential')`, labelID, f.org)
	mustExec(t, sctx, pool, `INSERT INTO label_grants (workspace_id, label_id, user_id) VALUES ($1,$2,$3)`, f.org, labelID, f.granted)
	mustExec(t, sctx, pool, `INSERT INTO label_grants (workspace_id, label_id, role_id) VALUES ($1,$2,$3)`, f.org, labelID, access.OrgOwnerRoleID)

	// Restricted space with `granted` and `admin` as members (not `plain`).
	spaceID := uuid.New()
	mustExec(t, sctx, pool, `INSERT INTO knowledge_spaces (id, org_id, slug, name, visibility, created_by) VALUES ($1,$2,'board','Board','restricted',$3)`, spaceID, f.org, f.admin)
	mustExec(t, sctx, pool, `INSERT INTO knowledge_space_members (space_id, user_id) VALUES ($1,$2),($1,$3)`, spaceID, f.granted, f.admin)

	mustExec(t, sctx, pool, `INSERT INTO documents (id, org_id, title, content_hash, storage_path, status, sensitivity) VALUES ($1,$2,'Normal Title','h1','','completed','internal')`, f.docNormal, f.org)
	mustExec(t, sctx, pool, `INSERT INTO documents (id, org_id, title, content_hash, storage_path, status, sensitivity) VALUES ($1,$2,'Confidential Title','h2','','completed','confidential')`, f.docConf, f.org)
	mustExec(t, sctx, pool, `INSERT INTO documents (id, org_id, title, content_hash, storage_path, status, sensitivity, space_id) VALUES ($1,$2,'Space Title','h3','','completed','internal',$3)`, f.docS, f.org, spaceID)
	mustExec(t, sctx, pool, `INSERT INTO documents (id, org_id, title, content_hash, storage_path, status, sensitivity, created_by, visibility) VALUES ($1,$2,'Private Title','h4','','completed','internal',$3,'private')`, f.docPriv, f.org, f.granted)

	pad := strings.Repeat(" The zebra programme continues with steady progress across every workstream.", 4)
	for _, e := range []struct {
		ev, doc uuid.UUID
		mark    string
	}{{f.evNormal, f.docNormal, markNormal}, {f.evConf, f.docConf, markConf}, {f.evS, f.docS, markSpace}, {f.evPriv, f.docPriv, markPriv}} {
		text := "Zebra " + e.mark + pad
		mustExec(t, sctx, pool, `INSERT INTO evidence (id, doc_id, extracted_text, confidence_score, metadata) VALUES ($1,$2,$3,0.9,'{"topic":"zebra"}')`, e.ev, e.doc, text)
		mustExec(t, sctx, pool, `INSERT INTO evidence_chunk_embeddings (evidence_id, chunk_index, chunk_text, embedding_vec, model_name) VALUES ($1,0,$2,array_fill(0.5::real, ARRAY[1024])::vector,'stub')`, e.ev, text)
	}

	// Graph identity known only from the confidential document, plus an edge
	// to a second identity — both must stay invisible to `plain`.
	job := uuid.New()
	mustExec(t, sctx, pool, `INSERT INTO processing_jobs (id, doc_id, status) VALUES ($1,$2,'completed')`, job, f.docConf)
	zebra, okapi := uuid.New(), uuid.New()
	mustExec(t, sctx, pool, `INSERT INTO canonical_entities (id, org_id, entity_type, canonical_name, normalized_name, description, mention_count) VALUES ($1,$3,'PROJECT','Zebra','zebra','SECRET-ENTITY-DESC',5),($2,$3,'PROJECT','Okapi','okapi','',1)`, zebra, okapi, f.org)
	entZ, entO := uuid.New(), uuid.New()
	mustExec(t, sctx, pool, `INSERT INTO ai_entities (id, doc_id, job_id, entity_type, name, canonical_id) VALUES ($1,$3,$4,'PROJECT','Zebra',$5),($2,$3,$4,'PROJECT','Okapi',$6)`, entZ, entO, f.docConf, job, zebra, okapi)
	mustExec(t, sctx, pool, `INSERT INTO ai_relationships (doc_id, job_id, from_entity_id, to_entity_id, relation_type) VALUES ($1,$2,$3,$4,'FUNDS')`, f.docConf, job, entZ, entO)
	return f
}

// callers: HTTP-shaped identities (role ids as the auth middleware sets them).
func (f *readAccessFixture) caller(user uuid.UUID) access.Caller {
	role := "member"
	if user == f.admin {
		role = "admin"
	}
	return access.Caller{OrgID: f.org.String(), UserID: user.String(), RoleIDs: access.RoleStrings(access.MembershipRoleIDs(role, false))}
}

// httpCtx mirrors what the auth middleware sets on a request: the identity in
// the types context and the tenant on the postgres context the RLS pool reads.
func (f *readAccessFixture) httpCtx(user uuid.UUID) context.Context {
	c := f.caller(user)
	roles := []types.Role{}
	for _, r := range c.RoleUUIDs() {
		roles = append(roles, types.Role{ID: r, Name: "member"})
	}
	return postgres.WithOrgID(types.ToContext(context.Background(), &types.RequestContext{Identity: &types.Identity{UserID: user, OrganizationID: f.org, Roles: roles}}), f.org)
}

func docSet(cands []*domainSearch.RetrievalCandidate) map[string]bool {
	out := map[string]bool{}
	for _, c := range cands {
		out[c.DocumentID] = true
	}
	return out
}

// expectDocs asserts the restricted documents are absent for `plain` and present otherwise.
func (f *readAccessFixture) expectDocs(t *testing.T, what string, user uuid.UUID, got map[string]bool) {
	t.Helper()
	if !got[f.docNormal.String()] {
		t.Errorf("%s: normal doc missing for %s", what, f.name(user))
	}
	wantRestricted := user != f.plain
	for _, d := range []uuid.UUID{f.docConf, f.docS} {
		if got[d.String()] != wantRestricted {
			t.Errorf("%s: doc %s present=%v for %s, want %v", what, d, got[d.String()], f.name(user), wantRestricted)
		}
	}
}

func (f *readAccessFixture) name(u uuid.UUID) string {
	switch u {
	case f.plain:
		return "plain"
	case f.granted:
		return "granted"
	}
	return "admin"
}

// expectMarks asserts which document markers appear in text.
func (f *readAccessFixture) expectMarks(t *testing.T, what string, user uuid.UUID, text string) {
	t.Helper()
	if !strings.Contains(text, markNormal) {
		t.Errorf("%s: normal marker missing for %s", what, f.name(user))
	}
	want := user != f.plain
	for _, m := range []string{markConf, markSpace} {
		if strings.Contains(text, m) != want {
			t.Errorf("%s: marker %s present=%v for %s, want %v", what, m, strings.Contains(text, m), f.name(user), want)
		}
	}
}

type stubEmbedder struct{}

func (stubEmbedder) GenerateEmbedding(context.Context, string) ([]float64, error) {
	v := make([]float64, 1024)
	for i := range v {
		v[i] = 0.5
	}
	return v, nil
}
func (stubEmbedder) Name() string    { return "stub" }
func (stubEmbedder) Version() string { return "1" }
func (stubEmbedder) Dimensions() int { return 1024 }

// stubGraph stands in for Neo4j: it returns one triple per seeded evidence
// row, unfiltered — exactly what an org-only Cypher query would return.
type stubGraph struct {
	repositories.KnowledgeGraphRepository
	f *readAccessFixture
}

func (g stubGraph) Query(context.Context, string, map[string]interface{}) ([]map[string]interface{}, error) {
	rec := func(ev uuid.UUID, dest string) map[string]interface{} {
		return map[string]interface{}{"src": "Zebra", "rel": "MENTIONS", "dest": dest, "conf": 0.9, "evidence_ids": []interface{}{ev.String()}}
	}
	return []map[string]interface{}{
		rec(g.f.evNormal, "GRAPH-"+markNormal), rec(g.f.evConf, "GRAPH-"+markConf), rec(g.f.evS, "GRAPH-"+markSpace), rec(g.f.evPriv, "GRAPH-"+markPriv),
		rec(uuid.New(), "GRAPH-UNKNOWN-EVIDENCE"),
	}, nil
}

// recordingLLM captures every prompt the pipeline sends (no network).
type recordingLLM struct {
	mu      sync.Mutex
	prompts []string
}

func (l *recordingLLM) Generate(_ context.Context, req providers.GenerateRequest) (providers.GenerateResponse, error) {
	l.mu.Lock()
	l.prompts = append(l.prompts, req.SystemPrompt+"\n"+req.UserPrompt)
	l.mu.Unlock()
	return providers.GenerateResponse{Content: "The zebra programme is progressing.", TotalTokens: 10}, nil
}
func (l *recordingLLM) Health(context.Context) error { return nil }
func (l *recordingLLM) Name() string                 { return "recording-stub" }
func (l *recordingLLM) all() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return strings.Join(l.prompts, "\n----\n")
}
func (l *recordingLLM) reset() {
	l.mu.Lock()
	l.prompts = nil
	l.mu.Unlock()
}

// stubMemory returns a fixed set of memories: a workspace mirror of the
// confidential document, a confidential-sensitivity memory, and a plain one.
type stubMemory struct{ f *readAccessFixture }

func (m stubMemory) recs() []*memDomain.MemoryRecord {
	mk := func(key, sens, text string) *memDomain.MemoryRecord {
		v, _ := json.Marshal(map[string]string{"text": text})
		return &memDomain.MemoryRecord{ID: uuid.New(), OrgID: m.f.org, Key: key, Value: v, Scope: memDomain.ScopeWorkspace,
			Sensitivity: sens, Status: memDomain.StatusValidated, Confidence: 0.9, ValidFrom: time.Now().Add(-time.Hour)}
	}
	return []*memDomain.MemoryRecord{
		mk("doc:"+m.f.docConf.String(), "internal", "zebra MEM-DOC-MARK"),
		mk("note:space", "internal", "zebra MEM-SPACEDOC-MARK"),
		mk("note:sens", "confidential", "zebra MEM-SENS-MARK"),
		mk("note:ok", "internal", "zebra MEM-OK-MARK"),
		mk("doc:"+m.f.docPriv.String(), "internal", "zebra MEM-PRIV-MARK"),
	}
}
func (m stubMemory) Recall(context.Context, uuid.UUID, memDomain.MemoryLayer, string) ([]*memDomain.MemoryRecord, error) {
	return nil, nil
}
func (m stubMemory) RecallSemantic(_ context.Context, _ uuid.UUID, layer memDomain.MemoryLayer, _ string, _ int) ([]*memDomain.MemoryRecord, error) {
	if layer != memDomain.LayerWorking {
		return nil, nil
	}
	recs := m.recs()
	recs[1].Provenance.DocumentID = m.f.docS.String() // derived from the restricted-space doc
	return recs, nil
}
func (stubMemory) Observe(context.Context, uuid.UUID, memDomain.MemoryLayer, string, json.RawMessage, memDomain.Provenance) error {
	return nil
}
func (stubMemory) ObserveWithEnvelope(context.Context, uuid.UUID, memDomain.MemoryLayer, string, json.RawMessage, memDomain.Provenance, memDomain.Envelope) error {
	return nil
}

type allFlags struct{}

func (allFlags) IsEnabled(context.Context, string, string) bool { return true }

type recordingAudit struct {
	mu      sync.Mutex
	actions []string
}

func (a *recordingAudit) Log(_ context.Context, action, _, _ string, _, after map[string]interface{}, outcome string, _ int, _ *http.Request) {
	a.mu.Lock()
	defer a.mu.Unlock()
	b, _ := json.Marshal(after)
	a.actions = append(a.actions, action+" "+outcome+" "+string(b))
}

type readAccessStack struct {
	llm       *recordingLLM
	answer    *appSearch.AnswerService
	orch      *appSearch.ContextOrchestrator
	keyword   *appSearch.KeywordRetriever
	semantic  *appSearch.SemanticRetriever
	metadata  *appSearch.MetadataRetriever
	graph     *appSearch.GraphRetriever
	port      *portability.Service
	checker   *access.Checker
	reg       *registry.ToolRegistry
	audit     *recordingAudit
	knowledge *knowledgeapi.Service
}

func buildReadAccessStack(f *readAccessFixture) *readAccessStack {
	return buildReadAccessStackWith(f, nil)
}

// buildReadAccessStackWith is buildReadAccessStack with the answer pipeline's
// generator replaced. Nothing else is substituted — the retrieval arms, the
// access checker and the trust engine are wired exactly as they are in the
// normal stack, so a test that uses this one is failing where the pipeline
// fails and nowhere else. A nil answerProvider means the ordinary stub.
func buildReadAccessStackWith(f *readAccessFixture, answerProvider providers.ModelProvider) *readAccessStack {
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	s := &readAccessStack{llm: &recordingLLM{}, checker: access.NewChecker(f.pool), audit: &recordingAudit{}}
	s.keyword = appSearch.NewKeywordRetriever(f.client)
	s.semantic = appSearch.NewSemanticRetriever(stubEmbedder{}, infraSearch.NewPostgresSimilarityProvider(f.client))
	s.metadata = appSearch.NewMetadataRetriever(f.client)
	s.graph = appSearch.NewGraphRetriever(stubGraph{f: f}, s.checker)
	hybrid := appSearch.NewHybridRetriever(s.keyword, s.semantic, s.graph, s.metadata)
	generate := providers.ModelProvider(s.llm)
	if answerProvider != nil {
		generate = answerProvider
	}
	engine := trust.NewTrustEngine(f.client, s.llm, log)
	s.answer = appSearch.NewAnswerService(appSearch.NewQueryAnalyzer(), hybrid, appSearch.NewRankingService(f.client),
		appSearch.NewContextBuilder(f.client), appSearch.NewPromptBuilder(), generate,
		infraSearch.NewPostgresSearchRepository(f.client), appSearch.NewAnalyticsService(log), engine, trust.NewTelemetryCollector(engine, log))
	s.orch = appSearch.NewContextOrchestrator(stubMemory{f: f}, allFlags{}, log)
	s.orch.SetGraphSource(appSearch.NewResolverGraphSource(appGraph.NewEntityResolver(f.client, log), appGraph.NewGraphReasoner(f.client, log)))
	s.orch.SetAccessFilter(s.checker)
	s.answer.SetContextOrchestrator(s.orch)
	s.answer.SetCatalog(infraSearch.NewPostgresCatalogProvider(f.client))

	docRepo := postgres.NewDocumentRepository(f.client)
	evRepo := postgres.NewEvidenceRepository(f.client)
	anRepo := postgres.NewAIAnalysisResultRepository(f.client)
	s.port = portability.NewService(f.client, docRepo, evRepo, postgres.NewAIEntityRepository(f.client), postgres.NewAIRelationshipRepository(f.client), anRepo, &fakeIngestor{})
	s.reg = registry.NewToolRegistry()
	s.knowledge = knowledgeapi.New(f.client, appSearch.NewQueryAnalyzer(), hybrid, appSearch.NewRankingService(f.client), "https://app.test")
	mcpTools.RegisterKnowledgeTools(s.reg, mcpTools.KnowledgeDeps{Knowledge: s.knowledge, Analysis: anRepo, Answer: s.answer,
		Portability: s.port, Access: s.checker, Audit: s.audit, Log: log})
	return s
}

// TestReadAccess_EveryPath proves one rule — spaces AND sensitivity labels —
// across every retrieval arm, the ask pipeline's context and citations,
// memory recall, graph identity context, MCP tools and portability export.
func TestReadAccess_EveryPath(t *testing.T) {
	f := seedReadAccess(t)
	s := buildReadAccessStack(f)
	users := []uuid.UUID{f.plain, f.granted, f.admin}

	t.Run("retrieval arms", func(t *testing.T) {
		for _, u := range users {
			c := f.caller(u)
			sq := func() *domainSearch.StructuredQuery {
				return &domainSearch.StructuredQuery{OriginalQuery: "Zebra", OrgID: f.org.String(), UserID: c.UserID, RoleIDs: c.RoleIDs,
					Metadata: map[string]string{"topic": "zebra"}, Entities: []string{"ZEBRA"}, Limit: 10}
			}
			ctx := postgres.WithOrgID(context.Background(), f.org)
			k, err := s.keyword.Retrieve(ctx, sq())
			if err != nil {
				t.Fatalf("keyword: %v", err)
			}
			f.expectDocs(t, "keyword", u, docSet(k))
			sem, err := s.semantic.Retrieve(ctx, sq())
			if err != nil {
				t.Fatalf("semantic: %v", err)
			}
			f.expectDocs(t, "semantic", u, docSet(sem))
			m, err := s.metadata.Retrieve(ctx, sq())
			if err != nil {
				t.Fatalf("metadata: %v", err)
			}
			f.expectDocs(t, "metadata", u, docSet(m))
			g, err := s.graph.Retrieve(ctx, sq())
			if err != nil {
				t.Fatalf("graph: %v", err)
			}
			f.expectDocs(t, "graph", u, docSet(g))
			for _, c := range g {
				if strings.Contains(c.Text, "UNKNOWN-EVIDENCE") {
					t.Errorf("graph: triple with unresolvable evidence leaked for %s", f.name(u))
				}
			}
		}
		// A graph retriever without the filter fails closed.
		none, _ := appSearch.NewGraphRetriever(stubGraph{f: f}, nil).Retrieve(context.Background(),
			&domainSearch.StructuredQuery{OrgID: f.org.String(), Entities: []string{"ZEBRA"}, Limit: 10})
		if len(none) != 0 {
			t.Errorf("graph arm without access filter returned %d candidates", len(none))
		}
	})

	t.Run("ask pipeline context and citations (HTTP identity)", func(t *testing.T) {
		for _, u := range users {
			s.llm.reset()
			entry, cites, err := s.answer.Ask(f.httpCtx(u), f.org.String(), "Zebra", "", "", "", nil, u.String(), "")
			if err != nil {
				t.Fatalf("ask: %v", err)
			}
			if entry.InsufficientEvidence {
				t.Fatalf("ask for %s fell back to the conversational path", f.name(u))
			}
			prompts := s.llm.all()
			f.expectMarks(t, "ask prompt", u, prompts)
			f.expectDocs(t, "ask citations", u, docSet(cites))
			for _, d := range entry.RetrievedDocs {
				if u == f.plain && (d == f.docConf.String() || d == f.docS.String()) {
					t.Errorf("ask history records restricted doc %s for plain", d)
				}
			}
			want := u != f.plain
			for _, m := range []string{"Confidential Title", "Space Title", "SECRET-ENTITY-DESC", "MEM-DOC-MARK", "MEM-SPACEDOC-MARK", "MEM-SENS-MARK"} {
				if strings.Contains(prompts, m) != want {
					t.Errorf("ask prompt: %q present=%v for %s, want %v", m, strings.Contains(prompts, m), f.name(u), want)
				}
			}
			if !strings.Contains(prompts, "MEM-OK-MARK") {
				t.Errorf("ask prompt: readable memory missing for %s", f.name(u))
			}
		}
	})

	t.Run("graph connections", func(t *testing.T) {
		reasoner := appGraph.NewGraphReasoner(f.client, slog.New(slog.NewTextHandler(io.Discard, nil)))
		ctx := postgres.WithOrgID(context.Background(), f.org)
		var zebra, okapi string
		_ = f.pool.QueryRow(ctx, `SELECT id::text FROM canonical_entities WHERE org_id=$1 AND normalized_name='zebra'`, f.org).Scan(&zebra)
		_ = f.pool.QueryRow(ctx, `SELECT id::text FROM canonical_entities WHERE org_id=$1 AND normalized_name='okapi'`, f.org).Scan(&okapi)
		for _, u := range users {
			paths, err := reasoner.FindConnections(ctx, f.caller(u), f.org.String(), zebra, okapi, 3)
			if err != nil {
				t.Fatalf("connections: %v", err)
			}
			if (len(paths) > 0) != (u != f.plain) {
				t.Errorf("connections for %s: %v", f.name(u), paths)
			}
		}
	})

	t.Run("MCP ask_knowledge and export_knowledge", func(t *testing.T) {
		for _, u := range users {
			// Token sessions carry no roles — `admin` must still get its
			// role grant via membership resolution. The transport puts the
			// session's org on the postgres context too (see transport/streamable).
			ctx := server.ContextWithSession(postgres.WithOrgID(context.Background(), f.org), server.NewScopedSession(f.org, u, nil))
			s.llm.reset()
			res, err := s.reg.ExecuteTool(ctx, "ask_knowledge", json.RawMessage(`{"question":"Zebra"}`))
			if err != nil {
				t.Fatalf("ask_knowledge: %v", err)
			}
			var out struct {
				Citations []struct {
					DocumentID string `json:"document_id"`
				} `json:"citations"`
			}
			_ = json.Unmarshal([]byte(res.(string)), &out)
			cited := map[string]bool{}
			for _, c := range out.Citations {
				cited[c.DocumentID] = true
			}
			if u == f.plain && (cited[f.docConf.String()] || cited[f.docS.String()]) {
				t.Errorf("ask_knowledge cited a restricted doc for plain: %v", cited)
			}
			f.expectMarks(t, "ask_knowledge prompt", u, s.llm.all())

			res, err = s.reg.ExecuteTool(ctx, "export_knowledge", json.RawMessage(`{}`))
			if err != nil {
				t.Fatalf("export_knowledge: %v", err)
			}
			f.expectMarks(t, "export_knowledge", u, res.(string))

			// Asking for the restricted ids explicitly exports nothing.
			if u == f.plain {
				_, err := s.reg.ExecuteTool(ctx, "export_knowledge", json.RawMessage(`{"document_ids":["`+f.docConf.String()+`","`+f.docS.String()+`"]}`))
				if err == nil {
					t.Errorf("export_knowledge of restricted ids succeeded for plain")
				}
				lst, _ := s.reg.ExecuteTool(ctx, "list_documents", json.RawMessage(`{}`))
				if strings.Contains(lst.(string), "Space Title") || strings.Contains(lst.(string), "Confidential Title") {
					t.Errorf("list_documents leaked restricted docs: %s", lst)
				}
				if _, err := s.reg.ExecuteTool(ctx, "read_document", json.RawMessage(`{"document_id":"`+f.docS.String()+`"}`)); err == nil {
					t.Errorf("read_document of restricted-space doc succeeded for plain")
				}
			}
		}
		s.audit.mu.Lock()
		n := len(s.audit.actions)
		s.audit.mu.Unlock()
		if n == 0 {
			t.Errorf("MCP export_knowledge was not audit-logged")
		}
	})

	t.Run("portability Export and ExportZip", func(t *testing.T) {
		h := dochttp.NewPortabilityHandler(s.port)
		for _, u := range users {
			b, err := s.port.Export(f.httpCtx(u), f.caller(u), nil)
			if err != nil {
				t.Fatalf("export: %v", err)
			}
			raw, _ := json.Marshal(b)
			f.expectMarks(t, "Export", u, string(raw))

			req := httptest.NewRequest(http.MethodPost, "/api/v1/knowledge/export/zip", strings.NewReader(`{}`)).WithContext(f.httpCtx(u))
			rec := httptest.NewRecorder()
			h.ExportZip(rec, req)
			if rec.Code != http.StatusOK {
				t.Fatalf("export zip status %d: %s", rec.Code, rec.Body.String())
			}
			zr, err := zip.NewReader(bytes.NewReader(rec.Body.Bytes()), int64(rec.Body.Len()))
			if err != nil {
				t.Fatalf("zip: %v", err)
			}
			var all strings.Builder
			for _, zf := range zr.File {
				rc, _ := zf.Open()
				body, _ := io.ReadAll(rc)
				_ = rc.Close()
				all.Write(body)
			}
			f.expectMarks(t, "ExportZip", u, all.String())
		}
		if _, err := s.port.Export(context.Background(), f.caller(f.plain), []string{f.docConf.String(), f.docS.String()}); err != portability.ErrNothingToExport {
			t.Errorf("explicit export of restricted ids for plain: err=%v, want ErrNothingToExport", err)
		}
	})
}

// TestReadAccess_AnonymousFailsClosed: no identity sees commons/internal only.
func TestReadAccess_AnonymousFailsClosed(t *testing.T) {
	f := seedReadAccess(t)
	got, err := access.NewChecker(f.pool).ReadableDocs(postgres.WithOrgID(context.Background(), f.org), access.Caller{OrgID: f.org.String()},
		[]string{f.docNormal.String(), f.docConf.String(), f.docS.String()})
	if err != nil {
		t.Fatal(err)
	}
	if !got[f.docNormal.String()] || got[f.docConf.String()] || got[f.docS.String()] {
		t.Fatalf("anonymous readable set wrong: %v", got)
	}
}
