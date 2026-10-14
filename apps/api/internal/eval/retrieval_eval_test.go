package eval

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"testing"
	"time"

	appSearch "company-brain/api/internal/application/search"
	"company-brain/api/internal/domain/repositories"
	domainSearch "company-brain/api/internal/domain/search"
	"company-brain/api/internal/governance/access"
	"company-brain/api/internal/infrastructure/database/postgres"
	"company-brain/api/internal/infrastructure/database/postgres/postgrestest"
	infraSearch "company-brain/api/internal/infrastructure/search"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

// The retrieval-quality gate (8D). A seeded corpus and a golden set of 55
// questions run through the production pipeline — analyzer, the four arms,
// ranking — and the build fails if retrieval quality drops below the floors
// below.
//
// The floors are set just under what this corpus measures today, not at what it
// ought to measure: they exist to catch a regression (a broken arm, a filter
// applied after the LIMIT, a fusion change that hurts), and a floor that the
// current code clears by a wide margin would only be reached by chance.
//
// It runs without a network: the deterministic embedder stands in for the real
// provider, so CI needs no API key and two runs of the same commit give the
// same numbers. That also bounds what it can prove — the numbers below measure
// lexical retrieval quality, and the real-model numbers are recorded nightly
// (docs/baselines/retrieval-quality.md).

// evalNamespace fixes every seeded id: a document's UUID is a hash of its slug,
// so a failure message from one machine names the same document as a failure
// from another.
var evalNamespace = uuid.MustParse("6f1a3f7c-3d9e-4a2b-9d4e-1c2f5a6b7c8d")

// evalNow is the date the corpus is ranked as of. Freshness is measured against
// a clock, and the corpus has fixed dates, so against the wall clock the same
// commit would score differently from one week to the next.
var evalNow = time.Date(2026, 10, 9, 12, 0, 0, 0, time.UTC)

// The floors the guide sets for the deterministic run: hit@3 ≥ 80%, MRR ≥ 0.65.
const (
	hit3Floor = 0.80
	mrrFloor  = 0.65
)

type corpusDoc struct {
	Slug            string   `json:"slug"`
	Title           string   `json:"title"`
	Text            string   `json:"text"`
	SourceType      string   `json:"source_type"`
	SourceProvider  string   `json:"source_provider"`
	MimeType        string   `json:"mime_type"`
	Tags            []string `json:"tags"`
	Visibility      string   `json:"visibility"`
	Space           string   `json:"space"`
	Owner           string   `json:"owner"`
	SourceUpdatedAt string   `json:"source_updated_at"`
	Chunked         bool     `json:"chunked"`
}

type corpusFilters struct {
	Spaces          []string `json:"spaces,omitempty"`
	SourceTypes     []string `json:"source_types,omitempty"`
	SourceProviders []string `json:"source_providers,omitempty"`
	Tags            []string `json:"tags,omitempty"`
	OwnerIDs        []string `json:"owner_ids,omitempty"`
	Visibility      []string `json:"visibility,omitempty"`
	DateFrom        string   `json:"date_from,omitempty"`
	DateTo          string   `json:"date_to,omitempty"`
}

type corpusQuestion struct {
	Question string         `json:"question"`
	Expect   []string       `json:"expect"`
	Kind     string         `json:"kind"`
	Note     string         `json:"note"`
	Filters  *corpusFilters `json:"filters,omitempty"`
}

type corpusSpace struct {
	Slug string `json:"slug"`
	Name string `json:"name"`
}

func loadJSON[T any](t *testing.T, name string) []T {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("testdata", "corpus", name))
	if err != nil {
		t.Fatalf("read %s: %v", name, err)
	}
	var out []T
	if err := json.Unmarshal(raw, &out); err != nil {
		t.Fatalf("parse %s: %v", name, err)
	}
	if len(out) == 0 {
		t.Fatalf("%s is empty", name)
	}
	return out
}

// evalCorpus is the seeded world: the ids the golden set's slugs resolve to.
type evalCorpus struct {
	t      *testing.T
	pool   *pgxpool.Pool
	client *postgres.Client
	// embedder is the one that produced the seeded vectors. The query must be
	// embedded with the same provider or the cosine distances are meaningless,
	// so it is held here rather than rebuilt per call.
	embedder domainSearch.EmbeddingProvider
	org      uuid.UUID
	user     uuid.UUID
	docID    map[string]uuid.UUID // slug -> document
	evID     map[string]uuid.UUID // slug -> its evidence row
	spaceID  map[string]uuid.UUID // space slug -> space
	userID   map[string]uuid.UUID // owner slug -> user
}

// embedderFor picks the embedding provider the run uses.
//
// The default is the deterministic offline embedder, so the gate is meaningful
// in CI: no API key, no network, and the same commit always scores the same.
// The nightly job sets EVAL_EMBEDDING=glm to measure the same golden set with
// the real model; those numbers are recorded in docs/baselines/, not gated,
// because the floors here are stated for the deterministic run.
func embedderFor(t *testing.T) domainSearch.EmbeddingProvider {
	t.Helper()
	if os.Getenv("EVAL_EMBEDDING") == "glm" {
		key := os.Getenv("QWEN_API_KEY")
		if key == "" {
			t.Skip("EVAL_EMBEDDING=glm but QWEN_API_KEY is unset")
		}
		return infraSearch.NewGLMEmbeddingProvider(key, os.Getenv("QWEN_API_BASE"))
	}
	return NewDeterministicEmbedder()
}

// seedCorpus writes the corpus into the test database. It is idempotent: every
// id is derived from a slug, and the org id from the embedder's name, so
// re-seeding replaces rows rather than duplicating them and a real-model run
// never reads vectors a deterministic run wrote.
func seedCorpus(t *testing.T) *evalCorpus {
	t.Helper()
	pool := postgrestest.Pool(t)
	ctx := context.Background()

	docs := loadJSON[corpusDoc](t, "documents.json")
	spaces := loadJSON[corpusSpace](t, "spaces.json")

	embedder := embedderFor(t)
	c := &evalCorpus{
		t:    t,
		pool: pool, client: &postgres.Client{Pool: pool}, embedder: embedder,
		org:   uuid.NewSHA1(evalNamespace, []byte("org:"+embedder.Name())),
		docID: map[string]uuid.UUID{}, evID: map[string]uuid.UUID{},
		spaceID: map[string]uuid.UUID{}, userID: map[string]uuid.UUID{},
	}
	c.user = uuid.NewSHA1(evalNamespace, []byte("user:seeker"))

	_, _ = pool.Exec(ctx, `DELETE FROM organizations WHERE id = $1`, c.org)
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), `DELETE FROM organizations WHERE id = $1`, c.org)
		_, _ = pool.Exec(context.Background(), `DELETE FROM users WHERE id = $1`, c.user)
	})
	mustExec(t, pool, `INSERT INTO organizations (id, name) VALUES ($1, 'Retrieval Eval')`, c.org)
	mustExec(t, pool, `INSERT INTO users (id, email, name, status) VALUES ($1, $2, 'Seeker', 'active')`,
		c.user, "eval-seeker@example.com")
	mustExec(t, pool, `INSERT INTO organization_members (org_id, user_id, role) VALUES ($1, $2, 'member')`, c.org, c.user)

	for _, s := range spaces {
		id := uuid.NewSHA1(evalNamespace, []byte("space:"+s.Slug))
		c.spaceID[s.Slug] = id
		mustExecOrg(t, pool, c.org, `INSERT INTO knowledge_spaces (id, org_id, slug, name, visibility, created_by)
			VALUES ($1,$2,$3,$4,'open',$5)`, id, c.org, s.Slug, s.Name, c.user)
	}

	ownerSlugs := map[string]bool{}
	for _, d := range docs {
		ownerSlugs[d.Owner] = true
	}
	owners := make([]string, 0, len(ownerSlugs))
	for slug := range ownerSlugs {
		owners = append(owners, slug)
	}
	sort.Strings(owners)
	for _, slug := range owners {
		id := uuid.NewSHA1(evalNamespace, []byte("user:"+slug))
		c.userID[slug] = id
		mustExec(t, pool, `INSERT INTO users (id, email, name, status) VALUES ($1,$2,$3,'active')`,
			id, slug+"@example.com", strings.ToUpper(slug[:1])+slug[1:])
		mustExec(t, pool, `INSERT INTO organization_members (org_id, user_id, role) VALUES ($1,$2,'member')`, c.org, id)
	}
	t.Cleanup(func() {
		ids := make([]uuid.UUID, 0, len(c.userID))
		for _, id := range c.userID {
			ids = append(ids, id)
		}
		_, _ = pool.Exec(context.Background(), `DELETE FROM users WHERE id = ANY($1)`, ids)
	})

	for _, d := range docs {
		docID := uuid.NewSHA1(evalNamespace, []byte("doc:"+d.Slug))
		c.docID[d.Slug] = docID
		evID := uuid.NewSHA1(evalNamespace, []byte("evidence:"+d.Slug))
		c.evID[d.Slug] = evID

		updated, err := time.Parse("2006-01-02", d.SourceUpdatedAt)
		if err != nil {
			t.Fatalf("%s: source_updated_at %q: %v", d.Slug, d.SourceUpdatedAt, err)
		}
		var spaceID any
		if d.Space != "" {
			id, ok := c.spaceID[d.Space]
			if !ok {
				t.Fatalf("%s: unknown space %q", d.Slug, d.Space)
			}
			spaceID = id
		}
		mustExecOrg(t, pool, c.org, `
			INSERT INTO documents (id, org_id, title, content_hash, storage_path, status, sensitivity, created_by,
			                       visibility, source_type, source_provider, mime_type, tags, space_id,
			                       source_updated_at, created_at)
			VALUES ($1,$2,$3,$4,'','completed','internal',$5,$6,$7,$8,$9,$10,$11,$12,$13)`,
			docID, c.org, d.Title, d.Slug, c.userID[d.Owner], d.Visibility, d.SourceType,
			nullIfEmpty(d.SourceProvider), d.MimeType, d.Tags, spaceID, updated, updated)
		mustExecOrg(t, pool, c.org, `INSERT INTO evidence (id, doc_id, extracted_text, confidence_score, metadata)
			VALUES ($1,$2,$3,$4,'{}'::jsonb)`, evID, docID, d.Text, confidenceFor(d.Slug))
		if d.Chunked {
			vec, err := embedder.GenerateEmbedding(ctx, d.Text)
			if err != nil {
				t.Fatalf("%s: embed: %v", d.Slug, err)
			}
			mustExec(t, pool, `INSERT INTO evidence_chunk_embeddings (evidence_id, chunk_index, chunk_text, embedding_vec, model_name)
				VALUES ($1,0,$2,$3::vector,$4)`, evID, d.Text, vectorLiteral(vec), embedder.Name())
		}
	}
	return c
}

func nullIfEmpty(s string) any {
	if s == "" {
		return nil
	}
	return s
}

// confidenceFor gives a document its extraction confidence, in the range real
// extraction produces (0.60–0.95), derived from its slug so a re-seed gives the
// same number. Constant confidence across a corpus would hand the ranker a term
// that cannot discriminate while still contributing 0.15 of every candidate's
// score — a floor that exists only because the fixture made it.
func confidenceFor(slug string) float64 {
	return 0.60 + 0.35*float64(hashToken(slug)%8)/7.0
}

// vectorLiteral formats a vector for pgvector's text input.
func vectorLiteral(v []float64) string {
	var b strings.Builder
	b.WriteByte('[')
	for i, f := range v {
		if i > 0 {
			b.WriteByte(',')
		}
		b.WriteString(strconv.FormatFloat(f, 'f', -1, 64))
	}
	b.WriteByte(']')
	return b.String()
}

func mustExec(t *testing.T, pool *pgxpool.Pool, sql string, args ...any) {
	t.Helper()
	if _, err := pool.Exec(context.Background(), sql, args...); err != nil {
		t.Fatalf("exec %.60s…: %v", sql, err)
	}
}

// mustExecOrg seeds a row in a table under row-level security, naming the
// workspace it belongs to. The corpus lives in one workspace, and the policy on
// knowledge_spaces, documents and evidence (which derives its tenant from the
// document it hangs off) compares that workspace with the one the connection
// carries — which the pool takes from the context. An unscoped seed is not an
// empty-org row; it is refused.
func mustExecOrg(t *testing.T, pool *pgxpool.Pool, org uuid.UUID, sql string, args ...any) {
	t.Helper()
	if _, err := pool.Exec(postgres.WithOrgID(context.Background(), org), sql, args...); err != nil {
		t.Fatalf("exec %.60s…: %v", sql, err)
	}
}

// noGraph keeps the eval free of Neo4j: CI has no graph, and a graph arm that
// silently returned triples from an unknown graph would make the numbers
// unreproducible. The arm is still wired and still degrades on its own.
type noGraph struct {
	repositories.KnowledgeGraphRepository
}

func (noGraph) Query(context.Context, string, map[string]interface{}) ([]map[string]interface{}, error) {
	return nil, nil
}

// pipeline builds the production retrieval stack over the seeded corpus. The
// fusion is set on the retriever as well as the ranker, exactly as bootstrap
// does it: the retriever is where rank fusion is computed, and the ranker
// falls back to the weights when it is handed candidates that carry no fusion
// score.
func (c *evalCorpus) pipeline(fusion appSearch.Fusion) *appSearch.HybridRetriever {
	semantic := appSearch.NewSemanticRetriever(c.embedder, infraSearch.NewPostgresSimilarityProvider(c.client))
	graph := appSearch.NewGraphRetriever(noGraph{}, access.NewChecker(c.pool))
	h := appSearch.NewHybridRetriever(
		appSearch.NewKeywordRetriever(c.client),
		semantic,
		graph,
		appSearch.NewMetadataRetriever(c.client),
	)
	h.SetFusion(fusion)
	// A retrieval arm that errors is dropped and the query is answered from the
	// rest, which from outside looks like a quality regression. Surface it, so a
	// failing run says which arm degraded and why.
	h.SetLogger(slog.New(slog.NewTextHandler(testLogWriter{c.t}, &slog.HandlerOptions{Level: slog.LevelWarn})))
	return h
}

func (c *evalCorpus) filters(f *corpusFilters) *domainSearch.Filters {
	if f == nil {
		return nil
	}
	out := &domainSearch.Filters{
		SourceTypes:     f.SourceTypes,
		SourceProviders: f.SourceProviders,
		Tags:            f.Tags,
		Visibility:      f.Visibility,
		DateFrom:        parseDay(f.DateFrom),
		DateTo:          parseDay(f.DateTo),
	}
	for _, slug := range f.Spaces {
		out.SpaceIDs = append(out.SpaceIDs, c.spaceID[slug].String())
	}
	for _, slug := range f.OwnerIDs {
		out.OwnerIDs = append(out.OwnerIDs, c.userID[slug].String())
	}
	return out
}

// parseDay reads a filter date. A date_to covers its whole day, matching the
// API's own rule (interfaces/http.parseFilterTime), so the eval's temporal
// questions mean the same thing here as they do in production.
func parseDay(s string) *time.Time {
	if s == "" {
		return nil
	}
	d, err := time.Parse("2006-01-02", s)
	if err != nil {
		return nil
	}
	if !strings.Contains(s, ":") {
		d = d.Add(24*time.Hour - time.Nanosecond)
	}
	return &d
}

// ctx is the context the eval reads under: the corpus workspace's.
//
// It matters whenever the suite runs as a role the policies apply to. documents
// and evidence are under FORCE row-level security, so a query with nothing in
// app.current_org returns no rows whatever the corpus holds — and an empty
// candidate list looks exactly like a retrieval regression. In production the
// workspace reaches the query the same way: from the authenticated request, or
// from the worker that adopted the org of the job it picked up.
func (c *evalCorpus) ctx() context.Context {
	return postgres.WithOrgID(context.Background(), c.org)
}

// retrieve runs one question through the analyzer, the arms and ranking — the
// same three steps HTTP and MCP take.
func (c *evalCorpus) retrieve(t *testing.T, q corpusQuestion, fusion appSearch.Fusion, ranker *appSearch.RankingService) []*domainSearch.RetrievalCandidate {
	t.Helper()
	sq, err := appSearch.NewQueryAnalyzer().Analyze(c.ctx(), q.Question)
	if err != nil {
		t.Fatalf("analyze %q: %v", q.Question, err)
	}
	caller := access.Caller{
		OrgID:   c.org.String(),
		UserID:  c.user.String(),
		RoleIDs: access.RoleStrings(access.MembershipRoleIDs("member", false)),
	}
	sq.OrgID = caller.OrgID
	sq.UserID = caller.UserID
	sq.RoleIDs = caller.RoleIDs
	sq.Filters = c.filters(q.Filters)

	candidates, err := c.pipeline(fusion).Retrieve(c.ctx(), sq)
	if err != nil {
		t.Fatalf("retrieve %q: %v", q.Question, err)
	}
	ranked, err := ranker.Rank(c.ctx(), caller.OrgID, candidates)
	if err != nil {
		t.Fatalf("rank %q: %v", q.Question, err)
	}
	return ranked
}

// rankOf returns the 1-based position of the first expected document, 0 if
// none is present in the top n. Candidates are keyed by the string form of the
// document id, which is what the retrievers carry.
func rankOf(candidates []*domainSearch.RetrievalCandidate, want map[string]bool, n int) int {
	if n > len(candidates) {
		n = len(candidates)
	}
	for i := 0; i < n; i++ {
		if want[candidates[i].DocumentID] {
			return i + 1
		}
	}
	return 0
}

// retrievalScore is one run of the golden set through one fusion mode.
type retrievalScore struct {
	answerable   int
	unanswerable int
	hit1, hit3   int
	mrr          float64
	// floorClears are the unanswerable questions that came back above the
	// evidence floor, described for a failure message.
	floorClears []string
	// floorMisses counts the answerable questions the same floor would have
	// refused. Together with floorClears it is the refusal guard's whole
	// behaviour, which fusion changes as much as it changes the ordering — the
	// floor is stated in the units the fusion produced, so comparing two
	// fusions means comparing two floors.
	floorMisses int
	// misses are the answerable questions whose document did not make the top
	// three, with what did.
	misses []string
}

// bestOf is the top candidate's score, which is what the evidence-first guard
// reads.
func bestOf(candidates []*domainSearch.RetrievalCandidate) float64 {
	best := 0.0
	for _, c := range candidates {
		if c.FinalScore > best {
			best = c.FinalScore
		}
	}
	return best
}

func (s retrievalScore) hit1Rate() float64 { return float64(s.hit1) / float64(s.answerable) }
func (s retrievalScore) hit3Rate() float64 { return float64(s.hit3) / float64(s.answerable) }

// guardAccuracy is the share of the golden set the evidence-first refusal guard
// gets right at this fusion's own floor: answered when the corpus holds the
// answer, refused when it does not. It is the second half of what a fusion has
// to satisfy — a mode that ranks better but turns the guard into a mute button,
// or into one that answers everything, is not an improvement.
func (s retrievalScore) guardAccuracy() float64 {
	answeredAnswerable := s.answerable - s.floorMisses
	refusedUnanswerable := s.unanswerable - len(s.floorClears)
	return float64(answeredAnswerable+refusedUnanswerable) / float64(s.answerable+s.unanswerable)
}

// beats reports whether one run is a better fusion than another. hit@3 first —
// what a reader is shown — then MRR, which only distinguishes the ordering
// within it.
func (s retrievalScore) beats(o retrievalScore) bool {
	if s.hit3 != o.hit3 {
		return s.hit3 > o.hit3
	}
	return s.mrr > o.mrr
}

// score runs every question in the golden set once.
func (c *evalCorpus) score(t *testing.T, questions []corpusQuestion, fusion appSearch.Fusion) retrievalScore {
	t.Helper()
	ranker := appSearch.NewRankingService(c.client)
	ranker.SetFusion(fusion)
	ranker.SetClock(func() time.Time { return evalNow })

	var s retrievalScore
	var reciprocal float64
	for _, q := range questions {
		if q.Kind == "unanswerable" {
			s.unanswerable++
			ranked := c.retrieve(t, q, fusion, ranker)
			best := bestOf(ranked)
			top := ""
			if len(ranked) > 0 {
				top = c.slugOf(ranked[0].DocumentID)
			}
			if fusion.MeetsEvidenceThreshold(best, len(ranked)) {
				s.floorClears = append(s.floorClears, fmt.Sprintf(
					"%q — best=%.4f over %d candidates, top doc %s (%s)",
					q.Question, best, len(ranked), top, q.Note))
			}
			continue
		}

		want := map[string]bool{}
		for _, slug := range q.Expect {
			id, ok := c.docID[slug]
			if !ok {
				t.Fatalf("question %q expects unknown slug %q", q.Question, slug)
			}
			want[id.String()] = true
		}
		if len(want) == 0 {
			t.Fatalf("answerable question %q has no expected document", q.Question)
		}

		ranked := c.retrieve(t, q, fusion, ranker)
		s.answerable++
		best := bestOf(ranked)
		if !fusion.MeetsEvidenceThreshold(best, len(ranked)) {
			s.floorMisses++
		}
		if rankOf(ranked, want, 1) == 1 {
			s.hit1++
		}
		if r := rankOf(ranked, want, 3); r > 0 {
			s.hit3++
			reciprocal += 1 / float64(r)
		} else {
			s.misses = append(s.misses, fmt.Sprintf("[%s] %q — want %v, top3 %v",
				q.Kind, q.Question, q.Expect, c.slugsOf(ranked, 3)))
		}
	}
	if s.answerable == 0 {
		t.Fatal("no answerable questions")
	}
	s.mrr = reciprocal / float64(s.answerable)
	return s
}

// logf prints the run as one machine-readable line — the nightly job lifts the
// numbers into docs/baselines/ from it — followed by what it got wrong.
func (s retrievalScore) logf(t *testing.T, c *evalCorpus, fusion appSearch.Fusion, gated bool) {
	t.Helper()
	t.Logf("EVAL retrieval embedder=%s fusion=%s questions=%d answerable=%d unanswerable=%d hit@1=%.3f hit@3=%.3f mrr=%.3f gated=%v",
		c.embedder.Name(), fusionMode(fusion), s.answerable+s.unanswerable, s.answerable, s.unanswerable,
		s.hit1Rate(), s.hit3Rate(), s.mrr, gated)
	// The refusal guard, which the ranking metrics say nothing about: at the
	// fusion's own floor, how much of the answerable half survives it and how
	// much of the unanswerable half it still lets through.
	t.Logf("  EVAL guard fusion=%s floor=%.4f answered_answerable=%d/%d cleared_unanswerable=%d/%d accuracy=%.3f",
		fusionMode(fusion), fusion.EvidenceFloor(),
		s.answerable-s.floorMisses, s.answerable, len(s.floorClears), s.unanswerable, s.guardAccuracy())
	for _, m := range s.misses {
		t.Logf("  miss: %s", m)
	}
	for _, f := range s.floorClears {
		t.Logf("  unanswerable above the floor: %s", f)
	}
}

func fusionMode(f appSearch.Fusion) string {
	if f.UsesRRF() {
		return "rrf"
	}
	return "weights"
}

func TestRetrieval_GoldenSet(t *testing.T) {
	c := seedCorpus(t)
	questions := loadJSON[corpusQuestion](t, "questions.json")
	fusion := configuredFusion()
	gated := gateEnabled()

	got := c.score(t, questions, fusion)
	got.logf(t, c, fusion, gated)

	if !gated {
		return
	}
	if got.hit3Rate() < hit3Floor {
		t.Errorf("hit@3 %.1f%% below the %.0f%% floor", got.hit3Rate()*100, hit3Floor*100)
	}
	if got.mrr < mrrFloor {
		t.Errorf("MRR %.3f below the %.2f floor", got.mrr, mrrFloor)
	}
}

// TestRetrieval_FusionAB is the deployment decision for 8C stated as a test:
// reciprocal-rank fusion is switchable by config, and the guide's rule is that
// it ships only if it measures better. "Better" is the whole eval, because
// fusion changes two things at once — the order the arms' results come back in,
// and the scale the evidence-first refusal guard reads. Ranking better while
// making the guard refuse everything (or nothing) is not an improvement, so a
// mode ships only if it wins on ranking *and* does not lose ground on the
// guard at its own floor. If a change moves the answer either way, this fails
// and says what to set SEARCH_FUSION to.
//
// Both rows are logged, not just the winner, so docs/baselines can record the
// comparison rather than only its outcome.
func TestRetrieval_FusionAB(t *testing.T) {
	c := seedCorpus(t)
	questions := loadJSON[corpusQuestion](t, "questions.json")

	shipped := configuredFusion()
	weightsFusion := appSearch.Fusion{Mode: appSearch.FusionWeights}
	rrfFusion := appSearch.ParseFusion(appSearch.FusionRRF, appSearch.DefaultRRFK)

	weights := c.score(t, questions, weightsFusion)
	rrf := c.score(t, questions, rrfFusion)

	weights.logf(t, c, weightsFusion, false)
	rrf.logf(t, c, rrfFusion, false)

	shipRRF := rrf.beats(weights) && rrf.guardAccuracy() >= weights.guardAccuracy()
	if shipped.UsesRRF() == shipRRF {
		return
	}
	t.Errorf("the eval does not prefer the shipped fusion (%s): "+
		"weights hit@3=%.1f%% MRR=%.3f guard=%.3f | rrf hit@3=%.1f%% MRR=%.3f guard=%.3f — set SEARCH_FUSION=%s",
		fusionMode(shipped),
		weights.hit3Rate()*100, weights.mrr, weights.guardAccuracy(),
		rrf.hit3Rate()*100, rrf.mrr, rrf.guardAccuracy(),
		map[bool]string{true: appSearch.FusionRRF, false: appSearch.FusionWeights}[shipRRF])
}

// gateEnabled reports whether the metrics fail the build. The floors are stated
// for the deterministic run (8D), so the real-model nightly run records its
// numbers without failing on them: a provider's own variance is not the
// repository's regression, and what is watched there is the trend across runs.
func gateEnabled() bool {
	switch os.Getenv("EVAL_GATE") {
	case "off":
		return false
	case "on":
		return true
	}
	return os.Getenv("EVAL_EMBEDDING") != "glm"
}

// configuredFusion is the mode the gate measures: the shipped default
// (SEARCH_FUSION, itself defaulting to weights), so the build always gates what
// the product actually runs. EVAL_FUSION overrides it for a local A/B.
func configuredFusion() appSearch.Fusion {
	if mode := os.Getenv("EVAL_FUSION"); mode != "" {
		return appSearch.ParseFusion(mode, appSearch.DefaultRRFK)
	}
	return appSearch.ParseFusion(os.Getenv("SEARCH_FUSION"), appSearch.DefaultRRFK)
}

// slugOf names a document in a failure message by its corpus slug rather than
// its uuid, so a failure reads as a corpus fact.
func (c *evalCorpus) slugOf(docID string) string {
	for slug, id := range c.docID {
		if id.String() == docID {
			return slug
		}
	}
	return docID
}

func (c *evalCorpus) slugsOf(candidates []*domainSearch.RetrievalCandidate, n int) []string {
	if n > len(candidates) {
		n = len(candidates)
	}
	out := make([]string, 0, n)
	for i := 0; i < n; i++ {
		out = append(out, c.slugOf(candidates[i].DocumentID))
	}
	return out
}

// testLogWriter sends slog output to the test log.
type testLogWriter struct{ t *testing.T }

func (w testLogWriter) Write(p []byte) (int, error) {
	w.t.Log(strings.TrimRight(string(p), "\n"))
	return len(p), nil
}
