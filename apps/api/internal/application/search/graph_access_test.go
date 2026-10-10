package search

import (
	"context"
	"errors"
	"testing"

	"company-brain/api/internal/domain/search"
	"company-brain/api/internal/governance/access"
)

type fakeEvidenceFilter struct {
	readable map[string]string
	err      error
	got      access.Caller
	gotFlt   *search.Filters
}

func (f *fakeEvidenceFilter) ReadableEvidence(_ context.Context, c access.Caller, _ []string, flt *search.Filters) (map[string]string, error) {
	f.got = c
	f.gotFlt = flt
	return f.readable, f.err
}

// Graph arm boundary (no Neo4j needed): triples survive only when their
// evidence resolves to a readable document, and carry that document id.
func TestFilterGraphCandidates(t *testing.T) {
	cands := []*search.RetrievalCandidate{{ChunkID: "ev-ok", Text: "A USES B"}, {ChunkID: "ev-denied", Text: "A FUNDS C"}}
	f := &fakeEvidenceFilter{readable: map[string]string{"ev-ok": "doc-1"}}
	caller := access.Caller{OrgID: "o", UserID: "u", RoleIDs: []string{"r"}}
	flt := &search.Filters{SourceTypes: []string{"note"}}
	out, err := FilterGraphCandidates(context.Background(), f, caller, cands, flt, 10)
	if err != nil || len(out) != 1 || out[0].ChunkID != "ev-ok" || out[0].DocumentID != "doc-1" {
		t.Fatalf("out=%+v err=%v", out, err)
	}
	if f.got.UserID != "u" || len(f.got.RoleIDs) != 1 {
		t.Fatalf("caller not threaded: %+v", f.got)
	}
	if f.gotFlt != flt {
		t.Fatal("filters must reach document resolution — a triple has no attributes of its own to filter on")
	}
	if out, _ := FilterGraphCandidates(context.Background(), nil, caller, cands, nil, 10); len(out) != 0 {
		t.Fatal("nil filter must fail closed")
	}
	if _, err := FilterGraphCandidates(context.Background(), &fakeEvidenceFilter{err: errors.New("db")}, caller, cands, nil, 10); err == nil {
		t.Fatal("filter error must propagate (arm degrades, never leaks)")
	}
}

// The Cypher LIMIT is an over-fetch: the real top-K is cut after the read rule
// and the filters have dropped rows, not before — otherwise a workspace with
// restricted spaces would return a short arm for no reason the caller can see.
func TestFilterGraphCandidates_TrimsAfterFiltering(t *testing.T) {
	cands := make([]*search.RetrievalCandidate, 0, 8)
	readable := map[string]string{}
	for i := 0; i < 8; i++ {
		id := string(rune('a' + i))
		cands = append(cands, &search.RetrievalCandidate{ChunkID: "ev-" + id})
		if i%2 == 0 { // half the over-fetched triples are unreadable
			readable["ev-"+id] = "doc-" + id
		}
	}
	out, err := FilterGraphCandidates(context.Background(), &fakeEvidenceFilter{readable: readable},
		access.Caller{OrgID: "o", UserID: "u"}, cands, nil, 3)
	if err != nil {
		t.Fatalf("err=%v", err)
	}
	if len(out) != 3 {
		t.Fatalf("got %d candidates, want the limit of 3 after filtering", len(out))
	}
}
