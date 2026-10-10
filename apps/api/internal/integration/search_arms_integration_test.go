package integration

import (
	"context"
	"strings"
	"testing"
	"time"

	appSearch "company-brain/api/internal/application/search"
	"company-brain/api/internal/domain/repositories"
	domainSearch "company-brain/api/internal/domain/search"
	"company-brain/api/internal/governance/access"
	"company-brain/api/internal/infrastructure/database/postgres"
	infraSearch "company-brain/api/internal/infrastructure/search"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Phase 8A/8B: the per-arm contract of the retrieval pipeline.
//
// Each seeded document carries one distinguishing property (a dense term, an
// identifier, no chunk row, a source type, a tag, a space, a date), so a
// subtest can assert an exact set rather than "something came back". The
// property is deliberately invisible to the other arms, which is what makes
// these tests per-arm.
type searchArmsFixture struct {
	pool   *pgxpool.Pool
	client *postgres.Client
	org    uuid.UUID
	user   uuid.UUID
	other  uuid.UUID // a member who owns nothing here
	space  uuid.UUID

	docDense     uuid.UUID // "zebra" eight times: the best full-text rank
	docSparse    uuid.UUID // "zebra" once in a long body: a worse rank
	docIdent     uuid.UUID // carries INC-4471: only the trigram fallback finds "4471"
	docPrefix    uuid.UUID // carries zebra-1234: only the fallback finds "zebra-12"
	docUnchunked uuid.UUID // no chunk row: only the evidence half of the union sees it
	docPrivate   uuid.UUID // visibility=private, owned by `user`
	docAged      uuid.UUID // source_updated_at 400 days ago

	// ev is the evidence row behind each document, so the graph arm's stub can
	// hand back triples that resolve to them.
	ev map[uuid.UUID]uuid.UUID
}

// armBody marks every document with the same token so one query reaches all
// seven; the per-document properties ride alongside it.
const armBody = "quokka "

type armDocOpts struct {
	sourceType     string
	sourceProvider any
	mimeType       string
	tags           []string
	visibility     string
	spaceID        any
	sourceUpdated  any
	chunked        bool
}

func seedSearchArms(t *testing.T) *searchArmsFixture {
	t.Helper()
	pool := testPool(t)
	org := seedOrg(t, pool, "Search Arms Org")
	f := &searchArmsFixture{
		pool: pool, client: &postgres.Client{Pool: pool}, org: org,
		user: uuid.New(), other: uuid.New(), space: uuid.New(),
		docDense: uuid.New(), docSparse: uuid.New(), docIdent: uuid.New(),
		docPrefix: uuid.New(), docUnchunked: uuid.New(), docPrivate: uuid.New(), docAged: uuid.New(),
		ev: map[uuid.UUID]uuid.UUID{},
	}
	ctx := context.Background()
	t.Cleanup(func() {
		_, _ = pool.Exec(ctx, `DELETE FROM users WHERE id = ANY($1)`, []uuid.UUID{f.user, f.other})
	})

	mustExec(t, context.Background(), pool, `INSERT INTO users (id, email, name, status) VALUES ($1,$2,'U','active'),($3,$4,'V','active')`,
		f.user, "arms-"+f.user.String()[:8]+"@example.com", f.other, "arms-"+f.other.String()[:8]+"@example.com")
	mustExec(t, context.Background(), pool, `INSERT INTO organization_members (org_id, user_id, role) VALUES ($1,$2,'member'),($1,$3,'member')`, org, f.user, f.other)
	mustExec(t, orgScope(org), pool, `INSERT INTO knowledge_spaces (id, org_id, slug, name, visibility, created_by) VALUES ($1,$2,'arms','Arms','open',$3)`, f.space, org, f.user)

	recent := time.Now().Add(-10 * 24 * time.Hour)
	aged := time.Now().Add(-400 * 24 * time.Hour)

	f.addDoc(t, f.docDense, "Dense Report", armBody+strings.Repeat("zebra ", 8), armDocOpts{
		sourceType: "upload", sourceProvider: "googledrive", mimeType: "application/pdf",
		tags: []string{"finance", "board"}, visibility: "workspace", sourceUpdated: recent, chunked: true,
	})
	// The filler carries no digits and no marker of its own, so the only term
	// distinguishing this document is the single "zebra".
	f.addDoc(t, f.docSparse, "Sparse Report", armBody+"zebra "+strings.Repeat(
		"the quarterly programme continues with steady progress across every workstream and each review meeting confirms the same outlook ", 8), armDocOpts{
		sourceType: "note", mimeType: "text/markdown",
		tags: []string{"ops"}, visibility: "workspace", sourceUpdated: recent, chunked: true,
	})
	f.addDoc(t, f.docIdent, "Ticket Trace", armBody+"release blocked. see INC-4471 for the trace.", armDocOpts{
		sourceType: "upload", mimeType: "application/pdf",
		tags: []string{"finance"}, visibility: "workspace", sourceUpdated: recent, chunked: true,
	})
	f.addDoc(t, f.docPrefix, "Prefix Ticket", armBody+"ticket zebra-1234 blocks the release", armDocOpts{
		sourceType: "link", mimeType: "text/html",
		tags: []string{}, visibility: "workspace", spaceID: f.space, sourceUpdated: recent, chunked: true,
	})
	f.addDoc(t, f.docUnchunked, "Unchunked Note", armBody+"zebra in a document that was never indexed", armDocOpts{
		sourceType: "note", mimeType: "text/markdown",
		tags: []string{}, visibility: "workspace", sourceUpdated: recent, chunked: false,
	})
	f.addDoc(t, f.docPrivate, "Private Note", armBody+"zebra for my eyes only", armDocOpts{
		sourceType: "note", mimeType: "text/markdown",
		tags: []string{}, visibility: "private", sourceUpdated: recent, chunked: true,
	})
	f.addDoc(t, f.docAged, "Old Report", armBody+"zebra from last year", armDocOpts{
		sourceType: "upload", mimeType: "application/pdf",
		tags: []string{}, visibility: "workspace", sourceUpdated: aged, chunked: true,
	})
	return f
}

func (f *searchArmsFixture) addDoc(t *testing.T, id uuid.UUID, title, body string, o armDocOpts) {
	t.Helper()
	mustExec(t, orgScope(f.org), f.pool, `
		INSERT INTO documents (id, org_id, title, content_hash, storage_path, status, sensitivity, created_by,
		                       visibility, source_type, source_provider, mime_type, tags, space_id, source_updated_at)
		VALUES ($1,$2,$3,$4,'','completed','internal',$5,$6,$7,$8,$9,$10,$11,$12)`,
		id, f.org, title, id.String(), f.user, o.visibility, o.sourceType, o.sourceProvider, o.mimeType, o.tags, o.spaceID, o.sourceUpdated)

	ev := uuid.New()
	f.ev[id] = ev
	mustExec(t, orgScope(f.org), f.pool, `INSERT INTO evidence (id, doc_id, extracted_text, confidence_score, metadata) VALUES ($1,$2,$3,0.9,'{"topic":"quokka"}'::jsonb)`, ev, id, body)
	if o.chunked {
		mustExec(t, context.Background(), f.pool, `INSERT INTO evidence_chunk_embeddings (evidence_id, chunk_index, chunk_text, embedding_vec, model_name)
			VALUES ($1,0,$2,array_fill(0.5::real, ARRAY[1024])::vector,'stub')`, ev, body)
	} else {
		// The premise of the un-chunked test: no chunk row exists for this
		// evidence, so anything that finds it went through the evidence arm.
		var chunks int
		if err := f.pool.QueryRow(context.Background(),
			`SELECT count(*) FROM evidence_chunk_embeddings WHERE evidence_id = $1`, ev).Scan(&chunks); err != nil || chunks != 0 {
			t.Fatalf("un-chunked fixture has %d chunk rows (err=%v)", chunks, err)
		}
	}
}

func (f *searchArmsFixture) caller() access.Caller {
	return access.Caller{
		OrgID:   f.org.String(),
		UserID:  f.user.String(),
		RoleIDs: access.RoleStrings(access.MembershipRoleIDs("member", false)),
	}
}

func (f *searchArmsFixture) query(q string, filters *domainSearch.Filters) *domainSearch.StructuredQuery {
	c := f.caller()
	return &domainSearch.StructuredQuery{
		OriginalQuery: q,
		OrgID:         f.org.String(),
		UserID:        c.UserID,
		RoleIDs:       c.RoleIDs,
		Filters:       filters,
		// Non-empty so the metadata arm runs; "quokka" is on every seeded row.
		Metadata: map[string]string{"topic": "quokka"},
		// Non-empty so the graph arm runs; the stub returns a triple per
		// seeded document regardless of the entity, and the other arms ignore it.
		Entities: []string{"quokka"},
		Limit:    25,
	}
}

// armsGraphStub answers the graph arm with one triple per seeded document,
// each supported by that document's evidence — the shape the real repository
// returns, minus Neo4j.
type armsGraphStub struct {
	repositories.KnowledgeGraphRepository
	f *searchArmsFixture
}

func (g armsGraphStub) Query(context.Context, string, map[string]interface{}) ([]map[string]interface{}, error) {
	recs := make([]map[string]interface{}, 0, len(g.f.ev))
	for _, doc := range g.f.allDocs() {
		recs = append(recs, map[string]interface{}{
			"src": "Quokka", "rel": "MENTIONS", "dest": "Release", "conf": 0.9,
			"evidence_ids": []interface{}{g.f.ev[doc].String()},
		})
	}
	return recs, nil
}

func (f *searchArmsFixture) allDocs() []uuid.UUID {
	return []uuid.UUID{f.docDense, f.docSparse, f.docIdent, f.docPrefix, f.docUnchunked, f.docPrivate, f.docAged}
}

func (f *searchArmsFixture) keyword(t *testing.T) *appSearch.KeywordRetriever {
	t.Helper()
	return appSearch.NewKeywordRetriever(f.client)
}

func assertDocs(t *testing.T, what string, got map[string]bool, want []uuid.UUID) {
	t.Helper()
	for _, id := range want {
		if !got[id.String()] {
			t.Errorf("%s: missing document %s", what, id)
		}
	}
	if len(got) != len(want) {
		var extra []string
		for id := range got {
			found := false
			for _, w := range want {
				if w.String() == id {
					found = true
					break
				}
			}
			if !found {
				extra = append(extra, id)
			}
		}
		t.Errorf("%s: got %d documents, want %d (unexpected: %v)", what, len(got), len(want), extra)
	}
}

// TestKeywordArm_RanksByFullTextRank pins the ordering the old arm could not
// express: it scored every ILIKE hit 0.80, so a document mentioning a term once
// in passing ranked level with one about it.
func TestKeywordArm_RanksByFullTextRank(t *testing.T) {
	f := seedSearchArms(t)
	k, err := f.keyword(t).Retrieve(orgScope(f.org), f.query("zebra", nil))
	if err != nil {
		t.Fatalf("keyword retrieve: %v", err)
	}
	scores := map[string]float64{}
	for _, c := range k {
		if s, ok := scores[c.DocumentID]; !ok || c.KeywordScore > s {
			scores[c.DocumentID] = c.KeywordScore
		}
	}
	dense, sparse := scores[f.docDense.String()], scores[f.docSparse.String()]
	if dense <= 0 || sparse <= 0 {
		t.Fatalf("both documents should match 'zebra': dense=%v sparse=%v", dense, sparse)
	}
	if dense <= sparse {
		t.Errorf("cover density ignored: dense=%v sparse=%v", dense, sparse)
	}
	// Flag 32 normalises to rank/(rank+1), the same 0..1 range as the semantic
	// arm's cosine similarity — a lexical hit must not outrank a vector hit by
	// having a larger scale.
	if dense >= 1 || sparse >= 1 {
		t.Errorf("full-text score is not normalised: dense=%v sparse=%v", dense, sparse)
	}
}

// TestKeywordArm_IdentifierFallback covers what full-text search structurally
// cannot: a partial identifier and a prefix. Both assertions first prove the
// premise in SQL, so if Postgres ever changes how it tokenises `INC-4471` this
// test tells us the fallback became unnecessary rather than silently passing.
func TestKeywordArm_IdentifierFallback(t *testing.T) {
	f := seedSearchArms(t)
	ctx := orgScope(f.org)
	k := f.keyword(t)

	fullTextSees := func(doc uuid.UUID, q string) int {
		t.Helper()
		var n int
		if err := f.pool.QueryRow(ctx, `
			SELECT count(*) FROM evidence_chunk_embeddings ce
			JOIN evidence e ON ce.evidence_id = e.id
			WHERE e.doc_id = $1 AND ce.chunk_tsv @@ websearch_to_tsquery('simple', $2)`, doc, q).Scan(&n); err != nil {
			t.Fatalf("premise probe: %v", err)
		}
		return n
	}

	t.Run("partial identifier", func(t *testing.T) {
		if n := fullTextSees(f.docIdent, "4471"); n != 0 {
			t.Fatalf("premise broken: full-text matched the partial identifier in %d rows", n)
		}
		got, err := k.Retrieve(ctx, f.query("4471", nil))
		if err != nil {
			t.Fatalf("keyword retrieve: %v", err)
		}
		set := docSet(got)
		if !set[f.docIdent.String()] {
			t.Fatal("trigram fallback did not find the document carrying INC-4471")
		}
		for _, c := range got {
			if c.DocumentID == f.docIdent.String() && c.KeywordScore <= 0 {
				t.Errorf("fallback hit scored %v; the score filter would drop it", c.KeywordScore)
			}
		}
	})

	t.Run("prefix", func(t *testing.T) {
		if n := fullTextSees(f.docPrefix, "zebra-12"); n != 0 {
			t.Fatalf("premise broken: full-text matched the prefix in %d rows", n)
		}
		got, err := k.Retrieve(ctx, f.query("zebra-12", nil))
		if err != nil {
			t.Fatalf("keyword retrieve: %v", err)
		}
		if !docSet(got)[f.docPrefix.String()] {
			t.Fatal("trigram fallback did not find the document carrying zebra-1234")
		}
	})

	t.Run("whole identifier still ranks through full-text", func(t *testing.T) {
		got, err := k.Retrieve(ctx, f.query("INC-4471", nil))
		if err != nil {
			t.Fatalf("keyword retrieve: %v", err)
		}
		if !docSet(got)[f.docIdent.String()] {
			t.Fatal("full-text form of the identifier did not match")
		}
	})

	t.Run("prose pays nothing for the fallback", func(t *testing.T) {
		// No token carries a digit, so no ILIKE probe is generated and the
		// ranking is pure ts_rank_cd — the fallback must not inflate it.
		got, err := k.Retrieve(ctx, f.query("quokka", nil))
		if err != nil {
			t.Fatalf("keyword retrieve: %v", err)
		}
		for _, c := range got {
			if c.KeywordScore >= 0.5 {
				t.Errorf("prose query scored %v on document %s — the identifier floor leaked", c.KeywordScore, c.DocumentID)
			}
		}
	})
}

// TestKeywordArm_UnchunkedEvidenceStaysSearchable covers the half of the union
// that has no vector index behind it: chunk rows are written only when an
// embedding was produced, so a document ingested without one would otherwise
// be invisible to the arm that is supposed to work without the AI stack.
func TestKeywordArm_UnchunkedEvidenceStaysSearchable(t *testing.T) {
	f := seedSearchArms(t)
	k, err := f.keyword(t).Retrieve(orgScope(f.org), f.query("indexed", nil))
	if err != nil {
		t.Fatalf("keyword retrieve: %v", err)
	}
	if !docSet(k)[f.docUnchunked.String()] {
		t.Fatal("document with no chunk row was not found by the evidence arm")
	}
}

// TestArms_FiltersApplyInsideTheArm is the 8B contract: a filter is applied in
// the arm's own SQL, before its LIMIT. Each case first asserts the unfiltered
// control set — that is the mutation check, because an arm that ignored the
// filter would return the control set and fail the second assertion.
func TestArms_FiltersApplyInsideTheArm(t *testing.T) {
	f := seedSearchArms(t)
	ctx := orgScope(f.org)
	cutoff := time.Now().Add(-30 * 24 * time.Hour)

	arms := []struct {
		name string
		run  func(*testing.T, *domainSearch.Filters) map[string]bool
		// The semantic arm can only see a document that was embedded, so the
		// un-chunked fixture is expected to be missing from its results — the
		// expectation subtracts it rather than the arm being excused wholesale.
		seesUnchunked bool
	}{
		{"keyword", func(t *testing.T, flt *domainSearch.Filters) map[string]bool {
			c, err := f.keyword(t).Retrieve(ctx, f.query("quokka", flt))
			if err != nil {
				t.Fatalf("keyword retrieve: %v", err)
			}
			return docSet(c)
		}, true},
		{"semantic", func(t *testing.T, flt *domainSearch.Filters) map[string]bool {
			arm := appSearch.NewSemanticRetriever(stubEmbedder{}, infraSearch.NewPostgresSimilarityProvider(f.client))
			c, err := arm.Retrieve(ctx, f.query("quokka", flt))
			if err != nil {
				t.Fatalf("semantic retrieve: %v", err)
			}
			return docSet(c)
		}, false},
		{"metadata", func(t *testing.T, flt *domainSearch.Filters) map[string]bool {
			c, err := appSearch.NewMetadataRetriever(f.client).Retrieve(ctx, f.query("quokka", flt))
			if err != nil {
				t.Fatalf("metadata retrieve: %v", err)
			}
			return docSet(c)
		}, true},
		// The graph arm has no attributes of its own to filter on — a triple is
		// an entity name and an evidence id — so its filters are evaluated where
		// the evidence resolves to a document.
		{"graph", func(t *testing.T, flt *domainSearch.Filters) map[string]bool {
			arm := appSearch.NewGraphRetriever(armsGraphStub{f: f}, access.NewChecker(f.pool))
			c, err := arm.Retrieve(ctx, f.query("quokka", flt))
			if err != nil {
				t.Fatalf("graph retrieve: %v", err)
			}
			return docSet(c)
		}, true},
	}

	cases := []struct {
		name   string
		filter *domainSearch.Filters
		want   []uuid.UUID
	}{
		{"source type", &domainSearch.Filters{SourceTypes: []string{"note"}}, []uuid.UUID{f.docSparse, f.docUnchunked, f.docPrivate}},
		{"source provider", &domainSearch.Filters{SourceProviders: []string{"googledrive"}}, []uuid.UUID{f.docDense}},
		{"mime type", &domainSearch.Filters{MimeTypes: []string{"application/pdf"}}, []uuid.UUID{f.docDense, f.docIdent, f.docAged}},
		// Two tags means both tags, not either: `&&` would widen the filter.
		{"tags are a conjunction", &domainSearch.Filters{Tags: []string{"finance", "board"}}, []uuid.UUID{f.docDense}},
		{"visibility", &domainSearch.Filters{Visibility: []string{"private"}}, []uuid.UUID{f.docPrivate}},
		{"space", &domainSearch.Filters{SpaceIDs: []string{f.space.String()}}, []uuid.UUID{f.docPrefix}},
		{"owner with nothing", &domainSearch.Filters{OwnerIDs: []string{f.other.String()}}, nil},
		{"owner", &domainSearch.Filters{OwnerIDs: []string{f.user.String()}}, f.allDocs()},
		{"date from", &domainSearch.Filters{DateFrom: &cutoff}, []uuid.UUID{f.docDense, f.docSparse, f.docIdent, f.docPrefix, f.docUnchunked, f.docPrivate}},
		{"date to", &domainSearch.Filters{DateTo: &cutoff}, []uuid.UUID{f.docAged}},
	}

	for _, arm := range arms {
		t.Run(arm.name, func(t *testing.T) {
			expected := func(want []uuid.UUID) []uuid.UUID {
				if arm.seesUnchunked {
					return want
				}
				out := make([]uuid.UUID, 0, len(want))
				for _, id := range want {
					if id != f.docUnchunked {
						out = append(out, id)
					}
				}
				return out
			}

			assertDocs(t, arm.name+" unfiltered", arm.run(t, nil), expected(f.allDocs()))

			for _, tc := range cases {
				t.Run(tc.name, func(t *testing.T) {
					assertDocs(t, arm.name+" "+tc.name, arm.run(t, tc.filter), expected(tc.want))
				})
			}
		})
	}
}
