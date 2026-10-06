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
}

func (f *fakeEvidenceFilter) ReadableEvidence(_ context.Context, c access.Caller, _ []string) (map[string]string, error) {
	f.got = c
	return f.readable, f.err
}

// Graph arm boundary (no Neo4j needed): triples survive only when their
// evidence resolves to a readable document, and carry that document id.
func TestFilterGraphCandidates(t *testing.T) {
	cands := []*search.RetrievalCandidate{{ChunkID: "ev-ok", Text: "A USES B"}, {ChunkID: "ev-denied", Text: "A FUNDS C"}}
	f := &fakeEvidenceFilter{readable: map[string]string{"ev-ok": "doc-1"}}
	caller := access.Caller{OrgID: "o", UserID: "u", RoleIDs: []string{"r"}}
	out, err := FilterGraphCandidates(context.Background(), f, caller, cands)
	if err != nil || len(out) != 1 || out[0].ChunkID != "ev-ok" || out[0].DocumentID != "doc-1" {
		t.Fatalf("out=%+v err=%v", out, err)
	}
	if f.got.UserID != "u" || len(f.got.RoleIDs) != 1 {
		t.Fatalf("caller not threaded: %+v", f.got)
	}
	if out, _ := FilterGraphCandidates(context.Background(), nil, caller, cands); len(out) != 0 {
		t.Fatal("nil filter must fail closed")
	}
	if _, err := FilterGraphCandidates(context.Background(), &fakeEvidenceFilter{err: errors.New("db")}, caller, cands); err == nil {
		t.Fatal("filter error must propagate (arm degrades, never leaks)")
	}
}
