package services

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"company-brain/api/internal/ai/chunking"
	"company-brain/api/internal/ai/providers"
	"company-brain/api/internal/domain/entities"
)

// ---- runBounded --------------------------------------------------------------

func TestRunBounded_NeverExceedsTheWorkerLimitAndRunsEverything(t *testing.T) {
	var inFlight, peak, done int32
	runBounded(context.Background(), 40, 3, func(i int) {
		n := atomic.AddInt32(&inFlight, 1)
		for {
			p := atomic.LoadInt32(&peak)
			if n <= p || atomic.CompareAndSwapInt32(&peak, p, n) {
				break
			}
		}
		time.Sleep(2 * time.Millisecond)
		atomic.AddInt32(&inFlight, -1)
		atomic.AddInt32(&done, 1)
	})
	if done != 40 {
		t.Errorf("ran %d items, want 40", done)
	}
	if peak > 3 {
		t.Errorf("peak concurrency %d exceeds the limit of 3", peak)
	}
	if peak < 2 {
		t.Errorf("peak concurrency %d: the pool did not run items in parallel", peak)
	}
}

// One item panicking must not take the others (or the process) down.
func TestRunBounded_ContainsAPanicToThatItem(t *testing.T) {
	var done int32
	runBounded(context.Background(), 10, 4, func(i int) {
		if i == 3 {
			panic("boom")
		}
		atomic.AddInt32(&done, 1)
	})
	if done != 9 {
		t.Errorf("%d items completed, want the 9 that did not panic", done)
	}
}

func TestRunBounded_StopsStartingWorkOnceCancelled(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	var started int32
	runBounded(ctx, 1000, 2, func(i int) {
		if atomic.AddInt32(&started, 1) == 5 {
			cancel()
		}
		time.Sleep(time.Millisecond)
	})
	if started >= 1000 {
		t.Errorf("all %d items started despite cancellation", started)
	}
}

func TestClampConcurrency(t *testing.T) {
	for in, want := range map[int]int{-5: DefaultChunkConcurrency, 0: DefaultChunkConcurrency, 1: 1, 8: 8, 16: 16, 17: MaxChunkConcurrency, 500: MaxChunkConcurrency} {
		if got := clampConcurrency(in); got != want {
			t.Errorf("clampConcurrency(%d) = %d, want %d", in, got, want)
		}
	}
}

// ---- section analysis --------------------------------------------------------

var sectionRe = regexp.MustCompile(`section-(\d+)`)

// sectionProvider answers each section with one uniquely named person and a
// relationship between that person and a company, using the SAME temp ids
// ("e1", "e2") in every section, as a real model does. It records how many
// calls were in flight at once, and can fail a chosen section.
type sectionProvider struct {
	delay    time.Duration
	failOn   string
	inFlight int32
	peak     int32
}

func (p *sectionProvider) Generate(ctx context.Context, req providers.GenerateRequest) (providers.GenerateResponse, error) {
	if !strings.Contains(req.UserPrompt, "section-") {
		return providers.GenerateResponse{Content: "A short brief."}, nil // the summary-merge call
	}
	n := atomic.AddInt32(&p.inFlight, 1)
	for {
		cur := atomic.LoadInt32(&p.peak)
		if n <= cur || atomic.CompareAndSwapInt32(&p.peak, cur, n) {
			break
		}
	}
	defer atomic.AddInt32(&p.inFlight, -1)
	time.Sleep(p.delay)

	m := sectionRe.FindStringSubmatch(req.UserPrompt)
	id := m[1]
	if p.failOn != "" && "section-"+id == p.failOn {
		return providers.GenerateResponse{}, errors.New("provider failed on " + p.failOn)
	}
	return providers.GenerateResponse{Content: fmt.Sprintf(`{
  "entities": [
    {"temp_id":"e1","entity_type":"PERSON","name":"Person-%[1]s","description":"d","confidence":0.9,"source_text":"section-%[1]s"},
    {"temp_id":"e2","entity_type":"ORG","name":"Company-%[1]s","description":"d","confidence":0.8,"source_text":"section-%[1]s"}
  ],
  "relationships": [
    {"from_temp_id":"e1","to_temp_id":"e2","relation_type":"WORKS_FOR","confidence":0.7,"source_text":"section-%[1]s"}
  ],
  "summary": "Summary of section-%[1]s",
  "metadata": {"chunk_id":"c%[1]s","extraction_notes":""}
}`, id), TotalTokens: 100}, nil
}
func (p *sectionProvider) Name() string                     { return "sections" }
func (p *sectionProvider) Health(ctx context.Context) error { return nil }

func makeSections(n int) []chunking.Chunk {
	cs := make([]chunking.Chunk, n)
	for i := range cs {
		cs[i] = chunking.Chunk{ID: fmt.Sprintf("c%d", i), Index: i, Text: fmt.Sprintf("This is section-%d of the document.", i)}
	}
	return cs
}

func enrichSections(t *testing.T, p *sectionProvider, concurrency, n int) (string, *fakeEntityRepo, *fakeRelationRepo) {
	t.Helper()
	svc, _, entRepo, relRepo := newRerunPipeline(t, p)
	svc.SetChunkConcurrency(concurrency)
	doc := &entities.Document{ID: "doc-1", Title: "Long", Tags: []string{"filed"}}
	job := &entities.ProcessingJob{ID: "job-1", DocID: "doc-1"}
	w := svc.enrich(context.Background(), job, doc, makeSections(n), "text", time.Now())
	return w, entRepo, relRepo
}

// The speed fix: sections run side by side, within the limit, and the result is
// identical to the one-at-a-time run.
func TestEnrichAnalysesSectionsConcurrentlyWithinTheLimit(t *testing.T) {
	p := &sectionProvider{delay: 40 * time.Millisecond}
	start := time.Now()
	w, entRepo, relRepo := enrichSections(t, p, 4, 12)
	elapsed := time.Since(start)

	if w != "" {
		t.Fatalf("warning = %q, want none", w)
	}
	if p.peak < 2 {
		t.Errorf("peak concurrent model calls = %d, want sections analysed in parallel", p.peak)
	}
	if p.peak > 4 {
		t.Errorf("peak concurrent model calls = %d exceeds the configured 4", p.peak)
	}
	// 12 sections x 40 ms is 480 ms one at a time; four at once is about 120 ms.
	if elapsed > 400*time.Millisecond {
		t.Errorf("took %v: sections are not running in parallel", elapsed)
	}
	if len(entRepo.created) != 24 || len(relRepo.created) != 12 {
		t.Errorf("wrote %d entities and %d relationships, want 24 and 12", len(entRepo.created), len(relRepo.created))
	}
}

// Results are merged in document order whatever order the calls finish in.
func TestEnrichKeepsDocumentOrder(t *testing.T) {
	p := &sectionProvider{delay: 5 * time.Millisecond}
	_, entRepo, _ := enrichSections(t, p, 8, 20)

	var persons []string
	for _, e := range entRepo.created {
		if e.EntityType == "PERSON" {
			persons = append(persons, e.Name)
		}
	}
	for i, name := range persons {
		if want := fmt.Sprintf("Person-%d", i); name != want {
			t.Fatalf("entity %d is %q, want %q: sections were merged out of order (%v)", i, name, want, persons)
		}
	}
	if len(persons) != 20 {
		t.Errorf("got %d people, want 20", len(persons))
	}
}

// Every section reuses the temp ids e1/e2. A relationship must connect the two
// entities of ITS OWN section; with a map shared across sections running at
// once, it would link to whichever section wrote e1/e2 last.
func TestEnrichNeverWiresARelationshipAcrossSections(t *testing.T) {
	p := &sectionProvider{delay: 3 * time.Millisecond}
	_, entRepo, relRepo := enrichSections(t, p, 8, 30)

	chunkOf := map[string]string{}
	for _, e := range entRepo.created {
		chunkOf[e.ID] = e.ChunkID
	}
	for _, r := range relRepo.created {
		from, to := chunkOf[r.FromEntityID], chunkOf[r.ToEntityID]
		if from == "" || to == "" || from != to || from != r.ChunkID {
			t.Fatalf("relationship in %s links entities of %q and %q", r.ChunkID, from, to)
		}
	}
}

// One failing section is skipped and reported; the rest are kept.
func TestEnrichOneFailingSectionDoesNotSinkTheOthers(t *testing.T) {
	p := &sectionProvider{delay: 2 * time.Millisecond, failOn: "section-4"}
	w, entRepo, _ := enrichSections(t, p, 4, 10)

	if !strings.Contains(w, "Partly enriched: 1 of 10") {
		t.Errorf("warning = %q, want it to report 1 of 10 sections failed", w)
	}
	if len(entRepo.created) != 18 {
		t.Errorf("wrote %d entities, want 18 (9 good sections x 2)", len(entRepo.created))
	}
	for _, e := range entRepo.created {
		if strings.HasSuffix(e.Name, "-4") {
			t.Errorf("entity %q came from the failed section", e.Name)
		}
	}
}

// Concurrency 1 is still the old strictly-sequential behaviour.
func TestEnrichWithConcurrencyOneIsSequential(t *testing.T) {
	p := &sectionProvider{delay: 5 * time.Millisecond}
	if _, _, _ = enrichSections(t, p, 1, 6); p.peak != 1 {
		t.Errorf("peak concurrent calls = %d, want 1", p.peak)
	}
}

// ---- embeddings --------------------------------------------------------------

type fakeIndexer struct {
	mu       sync.Mutex
	inFlight int32
	peak     int32
	indexed  map[int]bool
	failAt   int
}

func (f *fakeIndexer) IndexEvidenceChunk(ctx context.Context, evidenceID string, idx int, text string) error {
	n := atomic.AddInt32(&f.inFlight, 1)
	for {
		cur := atomic.LoadInt32(&f.peak)
		if n <= cur || atomic.CompareAndSwapInt32(&f.peak, cur, n) {
			break
		}
	}
	defer atomic.AddInt32(&f.inFlight, -1)
	time.Sleep(10 * time.Millisecond)
	if f.failAt >= 0 && idx == f.failAt {
		return errors.New("embedding service down")
	}
	f.mu.Lock()
	f.indexed[idx] = true
	f.mu.Unlock()
	return nil
}

func TestEmbedChunksRunsSectionsInParallelWithinTheLimit(t *testing.T) {
	f := &fakeIndexer{indexed: map[int]bool{}, failAt: -1}
	svc := &AIPipelineService{embedIndexer: f}
	svc.SetChunkConcurrency(4)

	start := time.Now()
	if err := svc.embedChunks(context.Background(), "ev", makeSections(20)); err != nil {
		t.Fatalf("embedChunks: %v", err)
	}
	if len(f.indexed) != 20 {
		t.Errorf("indexed %d sections, want all 20", len(f.indexed))
	}
	if f.peak < 2 || f.peak > 4 {
		t.Errorf("peak concurrent embeddings = %d, want 2..4", f.peak)
	}
	// 20 x 10 ms is 200 ms one at a time; four at once is about 50 ms.
	if d := time.Since(start); d > 160*time.Millisecond {
		t.Errorf("took %v: embeddings are not running in parallel", d)
	}
}

// Any embedding failure fails the run (a "completed" item search cannot find is
// the failure this stage exists to prevent), naming the lowest failing section.
func TestEmbedChunksReportsTheFailingSection(t *testing.T) {
	f := &fakeIndexer{indexed: map[int]bool{}, failAt: 7}
	svc := &AIPipelineService{embedIndexer: f}
	svc.SetChunkConcurrency(4)

	err := svc.embedChunks(context.Background(), "ev", makeSections(20))
	if err == nil || !strings.Contains(err.Error(), "embedding chunk 7") {
		t.Fatalf("err = %v, want it to name chunk 7", err)
	}
}

func TestEmbedChunksStopsWhenCancelled(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	svc := &AIPipelineService{embedIndexer: &fakeIndexer{indexed: map[int]bool{}, failAt: -1}}
	if err := svc.embedChunks(ctx, "ev", makeSections(5)); err == nil {
		t.Fatal("a cancelled run must not report success")
	}
}

func TestSampleSections(t *testing.T) {
	ints := func(n int) []int {
		s := make([]int, n)
		for i := range s {
			s[i] = i
		}
		return s
	}
	if got := sampleSections(ints(10), 150); len(got) != 10 {
		t.Errorf("under the limit must keep everything, got %d", len(got))
	}
	if got := sampleSections(ints(10), 0); len(got) != 10 {
		t.Errorf("no limit must keep everything, got %d", len(got))
	}
	got := sampleSections(ints(1000), 150)
	if len(got) != 150 {
		t.Fatalf("len = %d, want 150", len(got))
	}
	if got[0] != 0 || got[len(got)-1] != 999 {
		t.Errorf("must keep the first and the last section, got %d..%d", got[0], got[len(got)-1])
	}
	for i := 1; i < len(got); i++ {
		if got[i] <= got[i-1] {
			t.Fatalf("not strictly increasing at %d: %d then %d (duplicates or disorder)", i, got[i-1], got[i])
		}
		// Evenly spread: no gap more than twice the average step.
		if got[i]-got[i-1] > 2*(999/149)+1 {
			t.Errorf("uneven gap between %d and %d", got[i-1], got[i])
		}
	}
	if one := sampleSections(ints(50), 1); len(one) != 1 || one[0] != 0 {
		t.Errorf("limit 1 = %v", one)
	}
}

// A long document is embedded in full (done before enrich), but only the limit
// is sent for analysis, and the person is told.
func TestEnrichAnalysesOnlyASampleOfAVeryLongDocument(t *testing.T) {
	p := &sectionProvider{}
	svc, _, entRepo, _ := newRerunPipeline(t, p)
	svc.SetMaxAnalysedSections(10)
	doc := &entities.Document{ID: "doc-1", Title: "Book", Tags: []string{"filed"}}
	job := &entities.ProcessingJob{ID: "job-1", DocID: "doc-1"}

	w := svc.enrich(context.Background(), job, doc, makeSections(100), "text", time.Now())

	if !strings.Contains(w, "10 of 100") {
		t.Errorf("warning = %q, want it to say 10 of 100 sections were analysed", w)
	}
	people := 0
	for _, e := range entRepo.created {
		if e.EntityType == "PERSON" {
			people++
		}
	}
	if people != 10 {
		t.Errorf("analysed %d sections, want 10", people)
	}
	var names []string
	for _, e := range entRepo.created {
		if e.EntityType == "PERSON" {
			names = append(names, e.Name)
		}
	}
	if len(names) == 10 && (names[0] != "Person-0" || names[9] != "Person-99") {
		t.Errorf("the sample must span the document, got first %s last %s", names[0], names[9])
	}
}
