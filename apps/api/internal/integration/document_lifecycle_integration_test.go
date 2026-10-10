package integration

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"company-brain/api/internal/application/docattr"
	appHygiene "company-brain/api/internal/application/hygiene"
	"company-brain/api/internal/application/lifecycle"
	"company-brain/api/internal/application/meetings"
	"company-brain/api/internal/application/portability"
	appSearch "company-brain/api/internal/application/search"
	"company-brain/api/internal/application/services"
	appSpaces "company-brain/api/internal/application/spaces"
	"company-brain/api/internal/application/whatsapp"
	domainSearch "company-brain/api/internal/domain/search"
	"company-brain/api/internal/featureflags"
	"company-brain/api/internal/governance/access"
	"company-brain/api/internal/governance/labels"
	"company-brain/api/internal/infrastructure/database/postgres"
	infraSearch "company-brain/api/internal/infrastructure/search"
	"company-brain/api/internal/infrastructure/storage"
	"company-brain/api/internal/infrastructure/storage/local"
	memDomain "company-brain/api/internal/intelligence/memory/domain"
	dochttp "company-brain/api/internal/interfaces/http"
	"company-brain/api/internal/metering"
	"company-brain/api/internal/middleware"
	"company-brain/api/internal/security"
	"company-brain/api/internal/shared/types"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

// recordingGraph stands in for Neo4j's purge.
type recordingGraph struct {
	mu   sync.Mutex
	docs []string
}

func (g *recordingGraph) PurgeDocument(_ context.Context, docID string) error {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.docs = append(g.docs, docID)
	return nil
}

type lcFixture struct {
	pool   *pgxpool.Pool
	client *postgres.Client
	org    uuid.UUID
	users  map[string]uuid.UUID
	space  uuid.UUID // restricted: alice is a space viewer, bob a contributor
	router http.Handler
	jwt    *security.JWTProvider
	lc     *lifecycle.Service
	graph  *recordingGraph
	files  storage.Storage
	hyg    *appHygiene.Service
	labels uuid.UUID // the confidential label
}

// seedLifecycle builds a workspace (owner, admin, alice, bob, viewer — alice
// and bob are members) and the server's knowledge route table behind the
// real Authenticate middleware, with the lifecycle service wired.
func seedLifecycle(t *testing.T) *lcFixture {
	t.Helper()
	pool := testPool(t)
	f := &lcFixture{pool: pool, client: &postgres.Client{Pool: pool}, org: uuid.New(), space: uuid.New(), graph: &recordingGraph{},
		users: map[string]uuid.UUID{"owner": uuid.New(), "admin": uuid.New(), "alice": uuid.New(), "bob": uuid.New(), "viewer": uuid.New()}}
	ctx := context.Background()
	role := map[string]string{"owner": "owner", "admin": "admin", "alice": "member", "bob": "member", "viewer": "viewer"}
	var all []uuid.UUID
	for _, id := range f.users {
		all = append(all, id)
	}
	t.Cleanup(func() {
		c := orgScope(f.org)
		_, _ = pool.Exec(c, `DELETE FROM knowledge_shares WHERE org_id = $1`, f.org)
		_, _ = pool.Exec(c, `DELETE FROM memory_records WHERE org_id = $1`, f.org)
		_, _ = pool.Exec(c, `DELETE FROM decision_memory WHERE org_id = $1`, f.org)
		_, _ = pool.Exec(c, `DELETE FROM relationship_candidates WHERE org_id = $1`, f.org)
		_, _ = pool.Exec(c, `DELETE FROM documents WHERE org_id = $1`, f.org)
		_, _ = pool.Exec(c, `DELETE FROM canonical_entities WHERE org_id = $1`, f.org)
		_, _ = pool.Exec(c, `DELETE FROM knowledge_space_members WHERE space_id = $1`, f.space)
		_, _ = pool.Exec(c, `DELETE FROM knowledge_spaces WHERE org_id = $1`, f.org)
		_, _ = pool.Exec(c, `DELETE FROM audit_logs WHERE org_id = $1`, f.org)
		_, _ = pool.Exec(c, `DELETE FROM organization_members WHERE org_id = $1`, f.org)
		_, _ = pool.Exec(c, `DELETE FROM organizations WHERE id = $1`, f.org)
		_, _ = pool.Exec(c, `DELETE FROM users WHERE id = ANY($1)`, all)
	})
	mustExec(t, orgScope(f.org), pool, `INSERT INTO organizations (id, name) VALUES ($1, 'Lifecycle Org')`, f.org)
	for name, id := range f.users {
		mustExec(t, orgScope(f.org), pool, `INSERT INTO users (id, email, name, status) VALUES ($1, $2, $3, 'active')`, id, id.String()+"@example.test", strings.ToUpper(name[:1])+name[1:])
		mustExec(t, orgScope(f.org), pool, `INSERT INTO organization_members (org_id, user_id, role) VALUES ($1, $2, $3)`, f.org, id, role[name])
	}
	mustExec(t, orgScope(f.org), pool, `INSERT INTO knowledge_spaces (id, org_id, slug, name, visibility, created_by) VALUES ($1, $2, $3, 'Board', 'restricted', $4)`,
		f.space, f.org, "b-"+f.space.String()[:8], f.users["owner"])
	mustExec(t, orgScope(f.org), pool, `INSERT INTO knowledge_space_members (space_id, user_id, role) VALUES ($1, $2, 'viewer'), ($1, $3, 'contributor')`,
		f.space, f.users["alice"], f.users["bob"])
	f.labels = uuid.New()
	mustExec(t, orgScope(f.org), pool, `INSERT INTO knowledge_labels (id, workspace_id, name, sensitivity) VALUES ($1, $2, 'Confidential', 'confidential')`, f.labels, f.org)

	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	f.files = local.NewLocalStorage(t.TempDir())
	f.lc = lifecycle.NewService(f.client, log)
	f.lc.SetGraphPurger(f.graph)
	f.lc.SetFileStore(f.files)
	f.hyg = appHygiene.NewService(f.client, log)
	f.hyg.SetPurger(f.lc)

	ingestion := newIngestionForTest(t, pool)
	docRepo := postgres.NewDocumentRepository(f.client)
	docH := dochttp.NewDocumentHandler(ingestion, docRepo, postgres.NewProcessingJobRepository(f.client), metering.NewService(nil), log)
	spacesSvc := appSpaces.NewService(f.client, log)
	docH.SetSpaces(spacesSvc)
	docH.SetEvidenceRepo(postgres.NewEvidenceRepository(f.client))
	docH.SetLifecycle(f.lc)
	docH.SetReadAccess(access.NewChecker(pool))
	docH.SetLabelEnforcer(labels.NewEnforcer(labels.NewService(labels.NewRepositoryWithPool(pool)), log))
	captureSvc := services.NewCaptureService(docRepo, postgres.NewEvidenceRepository(f.client), postgres.NewProcessingJobRepository(f.client),
		metering.NewService(nil), nil, log)

	jwt, err := security.NewJWTProvider("integration-test-secret-that-is-long-enough")
	if err != nil {
		t.Fatal(err)
	}
	f.jwt = jwt
	auth := middleware.NewAuthMiddleware(jwt, f.client, nil)
	router := chi.NewRouter()
	router.Route("/api/v1", func(r chi.Router) {
		r.Use(auth.Authenticate)
		dochttp.KnowledgeRoutes{
			Documents:   docH,
			Capture:     dochttp.NewCaptureHandler(captureSvc),
			Spaces:      dochttp.NewSpacesHandler(spacesSvc),
			Hygiene:     dochttp.NewHygieneHandler(f.hyg),
			Collections: dochttp.NewCollectionsHandler(nil),
			Manage:      middleware.RequireManager,
		}.Mount(r)
	})
	f.router = router
	_ = ctx
	return f
}

func (f *lcFixture) request(t *testing.T, who, method, path string, body io.Reader, contentType string) (int, string) {
	t.Helper()
	tok, err := f.jwt.GenerateToken(security.JWTClaims{UserID: f.users[who], OrganizationID: f.org, Role: "member"})
	if err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(method, "/api/v1"+path, body)
	req.Header.Set("Authorization", "Bearer "+tok)
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	rec := httptest.NewRecorder()
	f.router.ServeHTTP(rec, req)
	return rec.Code, rec.Body.String()
}

func (f *lcFixture) call(t *testing.T, who, method, path string, body any) (int, string) {
	t.Helper()
	var rd io.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		rd = bytes.NewReader(b)
	}
	return f.request(t, who, method, path, rd, "application/json")
}

type docOpt struct {
	creator    string // user key, "" = no owner
	space      bool
	private    bool
	path       string // storage path (".md" makes it a note)
	text       string
	deletedAgo time.Duration // > 0: in the trash since that long
}

// newDoc inserts a completed document with one evidence row and one chunk.
func (f *lcFixture) newDoc(t *testing.T, o docOpt) uuid.UUID {
	t.Helper()
	id, ev := uuid.New(), uuid.New()
	var creator, space any
	if o.creator != "" {
		creator = f.users[o.creator]
	}
	if o.space {
		space = f.space
	}
	vis := "workspace"
	if o.private {
		vis = "private"
	}
	var deleted any
	if o.deletedAgo > 0 {
		deleted = time.Now().Add(-o.deletedAgo)
	}
	if o.text == "" {
		o.text = "Lifecycle zebra " + id.String()
	}
	mustExec(t, orgScope(f.org), f.pool, `INSERT INTO documents (id, org_id, title, content_hash, storage_path, status, created_by, space_id, visibility, deleted_at)
		VALUES ($1, $2, 'Doc', $3, $4, 'completed', $5, $6, $7, $8)`, id, f.org, "h-"+id.String(), o.path, creator, space, vis, deleted)
	mustExec(t, orgScope(f.org), f.pool, `INSERT INTO evidence (id, doc_id, extracted_text, confidence_score, metadata) VALUES ($1, $2, $3, 0.9, '{"topic":"lifecycle"}')`, ev, id, o.text)
	mustExec(t, orgScope(f.org), f.pool, `INSERT INTO evidence_chunk_embeddings (evidence_id, chunk_index, chunk_text, embedding_vec, model_name) VALUES ($1, 0, $2, array_fill(0.5::real, ARRAY[1024])::vector, 'stub')`, ev, o.text)
	return id
}

func (f *lcFixture) count(t *testing.T, sql string, args ...any) int {
	t.Helper()
	var n int
	if err := f.pool.QueryRow(orgScope(f.org), sql, args...).Scan(&n); err != nil {
		t.Fatalf("count %q: %v", sql, err)
	}
	return n
}

func dataOf(t *testing.T, body string, out any) {
	t.Helper()
	var env struct {
		Data json.RawMessage `json:"data"`
	}
	if err := json.Unmarshal([]byte(body), &env); err != nil {
		t.Fatalf("decode %s: %v", body, err)
	}
	if err := json.Unmarshal(env.Data, out); err != nil {
		t.Fatalf("decode data %s: %v", env.Data, err)
	}
}

func want(t *testing.T, what string, got int, body string, status int) {
	t.Helper()
	if got != status {
		t.Errorf("%s: status %d, want %d (%s)", what, got, status, body)
	}
}

// TestDocumentOwnership_DeleteAndPrivate: owners delete their own items, a
// private item is invisible to everyone else (admins included).
func TestDocumentOwnership_DeleteAndPrivate(t *testing.T) {
	f := seedLifecycle(t)

	t.Run("owner deletes own item outside a space, another member can't", func(t *testing.T) {
		d := f.newDoc(t, docOpt{creator: "alice"})
		code, body := f.call(t, "bob", http.MethodDelete, "/documents/"+d.String(), nil)
		want(t, "bob deletes alice's item", code, body, 403)
		if f.count(t, `SELECT count(*) FROM documents WHERE id = $1 AND deleted_at IS NULL`, d) != 1 {
			t.Fatal("document trashed despite 403")
		}
		code, body = f.call(t, "alice", http.MethodDelete, "/documents/"+d.String(), nil)
		want(t, "alice deletes her item", code, body, 200)
		var by uuid.UUID
		if err := f.pool.QueryRow(orgScope(f.org), `SELECT deleted_by FROM documents WHERE id = $1 AND deleted_at IS NOT NULL`, d).Scan(&by); err != nil || by != f.users["alice"] {
			t.Errorf("deleted_by = %v (%v), want alice", by, err)
		}
		if f.count(t, `SELECT count(*) FROM audit_logs WHERE org_id = $1 AND action = 'document.trashed' AND resource_id = $2`, f.org, d.String()) != 1 {
			t.Error("trash not audit-logged")
		}
		// A legacy item (no owner) is still managers-only outside a space.
		legacy := f.newDoc(t, docOpt{})
		code, body = f.call(t, "alice", http.MethodDelete, "/documents/"+legacy.String(), nil)
		want(t, "member deletes ownerless commons item", code, body, 403)
		code, body = f.call(t, "viewer", http.MethodDelete, "/documents/"+f.newDoc(t, docOpt{creator: "viewer"}).String(), nil)
		want(t, "viewer deletes own item", code, body, 403)
	})

	t.Run("inside a space the space role governs edits, the creator may still delete", func(t *testing.T) {
		d := f.newDoc(t, docOpt{creator: "alice", space: true})
		code, body := f.call(t, "alice", http.MethodPatch, "/documents/"+d.String(), map[string]string{"title": "Renamed"})
		want(t, "space viewer renames own item", code, body, 403)
		code, body = f.call(t, "alice", http.MethodGet, "/documents/"+d.String(), nil)
		want(t, "alice reads", code, body, 200)
		var doc map[string]any
		dataOf(t, body, &doc)
		if doc["can_delete"] != true || doc["can_edit"] != false || doc["is_owner"] != true {
			t.Errorf("flags for space-viewer creator: %v", doc)
		}
		code, body = f.call(t, "alice", http.MethodDelete, "/documents/"+d.String(), nil)
		want(t, "space viewer deletes own item", code, body, 200)
	})

	t.Run("private items are visible to their owner only", func(t *testing.T) {
		d := f.newDoc(t, docOpt{creator: "alice", private: true})
		for _, who := range []string{"bob", "admin", "owner", "viewer"} {
			code, body := f.call(t, who, http.MethodGet, "/documents/"+d.String(), nil)
			want(t, who+" reads alice's private item", code, body, 404)
			code, body = f.call(t, who, http.MethodGet, "/documents/"+d.String()+"/text", nil)
			want(t, who+" reads private text", code, body, 404)
			if who != "viewer" { // viewers are refused every mutation by the middleware
				code, body = f.call(t, who, http.MethodDelete, "/documents/"+d.String(), nil)
				want(t, who+" deletes private item", code, body, 404)
			}
			_, body = f.call(t, who, http.MethodGet, "/documents/?limit=200", nil)
			if strings.Contains(body, d.String()) {
				t.Errorf("%s lists alice's private item", who)
			}
			_, body = f.call(t, who, http.MethodGet, "/documents/cards?limit=200", nil)
			if strings.Contains(body, d.String()) {
				t.Errorf("%s sees alice's private item as a card", who)
			}
		}
		code, body := f.call(t, "alice", http.MethodGet, "/documents/"+d.String(), nil)
		want(t, "alice reads her private item", code, body, 200)
		var doc struct {
			Visibility string `json:"visibility"`
			IsOwner    bool   `json:"is_owner"`
			Owner      *struct {
				ID, Name string
			} `json:"owner"`
		}
		dataOf(t, body, &doc)
		if doc.Visibility != "private" || !doc.IsOwner || doc.Owner == nil || doc.Owner.ID != f.users["alice"].String() || doc.Owner.Name != "Alice" {
			t.Errorf("owner view: %+v", doc)
		}
		_, body = f.call(t, "alice", http.MethodGet, "/documents/?limit=200", nil)
		if !strings.Contains(body, d.String()) {
			t.Error("alice's list misses her private item")
		}
	})
}

func TestPatchDocument_RenameSensitivityVisibility(t *testing.T) {
	f := seedLifecycle(t)
	d := f.newDoc(t, docOpt{creator: "alice"})
	path := "/documents/" + d.String()

	t.Run("rename", func(t *testing.T) {
		code, body := f.call(t, "bob", http.MethodPatch, path, map[string]string{"title": "  Q3 plan  "})
		want(t, "member renames a commons item", code, body, 200)
		var doc struct{ Title string }
		dataOf(t, body, &doc)
		if doc.Title != "Q3 plan" {
			t.Errorf("title = %q", doc.Title)
		}
		code, body = f.call(t, "bob", http.MethodPatch, path, map[string]string{"title": "   "})
		want(t, "empty title", code, body, 400)
		code, body = f.call(t, "bob", http.MethodPatch, path, map[string]string{"title": strings.Repeat("x", 501)})
		want(t, "long title", code, body, 400)
		code, body = f.call(t, "bob", http.MethodPatch, path, map[string]string{})
		want(t, "empty patch", code, body, 400)
		code, body = f.call(t, "viewer", http.MethodPatch, path, map[string]string{"title": "x"})
		want(t, "viewer renames", code, body, 403)
	})

	t.Run("sensitivity", func(t *testing.T) {
		code, body := f.call(t, "bob", http.MethodPatch, path, map[string]string{"sensitivity": "public"})
		want(t, "non-owner member sets sensitivity", code, body, 403)
		code, body = f.call(t, "alice", http.MethodPatch, path, map[string]string{"sensitivity": "secret"})
		want(t, "unknown label", code, body, 400)
		code, body = f.call(t, "alice", http.MethodPatch, path, map[string]string{"sensitivity": "confidential"})
		want(t, "owner sets a label she can't read", code, body, 403)
		code, body = f.call(t, "alice", http.MethodPatch, path, map[string]string{"sensitivity": "public"})
		want(t, "owner sets public", code, body, 200)

		mustExec(t, orgScope(f.org), f.pool, `INSERT INTO label_grants (workspace_id, label_id, user_id) VALUES ($1, $2, $3)`, f.org, f.labels, f.users["alice"])
		code, body = f.call(t, "alice", http.MethodPatch, path, map[string]string{"sensitivity": "Confidential"})
		want(t, "owner with a grant sets confidential", code, body, 200)
		code, body = f.call(t, "bob", http.MethodGet, path, nil)
		if code == 200 {
			t.Errorf("bob (no grant) still reads the confidential item: %s", body)
		}
		code, body = f.call(t, "admin", http.MethodPatch, path, map[string]string{"sensitivity": "internal"})
		want(t, "manager without the confidential grant changes a confidential item", code, body, 403)
		code, body = f.call(t, "alice", http.MethodPatch, path, map[string]string{"sensitivity": "internal"})
		want(t, "owner resets to internal", code, body, 200)
		code, body = f.call(t, "admin", http.MethodPatch, path, map[string]string{"sensitivity": "public"})
		want(t, "manager sets a label on someone else's item", code, body, 200)
		code, body = f.call(t, "alice", http.MethodPatch, path, map[string]string{"sensitivity": "internal"})
		want(t, "owner resets to internal", code, body, 200)
		if f.count(t, `SELECT count(*) FROM documents WHERE id = $1 AND sensitivity = 'internal'`, d) != 1 {
			t.Error("sensitivity not stored")
		}
	})

	t.Run("visibility", func(t *testing.T) {
		code, body := f.call(t, "bob", http.MethodPatch, path, map[string]string{"visibility": "private"})
		want(t, "non-owner makes it private", code, body, 403)
		code, body = f.call(t, "alice", http.MethodPatch, path, map[string]string{"visibility": "hidden"})
		want(t, "unknown visibility", code, body, 400)
		code, body = f.call(t, "alice", http.MethodPatch, path, map[string]string{"visibility": "private"})
		want(t, "owner makes it private", code, body, 200)
		for _, who := range []string{"bob", "admin"} {
			code, body = f.call(t, who, http.MethodGet, path, nil)
			want(t, who+" reads the now-private item", code, body, 404)
		}
		code, body = f.call(t, "alice", http.MethodPatch, path, map[string]string{"visibility": "workspace"})
		want(t, "owner shares it again", code, body, 200)
		code, body = f.call(t, "bob", http.MethodGet, path, nil)
		want(t, "bob reads it again", code, body, 200)

		code, body = f.call(t, "admin", http.MethodPatch, path, map[string]string{"visibility": "private"})
		want(t, "admin makes someone else's item private", code, body, 403)

		legacy := f.newDoc(t, docOpt{})
		code, body = f.call(t, "admin", http.MethodPatch, "/documents/"+legacy.String(), map[string]string{"visibility": "private"})
		want(t, "private without an owner", code, body, 403)
	})

	if f.count(t, `SELECT count(*) FROM audit_logs WHERE org_id = $1 AND action = 'document.updated' AND resource_id = $2`, f.org, d.String()) == 0 {
		t.Error("metadata changes not audit-logged")
	}
}

// lcRetrieval runs the keyword, semantic and metadata arms plus the shared
// checker for a caller and reports whether doc reached any of them.
func lcRetrieval(t *testing.T, f *lcFixture, who string, doc, ev uuid.UUID) map[string]bool {
	t.Helper()
	c := access.Caller{OrgID: f.org.String(), UserID: f.users[who].String(), RoleIDs: access.RoleStrings(access.MembershipRoleIDs("member", false))}
	sq := &domainSearch.StructuredQuery{OriginalQuery: "Lifecycle", OrgID: f.org.String(), UserID: c.UserID, RoleIDs: c.RoleIDs,
		Metadata: map[string]string{"topic": "lifecycle"}, Limit: 50}
	ctx := orgScope(f.org)
	out := map[string]bool{}
	k, err := appSearch.NewKeywordRetriever(f.client).Retrieve(ctx, sq)
	if err != nil {
		t.Fatal(err)
	}
	out["keyword"] = docSet(k)[doc.String()]
	sem, err := appSearch.NewSemanticRetriever(stubEmbedder{}, infraSearch.NewPostgresSimilarityProvider(f.client)).Retrieve(ctx, sq)
	if err != nil {
		t.Fatal(err)
	}
	out["semantic"] = docSet(sem)[doc.String()]
	m, err := appSearch.NewMetadataRetriever(f.client).Retrieve(ctx, sq)
	if err != nil {
		t.Fatal(err)
	}
	out["metadata"] = docSet(m)[doc.String()]
	chk := access.NewChecker(f.pool)
	r, err := chk.ReadableDocs(ctx, c, []string{doc.String()})
	if err != nil {
		t.Fatal(err)
	}
	out["checker"] = r[doc.String()]
	e, err := chk.ReadableEvidence(ctx, c, []string{ev.String()}, nil) // the graph arm's filter
	if err != nil {
		t.Fatal(err)
	}
	out["graph evidence"] = e[ev.String()] != ""
	mirror := &memDomain.MemoryRecord{Key: "doc:" + doc.String(), Scope: memDomain.ScopeWorkspace, Sensitivity: "internal"}
	kept, err := chk.FilterMemory(ctx, c, []*memDomain.MemoryRecord{mirror})
	if err != nil {
		t.Fatal(err)
	}
	out["memory recall"] = len(kept) == 1
	return out
}

func TestTrashRestore(t *testing.T) {
	f := seedLifecycle(t)
	d := f.newDoc(t, docOpt{creator: "alice"})
	var ev uuid.UUID
	_ = f.pool.QueryRow(orgScope(f.org), `SELECT id FROM evidence WHERE doc_id = $1`, d).Scan(&ev)
	path := "/documents/" + d.String()

	for arm, ok := range lcRetrieval(t, f, "bob", d, ev) {
		if !ok {
			t.Fatalf("fixture: live item missing from %s", arm)
		}
	}
	code, body := f.call(t, "alice", http.MethodDelete, path, nil)
	want(t, "trash", code, body, 200)
	for arm, ok := range lcRetrieval(t, f, "bob", d, ev) {
		if ok {
			t.Errorf("trashed item still reaches %s", arm)
		}
	}
	code, body = f.call(t, "alice", http.MethodGet, path, nil)
	want(t, "read trashed", code, body, 404)

	// Trash listing: readable items, with who may restore.
	type item struct {
		ID         string    `json:"id"`
		CanRestore bool      `json:"can_restore"`
		PurgeAfter time.Time `json:"purge_after"`
		Owner      *struct{ ID string }
		DeletedBy  *struct{ ID string } `json:"deleted_by"`
	}
	find := func(who string, id uuid.UUID) *item {
		t.Helper()
		code, body := f.call(t, who, http.MethodGet, "/documents/trash", nil)
		want(t, who+" lists trash", code, body, 200)
		var items []item
		dataOf(t, body, &items)
		for i := range items {
			if items[i].ID == id.String() {
				return &items[i]
			}
		}
		return nil
	}
	if it := find("alice", d); it == nil || !it.CanRestore || it.Owner == nil || it.DeletedBy == nil || it.PurgeAfter.Before(time.Now().Add(29*24*time.Hour)) {
		t.Errorf("alice's trash entry: %+v", it)
	}
	if it := find("bob", d); it == nil || it.CanRestore {
		t.Errorf("bob's trash entry (readable, not restorable): %+v", it)
	}

	code, body = f.call(t, "bob", http.MethodPost, path+"/restore", nil)
	want(t, "bob restores alice's item", code, body, 403)
	code, body = f.call(t, "alice", http.MethodPost, path+"/restore", nil)
	want(t, "alice restores", code, body, 200)
	code, body = f.call(t, "bob", http.MethodGet, path, nil)
	want(t, "restored item readable", code, body, 200)
	for arm, ok := range lcRetrieval(t, f, "bob", d, ev) {
		if !ok {
			t.Errorf("restored item missing from %s", arm)
		}
	}
	code, body = f.call(t, "alice", http.MethodPost, path+"/restore", nil)
	want(t, "restore a live item", code, body, 404)
	if f.count(t, `SELECT count(*) FROM audit_logs WHERE org_id = $1 AND action = 'document.restored' AND resource_id = $2`, f.org, d.String()) != 1 {
		t.Error("restore not audit-logged")
	}

	// A trashed private item stays invisible to others in the trash too.
	p := f.newDoc(t, docOpt{creator: "alice", private: true, deletedAgo: time.Hour})
	if it := find("bob", p); it != nil {
		t.Error("bob sees alice's private item in the trash")
	}
	code, body = f.call(t, "bob", http.MethodPost, "/documents/"+p.String()+"/restore", nil)
	want(t, "bob restores a private item", code, body, 404)
	if it := find("alice", p); it == nil {
		t.Error("alice misses her private item in the trash")
	}

	// Past the restore window.
	old := f.newDoc(t, docOpt{creator: "alice", deletedAgo: 31 * 24 * time.Hour})
	if it := find("alice", old); it != nil {
		t.Error("an item past the restore window is listed")
	}
	code, body = f.call(t, "alice", http.MethodPost, "/documents/"+old.String()+"/restore", nil)
	want(t, "restore after 30 days", code, body, 410)
}

// seedDerived attaches every kind of derived row to doc (and a sibling doc
// that shares one entity), returning what the purge assertions need.
type derived struct {
	doc, sibling, ev, canonOnly, canonShared, siblingRel, decisionBoth, file string
}

func seedDerived(t *testing.T, f *lcFixture, doc uuid.UUID) derived {
	t.Helper()
	ctx := orgScope(f.org)
	sib := f.newDoc(t, docOpt{creator: "bob"})
	out := derived{doc: doc.String(), sibling: sib.String()}
	_ = f.pool.QueryRow(ctx, `SELECT id::text FROM evidence WHERE doc_id = $1`, doc).Scan(&out.ev)

	// A stored original file.
	path := f.files.GeneratePath("original.pdf")
	if _, err := f.files.Save(ctx, path, strings.NewReader("%PDF-1.4 original bytes")); err != nil {
		t.Fatal(err)
	}
	mustExec(t, orgScope(f.org), f.pool, `UPDATE documents SET storage_path = $2 WHERE id = $1`, doc, path)
	out.file = path

	job, sibJob := uuid.New(), uuid.New()
	mustExec(t, orgScope(f.org), f.pool, `INSERT INTO processing_jobs (id, doc_id, org_id, status) VALUES ($1, $2, $3, 'completed'), ($4, $5, $3, 'completed')`, job, doc, f.org, sibJob, sib)
	mustExec(t, orgScope(f.org), f.pool, `INSERT INTO evidence_embeddings (evidence_id, embedding, model_name, model_version, dimensions, processing_run_id) VALUES ($1, '{0.1}', 'stub', '1', 1, $2)`, out.ev, job)
	mustExec(t, orgScope(f.org), f.pool, `INSERT INTO ai_analysis_results (doc_id, job_id, summary) VALUES ($1, $2, 'summary')`, doc, job)

	only, shared := uuid.New(), uuid.New()
	out.canonOnly, out.canonShared = only.String(), shared.String()
	mustExec(t, orgScope(f.org), f.pool, `INSERT INTO canonical_entities (id, org_id, entity_type, canonical_name, normalized_name) VALUES ($1, $3, 'PROJECT', 'Okapi', $4), ($2, $3, 'PROJECT', 'Zebra', $5)`, only, shared, f.org, "okapi-"+only.String(), "zebra-"+shared.String())
	mOnly, mShared, mSib, mSib2 := uuid.New(), uuid.New(), uuid.New(), uuid.New()
	mustExec(t, orgScope(f.org), f.pool, `INSERT INTO ai_entities (id, doc_id, job_id, entity_type, name, canonical_id) VALUES ($1, $2, $3, 'PROJECT', 'Okapi', $4), ($5, $2, $3, 'PROJECT', 'Zebra', $6)`, mOnly, doc, job, only, mShared, shared)
	mustExec(t, orgScope(f.org), f.pool, `INSERT INTO ai_entities (id, doc_id, job_id, entity_type, name, canonical_id) VALUES ($1, $2, $3, 'PROJECT', 'Zebra', $4), ($5, $2, $3, 'PROJECT', 'Lion', NULL)`, mSib, sib, sibJob, shared, mSib2)
	rel := uuid.New()
	mustExec(t, orgScope(f.org), f.pool, `INSERT INTO ai_relationships (id, doc_id, job_id, from_entity_id, to_entity_id, relation_type) VALUES ($1, $2, $3, $4, $5, 'FUNDS')`, rel, doc, job, mOnly, mShared)
	// The sibling's edge was superseded by the purged document's edge (036),
	// and a discovery candidate is anchored on its mentions (038) — the two
	// references that used to block the delete.
	sibRel := uuid.New()
	out.siblingRel = sibRel.String()
	mustExec(t, orgScope(f.org), f.pool, `INSERT INTO ai_relationships (id, doc_id, job_id, from_entity_id, to_entity_id, relation_type, superseded_by) VALUES ($1, $2, $3, $4, $5, 'OWNS', $6)`, sibRel, sib, sibJob, mSib, mSib2, rel)
	mustExec(t, orgScope(f.org), f.pool, `INSERT INTO relationship_candidates (org_id, canonical_a, canonical_b, anchor_mention_a, anchor_mention_b) VALUES ($1, $2, $3, $4, $5)`, f.org, only, shared, mOnly, mShared)

	// Memory mirror + a memory derived from it; decisions from it only and from both.
	mustExec(t, orgScope(f.org), f.pool, `INSERT INTO memory_records (org_id, layer, key, value, status, scope) VALUES
		($1, 'long_term', 'doc:'||$2::text, '{"text":"mirror"}', 'Validated', 'workspace'),
		($1, 'long_term', 'commitment:x', jsonb_build_object('doc_id', $2::text), 'Validated', 'workspace')`, f.org, doc)
	both := uuid.New()
	out.decisionBoth = both.String()
	mustExec(t, orgScope(f.org), f.pool, `INSERT INTO decision_memory (org_id, decision_name, rationale, evidence_refs) VALUES ($1, 'Only', 'r', jsonb_build_array($2::text))`, f.org, doc)
	mustExec(t, orgScope(f.org), f.pool, `INSERT INTO decision_memory (id, org_id, decision_name, rationale, evidence_refs) VALUES ($1, $2, 'Both', 'r', jsonb_build_array($3::text, $4::text))`, both, f.org, doc, sib)
	mustExec(t, orgScope(f.org), f.pool, `INSERT INTO decision_memory (org_id, decision_name, rationale, source_type, source_id) VALUES ($1, 'Sourced', 'r', 'document', $2::text)`, f.org, doc)

	// Versions, shares, links, collections, citations.
	mustExec(t, orgScope(f.org), f.pool, `INSERT INTO document_versions (org_id, doc_id, version, text) VALUES ($1, $2, 1, 'old text')`, f.org, doc)
	mustExec(t, orgScope(f.org), f.pool, `INSERT INTO knowledge_shares (org_id, object_type, object_id, subject_type, subject_id, granted_by) VALUES ($1, 'document', $2, 'user', $3, $3)`, f.org, doc, f.users["bob"])
	mustExec(t, orgScope(f.org), f.pool, `INSERT INTO document_shares (token, doc_id) VALUES ($1, $2)`, "tok-"+doc.String(), doc)
	a, b := doc.String(), sib.String()
	if b < a {
		a, b = b, a
	}
	mustExec(t, orgScope(f.org), f.pool, `INSERT INTO document_links (id, org_id, doc_id_a, doc_id_b, created_by) VALUES ($1, $2, $3, $4, $5)`, uuid.New(), f.org, a, b, f.users["alice"])
	coll := uuid.New()
	mustExec(t, orgScope(f.org), f.pool, `INSERT INTO collections (id, org_id, user_id, name) VALUES ($1, $2, $3, 'C')`, coll, f.org, f.users["alice"])
	mustExec(t, orgScope(f.org), f.pool, `INSERT INTO collection_documents (collection_id, doc_id) VALUES ($1, $2)`, coll, doc)
	mustExec(t, orgScope(f.org), f.pool, `INSERT INTO search_provenance (history_id, chunk_id, document_id) VALUES ($1, 'c0', $2)`, uuid.New(), doc.String())
	mustExec(t, orgScope(f.org), f.pool, `INSERT INTO evidence_links (entity_id, entity_type, evidence_id) VALUES ('e', 'PROJECT', $1)`, out.ev)
	return out
}

// derivedCounts is every row the purge must remove, by table.
func derivedCounts(t *testing.T, f *lcFixture, d derived) map[string]int {
	t.Helper()
	doc, ev, canon := d.doc, d.ev, d.canonOnly
	q := []struct {
		name, sql string
		arg       string
	}{
		{"documents", `SELECT count(*) FROM documents WHERE id = $1::uuid`, doc},
		{"evidence", `SELECT count(*) FROM evidence WHERE doc_id = $1::uuid`, doc},
		{"evidence_chunk_embeddings", `SELECT count(*) FROM evidence_chunk_embeddings WHERE evidence_id = $1::uuid`, ev},
		{"evidence_embeddings", `SELECT count(*) FROM evidence_embeddings WHERE evidence_id = $1::uuid`, ev},
		{"evidence_links", `SELECT count(*) FROM evidence_links WHERE evidence_id = $1::uuid`, ev},
		{"processing_jobs", `SELECT count(*) FROM processing_jobs WHERE doc_id = $1::uuid`, doc},
		{"ai_entities", `SELECT count(*) FROM ai_entities WHERE doc_id = $1::uuid`, doc},
		{"ai_relationships", `SELECT count(*) FROM ai_relationships WHERE doc_id = $1::uuid`, doc},
		{"ai_analysis_results", `SELECT count(*) FROM ai_analysis_results WHERE doc_id = $1::uuid`, doc},
		{"canonical entity known only from it", `SELECT count(*) FROM canonical_entities WHERE id = $1::uuid`, canon},
		{"relationship_candidates", `SELECT count(*) FROM relationship_candidates WHERE canonical_a = $1::uuid OR canonical_b = $1::uuid`, canon},
		{"memory_records", `SELECT count(*) FROM memory_records WHERE key = 'doc:'||$1::text OR value->>'doc_id' = $1::text`, doc},
		{"decisions from it", `SELECT count(*) FROM decision_memory WHERE evidence_refs = jsonb_build_array($1::text) OR source_id = $1::text`, doc},
		{"decision refs to it", `SELECT count(*) FROM decision_memory WHERE evidence_refs ? $1::text`, doc},
		{"document_versions", `SELECT count(*) FROM document_versions WHERE doc_id = $1::uuid`, doc},
		{"knowledge_shares", `SELECT count(*) FROM knowledge_shares WHERE object_id = $1::uuid`, doc},
		{"document_shares", `SELECT count(*) FROM document_shares WHERE doc_id = $1::uuid`, doc},
		{"document_links", `SELECT count(*) FROM document_links WHERE doc_id_a = $1::uuid OR doc_id_b = $1::uuid`, doc},
		{"collection_documents", `SELECT count(*) FROM collection_documents WHERE doc_id = $1::uuid`, doc},
		{"search_provenance", `SELECT count(*) FROM search_provenance WHERE document_id = $1::text`, doc},
	}
	out := map[string]int{}
	for _, c := range q {
		out[c.name] = f.count(t, c.sql, c.arg)
	}
	return out
}

func TestPurge_RemovesEverythingDerived_AndRespectsLegalHold(t *testing.T) {
	f := seedLifecycle(t)
	ctx := orgScope(f.org)
	doc := f.newDoc(t, docOpt{creator: "alice", deletedAgo: 31 * 24 * time.Hour})
	d := seedDerived(t, f, doc)
	recent := f.newDoc(t, docOpt{creator: "alice", deletedAgo: 5 * 24 * time.Hour})

	before := derivedCounts(t, f, d)
	for name, n := range before {
		if n == 0 {
			t.Fatalf("fixture: no %s rows before the purge", name)
		}
	}

	// Legal hold: nothing tied to the trashed document is touched.
	mustExec(t, orgScope(f.org), f.pool, `UPDATE organizations SET legal_hold = TRUE WHERE id = $1`, f.org)
	rep, err := f.hyg.Run(ctx, f.org.String())
	if err != nil {
		t.Fatal(err)
	}
	if !rep.LegalHold || rep.PurgedDocuments != 0 || rep.DeletedDocEvidence != 0 {
		t.Errorf("hygiene under legal hold: %+v", rep)
	}
	for name, n := range derivedCounts(t, f, d) {
		if n != before[name] {
			t.Errorf("legal hold: %s went from %d to %d", name, before[name], n)
		}
	}
	if pr, err := f.lc.PurgeExpired(ctx, f.org.String()); err != nil || !pr.SkippedByHold || pr.Purged != 0 {
		t.Errorf("PurgeExpired under hold: %+v, %v", pr, err)
	}
	if len(f.graph.docs) != 0 {
		t.Error("graph purged under legal hold")
	}

	// Hold lifted: the next pass purges it all.
	mustExec(t, orgScope(f.org), f.pool, `UPDATE organizations SET legal_hold = FALSE WHERE id = $1`, f.org)
	rep, err = f.hyg.Run(ctx, f.org.String())
	if err != nil {
		t.Fatal(err)
	}
	if rep.PurgedDocuments != 1 || rep.FailedPurges != 0 {
		t.Fatalf("hygiene report: %+v", rep)
	}
	for name, n := range derivedCounts(t, f, d) {
		if n != 0 {
			t.Errorf("after purge: %d %s rows remain", n, name)
		}
	}
	// What other documents still need is kept.
	if f.count(t, `SELECT count(*) FROM canonical_entities WHERE id = $1`, d.canonShared) != 1 {
		t.Error("a canonical entity the sibling still mentions was deleted")
	}
	if f.count(t, `SELECT count(*) FROM ai_relationships WHERE id = $1 AND superseded_by IS NULL`, d.siblingRel) != 1 {
		t.Error("the sibling's edge was not kept (with its superseded_by cleared)")
	}
	if f.count(t, `SELECT count(*) FROM decision_memory WHERE id = $1 AND evidence_refs = jsonb_build_array($2::text)`, d.decisionBoth, d.sibling) != 1 {
		t.Error("a decision also supported by the sibling lost the sibling ref or was deleted")
	}
	if ok, _ := f.files.Exists(ctx, d.file); ok {
		t.Error("stored original file not deleted")
	}
	if len(f.graph.docs) != 1 || f.graph.docs[0] != d.doc {
		t.Errorf("graph purge calls: %v", f.graph.docs)
	}
	if f.count(t, `SELECT count(*) FROM audit_logs WHERE org_id = $1 AND action = 'document.purged' AND resource_id = $2`, f.org, d.doc) != 1 {
		t.Error("purge not audit-logged")
	}
	// Inside the window: untouched.
	if f.count(t, `SELECT count(*) FROM documents WHERE id = $1`, recent) != 1 {
		t.Error("an item trashed 5 days ago was purged")
	}
}

func TestNoteVersions(t *testing.T) {
	f := seedLifecycle(t)
	note := f.newDoc(t, docOpt{creator: "alice", path: "2026/10/note.md", text: "first draft"})
	path := "/documents/" + note.String()
	jobs := func() int {
		return f.count(t, `SELECT count(*) FROM processing_jobs WHERE doc_id = $1 AND status = 'queued'`, note)
	}

	code, body := f.call(t, "alice", http.MethodPatch, path+"/content", map[string]any{"plain_text": "second draft"})
	want(t, "edit 1", code, body, 200)
	code, body = f.call(t, "alice", http.MethodPatch, path+"/content", map[string]any{"plain_text": "second draft"})
	want(t, "save unchanged", code, body, 200)
	code, body = f.call(t, "bob", http.MethodPatch, path+"/content", map[string]any{"plain_text": "third draft"})
	want(t, "edit 2", code, body, 200)
	queuedAfterEdits := jobs()
	if queuedAfterEdits == 0 {
		t.Error("edits did not queue re-indexing")
	}

	code, body = f.call(t, "bob", http.MethodGet, path+"/versions", nil)
	want(t, "list versions", code, body, 200)
	var vs []struct {
		Version  int                        `json:"version"`
		Text     string                     `json:"text"`
		EditedBy *struct{ ID, Name string } `json:"edited_by"`
	}
	dataOf(t, body, &vs)
	if len(vs) != 2 || vs[0].Version != 2 || vs[0].Text != "second draft" || vs[1].Version != 1 || vs[1].Text != "first draft" {
		t.Fatalf("versions: %+v", vs)
	}
	if vs[0].EditedBy == nil || vs[0].EditedBy.ID != f.users["bob"].String() {
		t.Errorf("version 2 edited_by: %+v", vs[0].EditedBy)
	}

	code, body = f.call(t, "alice", http.MethodPost, path+"/versions/1/restore", nil)
	want(t, "restore v1", code, body, 200)
	var cur string
	_ = f.pool.QueryRow(orgScope(f.org), `SELECT extracted_text FROM evidence WHERE doc_id = $1 ORDER BY created_at DESC, id DESC LIMIT 1`, note).Scan(&cur)
	if cur != "first draft" {
		t.Errorf("current text after restore = %q", cur)
	}
	if f.count(t, `SELECT count(*) FROM document_versions WHERE doc_id = $1 AND version = 3 AND text = 'third draft'`, note) != 1 {
		t.Error("restoring did not keep the replaced text as version 3")
	}
	if jobs() <= queuedAfterEdits-1 || jobs() == 0 {
		t.Error("restore did not queue re-indexing")
	}

	code, body = f.call(t, "alice", http.MethodPost, path+"/versions/99/restore", nil)
	want(t, "restore missing version", code, body, 404)
	code, body = f.call(t, "alice", http.MethodPost, path+"/versions/x/restore", nil)
	want(t, "restore bad version", code, body, 400)
	code, body = f.call(t, "viewer", http.MethodPost, path+"/versions/1/restore", nil)
	want(t, "viewer restores", code, body, 403)
	pdf := f.newDoc(t, docOpt{creator: "alice", path: "2026/10/report.pdf"})
	code, body = f.call(t, "alice", http.MethodPost, "/documents/"+pdf.String()+"/versions/1/restore", nil)
	want(t, "restore on a non-note", code, body, 403)
}

// The note editor and the pipeline use the same evidence row (the newest):
// an edit lands where re-indexing reads.
func TestNoteEditor_WritesTheRowThePipelineIndexes(t *testing.T) {
	f := seedLifecycle(t)
	note := f.newDoc(t, docOpt{creator: "alice", path: "n.md", text: "OLD ROW"})
	newer := uuid.New()
	mustExec(t, orgScope(f.org), f.pool, `INSERT INTO evidence (id, doc_id, extracted_text, confidence_score, created_at) VALUES ($1, $2, 'NEW ROW', 1, now() + interval '1 second')`, newer, note)

	code, body := f.call(t, "alice", http.MethodGet, "/documents/"+note.String()+"/content", nil)
	want(t, "load", code, body, 200)
	if !strings.Contains(body, "NEW ROW") {
		t.Errorf("editor loads the wrong row: %s", body)
	}
	code, body = f.call(t, "alice", http.MethodPatch, "/documents/"+note.String()+"/content", map[string]any{"plain_text": "EDITED"})
	want(t, "save", code, body, 200)
	evs, err := postgres.NewEvidenceRepository(f.client).ListByDocument(orgScope(f.org), note.String())
	if err != nil {
		t.Fatal(err)
	}
	if evs[0].ExtractedText != "EDITED" { // the pipeline reads evs[0]
		t.Errorf("pipeline row = %q, want the edit", evs[0].ExtractedText)
	}
	if evs[1].ExtractedText != "OLD ROW" {
		t.Errorf("older row changed: %q", evs[1].ExtractedText)
	}
}

// TestCreatedBy_UploadAndCapturePaths: every HTTP create path records the
// creator, the source type and the original file metadata.
func TestCreatedBy_UploadAndCapturePaths(t *testing.T) {
	f := seedLifecycle(t)
	multipartBody := func(fields map[string]string, fileField, name, content string) (io.Reader, string) {
		var buf bytes.Buffer
		mw := multipart.NewWriter(&buf)
		for k, v := range fields {
			_ = mw.WriteField(k, v)
		}
		fw, _ := mw.CreateFormFile(fileField, name)
		_, _ = fw.Write([]byte(content))
		_ = mw.Close()
		return &buf, mw.FormDataContentType()
	}
	type row struct {
		createdBy                  *string
		visibility                 string
		sourceType, filename, mime *string
		size                       *int64
	}
	load := func(id string) row {
		var r row
		err := f.pool.QueryRow(orgScope(f.org), `SELECT created_by::text, visibility, source_type, original_filename, mime_type, size_bytes FROM documents WHERE id = $1`, id).
			Scan(&r.createdBy, &r.visibility, &r.sourceType, &r.filename, &r.mime, &r.size)
		if err != nil {
			t.Fatalf("load %s: %v", id, err)
		}
		return r
	}
	uniq := func() string { return uuid.NewString() }

	cases := []struct {
		name, who, wantSource, wantVis string
		wantFile                       bool
		do                             func() string
	}{
		{"upload", "alice", "upload", "workspace", true, func() string {
			content := "# Uploaded\n\n" + uniq()
			body, ct := multipartBody(nil, "file", "Plan ✓.md", content)
			code, resp := f.request(t, "alice", http.MethodPost, "/documents/upload", body, ct)
			want(t, "upload", code, resp, 201)
			var out struct{ ID string }
			dataOrRaw(t, resp, &out)
			return out.ID
		}},
		{"upload as a private note", "bob", "note", "private", true, func() string {
			body, ct := multipartBody(map[string]string{"visibility": "private", "source_type": "note"}, "file", "note.md", "# Note\n\n"+uniq())
			code, resp := f.request(t, "bob", http.MethodPost, "/documents/upload", body, ct)
			want(t, "upload note", code, resp, 201)
			var out struct{ ID string }
			dataOrRaw(t, resp, &out)
			return out.ID
		}},
		{"upload as a voice transcript", "alice", "voice", "workspace", true, func() string {
			body, ct := multipartBody(map[string]string{"source_type": "voice"}, "file", "voice.md", "transcript "+uniq())
			code, resp := f.request(t, "alice", http.MethodPost, "/documents/upload", body, ct)
			want(t, "upload voice", code, resp, 201)
			var out struct{ ID string }
			dataOrRaw(t, resp, &out)
			return out.ID
		}},
		{"bulk upload (import)", "bob", "import", "workspace", true, func() string {
			body, ct := multipartBody(nil, "files", "vault-note.md", "# Vault\n\n"+uniq())
			code, resp := f.request(t, "bob", http.MethodPost, "/documents/upload/bulk", body, ct)
			want(t, "bulk upload", code, resp, 202)
			return f.lastDocBy(t, "bob")
		}},
		{"bulk link capture", "alice", "link", "private", false, func() string {
			code, resp := f.call(t, "alice", http.MethodPost, "/documents/capture/bulk", map[string]any{
				"urls": []string{"https://93.184.216.34/" + uniq()}, "visibility": "private"})
			want(t, "bulk capture", code, resp, 202)
			return f.lastDocBy(t, "alice")
		}},
	}
	for _, c := range cases {
		id := c.do()
		if id == "" {
			t.Errorf("%s: no document id", c.name)
			continue
		}
		r := load(id)
		if r.createdBy == nil || *r.createdBy != f.users[c.who].String() {
			t.Errorf("%s: created_by = %v, want %s", c.name, r.createdBy, c.who)
		}
		if r.sourceType == nil || *r.sourceType != c.wantSource {
			t.Errorf("%s: source_type = %v, want %s", c.name, r.sourceType, c.wantSource)
		}
		if r.visibility != c.wantVis {
			t.Errorf("%s: visibility = %q, want %q", c.name, r.visibility, c.wantVis)
		}
		if c.wantFile && (r.filename == nil || r.mime == nil || r.size == nil || *r.size <= 0) {
			t.Errorf("%s: file metadata missing: %+v", c.name, r)
		}
	}
	if r := load(cases[0].do()); r.filename == nil || *r.filename != "Plan ✓.md" || r.mime == nil || !strings.HasPrefix(*r.mime, "text/") {
		t.Errorf("upload metadata: filename=%q mime=%q", deref(r.filename), deref(r.mime))
	}

	// Dedupe never points another user at someone's private item.
	same := "# Secret plan\n\n" + uniq()
	body0, ct0 := multipartBody(map[string]string{"visibility": "private"}, "file", "secret.md", same)
	code0, resp0 := f.request(t, "alice", http.MethodPost, "/documents/upload", body0, ct0)
	want(t, "alice uploads privately", code0, resp0, 201)
	var first struct {
		ID        string
		Duplicate bool
	}
	dataOrRaw(t, resp0, &first)
	body0, ct0 = multipartBody(nil, "file", "secret.md", same)
	code0, resp0 = f.request(t, "bob", http.MethodPost, "/documents/upload", body0, ct0)
	want(t, "bob uploads the same bytes", code0, resp0, 201)
	var second struct {
		ID        string
		Duplicate bool
	}
	dataOrRaw(t, resp0, &second)
	if second.Duplicate || second.ID == first.ID || second.ID == "" {
		t.Errorf("bob was pointed at alice's private item: %+v vs %+v", second, first)
	}

	// Invalid values are refused before anything is stored.
	body, ct := multipartBody(map[string]string{"visibility": "secret"}, "file", "x.md", "x "+uniq())
	code, resp := f.request(t, "alice", http.MethodPost, "/documents/upload", body, ct)
	want(t, "bad visibility", code, resp, 400)
	body, ct = multipartBody(map[string]string{"source_type": "connector"}, "file", "x.md", "x "+uniq())
	code, resp = f.request(t, "alice", http.MethodPost, "/documents/upload", body, ct)
	want(t, "client claims connector", code, resp, 400)
}

// lastDocBy is the newest document created by who.
func (f *lcFixture) lastDocBy(t *testing.T, who string) string {
	t.Helper()
	var id string
	_ = f.pool.QueryRow(orgScope(f.org), `SELECT id::text FROM documents WHERE org_id = $1 AND created_by = $2 ORDER BY created_at DESC LIMIT 1`, f.org, f.users[who]).Scan(&id)
	return id
}

// dataOrRaw decodes the response envelope's data (or the raw body).
func dataOrRaw(t *testing.T, body string, out any) {
	t.Helper()
	var env struct {
		Data json.RawMessage `json:"data"`
	}
	if json.Unmarshal([]byte(body), &env) == nil && len(env.Data) > 0 {
		_ = json.Unmarshal(env.Data, out)
		return
	}
	_ = json.Unmarshal([]byte(body), out)
}

func deref(s *string) string {
	if s == nil {
		return "<nil>"
	}
	return *s
}

// TestCreatedBy_NonSessionPaths: the browser extension (token identity),
// meetings (a person or a Zoom webhook), WhatsApp (the linked user) and
// imports record who added the item — through the real ingestion pipeline.
func TestCreatedBy_NonSessionPaths(t *testing.T) {
	f := seedLifecycle(t)
	ctx := postgres.WithOrgID(context.Background(), f.org)
	ingestion := newIngestionForTest(t, f.pool)
	sink := services.NewConnectorContentSink(ingestion)
	alice, bob := f.users["alice"], f.users["bob"]
	asUser := func(u uuid.UUID) context.Context {
		return types.ToContext(postgres.WithOrgID(ctx, f.org), &types.RequestContext{Identity: &types.Identity{UserID: u, OrganizationID: f.org}})
	}
	check := func(name, id string, who *uuid.UUID, source string) {
		t.Helper()
		var createdBy *string
		var st *string
		if err := f.pool.QueryRow(ctx, `SELECT created_by::text, source_type FROM documents WHERE id = $1`, id).Scan(&createdBy, &st); err != nil {
			t.Errorf("%s: load %q: %v", name, id, err)
			return
		}
		switch {
		case who == nil && createdBy != nil:
			t.Errorf("%s: created_by = %s, want none", name, *createdBy)
		case who != nil && (createdBy == nil || *createdBy != who.String()):
			t.Errorf("%s: created_by = %v, want %s", name, createdBy, who)
		}
		if st == nil || *st != source {
			t.Errorf("%s: source_type = %v, want %s", name, st, source)
		}
	}

	t.Run("browser extension snippet", func(t *testing.T) {
		h := dochttp.NewBrowsingHandler(featureflags.NewService(nil), nil, nil, nil)
		h.SetIngestionService(ingestion)
		srv := dochttp.RequireExtensionToken(fixedTokenVerifier{dochttp.BrowsingIdentity{OrgID: f.org.String(), UserID: bob.String()}})(http.HandlerFunc(h.Capture))
		req := httptest.NewRequest(http.MethodPost, "/api/v1/browsing/capture", strings.NewReader(`{"snippet":"Quote `+uuid.NewString()+`","title":"Snip"}`))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Authorization", "Bearer sirmx_mcp_test")
		rec := httptest.NewRecorder()
		srv.ServeHTTP(rec, req)
		if rec.Code >= 300 {
			t.Fatalf("snippet capture: %d %s", rec.Code, rec.Body.String())
		}
		var out struct {
			DocumentID string `json:"document_id"`
		}
		dataOrRaw(t, rec.Body.String(), &out)
		check("extension snippet", out.DocumentID, &bob, "note")
	})

	t.Run("meetings", func(t *testing.T) {
		svc := meetings.NewService(f.client, &fakeProvider{json: `{"summary":"s","decisions":[],"action_items":[]}`}, sink)
		m, err := svc.CreateFromTranscript(asUser(alice), f.org, alice, "Standup "+uuid.NewString()[:8], "Alice: shipped "+uuid.NewString())
		if err != nil {
			t.Fatal(err)
		}
		check("meeting by a person", f.meetingDoc(t, m.ID), &alice, "meeting")
		z, err := svc.CreateFromTranscript(postgres.WithOrgID(ctx, f.org), f.org, uuid.Nil, "Zoom "+uuid.NewString()[:8], "Zoom: recorded "+uuid.NewString())
		if err != nil {
			t.Fatal(err)
		}
		check("meeting from a Zoom webhook", f.meetingDoc(t, z.ID), nil, "meeting")
	})

	t.Run("whatsapp", func(t *testing.T) {
		svc := whatsapp.NewService(f.client, nil, sink, postgres.NewDocumentRepository(f.client))
		phone := "1555" + strings.ReplaceAll(uuid.NewString()[:7], "-", "1")
		t.Cleanup(func() {
			_, _ = f.pool.Exec(orgScope(f.org), `DELETE FROM whatsapp_links WHERE org_id = $1`, f.org)
		})
		code, _, err := svc.RequestLink(ctx, f.org, bob, phone)
		if err != nil {
			t.Fatal(err)
		}
		svc.HandleInbound(ctx, whatsapp.InboundMessage{From: phone, Type: "text", Text: code})
		svc.HandleInbound(postgres.WithOrgID(ctx, f.org), whatsapp.InboundMessage{From: phone, Type: "text", Text: "remember the vet " + uuid.NewString()})
		check("whatsapp note", f.lastDocBy(t, "bob"), &bob, "note")
	})

	t.Run("import", func(t *testing.T) {
		port := portability.NewService(f.client, postgres.NewDocumentRepository(f.client), postgres.NewEvidenceRepository(f.client),
			postgres.NewAIEntityRepository(f.client), postgres.NewAIRelationshipRepository(f.client), postgres.NewAIAnalysisResultRepository(f.client), sink)
		title := "Imported " + uuid.NewString()[:8]
		if _, err := port.Import(asUser(alice), f.org.String(), &portability.Bundle{Documents: []portability.BundleDocument{{Title: title, Content: "imported body " + uuid.NewString()}}}); err != nil {
			t.Fatal(err)
		}
		var id string
		_ = f.pool.QueryRow(ctx, `SELECT id::text FROM documents WHERE org_id = $1 AND title = $2`, f.org, title).Scan(&id)
		check("import", id, &alice, "import")
	})

	t.Run("connector sync", func(t *testing.T) {
		// What the sync engine pins (engine_attribution_test covers the engine).
		cctx := docattr.WithSourceType(docattr.WithCreator(asUser(bob), alice.String()), docattr.SourceConnector)
		id, err := sink.IngestTextWithID(cctx, f.org.String(), "github", "readme-"+uuid.NewString()[:8]+".md", "# Readme "+uuid.NewString())
		if err != nil {
			t.Fatal(err)
		}
		check("connector item", id, &alice, "connector")
		id, err = sink.IngestTextWithID(docattr.WithCreator(ctx, ""), f.org.String(), "slack", "msg-"+uuid.NewString()[:8]+".md", "message "+uuid.NewString())
		if err != nil {
			t.Fatal(err)
		}
		check("connector item with no known creator", id, nil, "connector")
	})
}

// meetingDoc is the transcript document a meeting ingested.
func (f *lcFixture) meetingDoc(t *testing.T, meetingID string) string {
	t.Helper()
	var title string
	_ = f.pool.QueryRow(orgScope(f.org), `SELECT title FROM meetings WHERE id = $1`, meetingID).Scan(&title)
	var id string
	_ = f.pool.QueryRow(orgScope(f.org), `SELECT id::text FROM documents WHERE org_id = $1 AND title = $2 ORDER BY created_at DESC LIMIT 1`, f.org, title).Scan(&id)
	return id
}
