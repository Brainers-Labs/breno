package search

import (
	"testing"

	"company-brain/api/internal/domain/search"
)

func TestStripUnknownCitations(t *testing.T) {
	included := []*search.RetrievalCandidate{{ChunkID: "c-1"}}
	got := stripUnknownCitations("Ahmed agreed to October 12 [Chunk ID: long_term memory][Chunk ID: long_term memory]. The spec says so [Chunk ID: c-1].", included)
	want := "Ahmed agreed to October 12. The spec says so [Chunk ID: c-1]."
	if got != want {
		t.Fatalf("got %q\nwant %q", got, want)
	}
}

func TestStripMemoryLabels(t *testing.T) {
	got := stripUnknownCitations("Only this is saved in your knowledge [long_term memory]. Also [Working Memory, confidence 0.80] noted. Your memory [of it] stays.", nil)
	want := "Only this is saved in your knowledge. Also noted. Your memory [of it] stays."
	if got != want {
		t.Fatalf("got %q\nwant %q", got, want)
	}
}

func TestStripPacketLabels(t *testing.T) {
	got := stripUnknownCitations("It was Policy A [What the workspace remembers]. We moved because of churn [Decisions: Move the annual discount — decided Jun 20. Why: churn]. It is in effect [Pricing Policy B: 20% discount (true since Jul 1, 2026)]. Keep [this] and [Chunk ID: c-1].", []*search.RetrievalCandidate{{ChunkID: "c-1"}})
	want := "It was Policy A. We moved because of churn. It is in effect. Keep [this] and [Chunk ID: c-1]."
	if got != want {
		t.Fatalf("got %q\nwant %q", got, want)
	}
}
