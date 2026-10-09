package search

import (
	"regexp"
	"strings"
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

// The citation-faithfulness guard that runs in CI (8D). The other half — "does
// this cited passage actually support the claim?" — needs a real model and runs
// nightly. These two properties hold whoever wrote the answer:
//
//  1. Every citation a client is asked to render names a chunk that was
//     retrieved. A dangling one is a broken link and an unauditable claim.
//  2. Auditing never leaves a grounded sentence uncited. When a claim cites one
//     real chunk and one invented id, the real one must survive, so the reader
//     can still check the claim; stripping both would turn a grounded sentence
//     into a bare assertion. A sentence whose only citations were invented is
//     *expected* to come out uncited — that is the stripping working.
func TestCitationFaithfulness_AuditedMarkersAreRetrieved(t *testing.T) {
	retrieved := []*search.RetrievalCandidate{
		{ChunkID: "c-1", DocumentID: "doc-a"},
		{ChunkID: "c-2", DocumentID: "doc-b"},
	}
	known := map[string]bool{"c-1": true, "c-2": true}

	cases := []struct {
		name, answer, want string
	}{
		{
			"invented id beside a real one",
			"The deadline moved to October 12 [Chunk ID: c-1][Chunk ID: invented-7].",
			"The deadline moved to October 12 [Chunk ID: c-1].",
		},
		{
			"memory label leaked into a citation slot",
			"The policy is 20% [Chunk ID: long_term memory]. It applies now [Chunk ID: c-2].",
			"The policy is 20%. It applies now [Chunk ID: c-2].",
		},
		{
			// Ids are compared exactly: an uppercase "C-2" is not chunk c-2, and
			// the citation is dropped rather than rendered as a link to nothing.
			"case and whitespace",
			"Discounts are capped [Chunk ID:   c-1  ]. Refunds are not [Chunk ID: C-2].",
			"Discounts are capped [Chunk ID:   c-1  ]. Refunds are not.",
		},
		{
			"every sentence cited",
			"First claim [Chunk ID: c-1]. Second claim [Chunk ID: c-2]. Third [Chunk ID: c-1].",
			"First claim [Chunk ID: c-1]. Second claim [Chunk ID: c-2]. Third [Chunk ID: c-1].",
		},
		{
			"a claim resting only on a made-up id",
			"Sales doubled [Chunk ID: made-up]. The cap is 20% [Chunk ID: c-1].",
			"Sales doubled. The cap is 20% [Chunk ID: c-1].",
		},
	}

	sentences := regexp.MustCompile(`[.!?\n]+`)
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			audited := stripUnknownCitations(tc.answer, retrieved)
			if audited != tc.want {
				t.Fatalf("got  %q\nwant %q", audited, tc.want)
			}

			// (1) Nothing survives that was not retrieved, and auditing only
			// removes — it never mints a citation.
			if before, after := citationPattern.FindAllStringSubmatch(tc.answer, -1), citationPattern.FindAllStringSubmatch(audited, -1); len(after) > len(before) {
				t.Fatalf("audit added citations: %d before, %d after", len(before), len(after))
			}
			for _, m := range citationPattern.FindAllStringSubmatch(audited, -1) {
				if id := strings.TrimSpace(m[1]); !known[id] {
					t.Errorf("surviving citation %q names a chunk that was not retrieved", id)
				}
			}

			// (2) A sentence that cited a retrieved chunk still cites one.
			// Auditing only deletes text inside a sentence, so the sentences
			// line up by index.
			original := sentences.Split(tc.answer, -1)
			result := sentences.Split(audited, -1)
			if len(original) != len(result) {
				t.Fatalf("audit changed the sentence count: %d -> %d", len(original), len(result))
			}
			for i, s := range original {
				if !citedRetrieved(s, known) {
					continue
				}
				if !citationPattern.MatchString(result[i]) {
					t.Errorf("grounded sentence lost every citation: %q -> %q", s, result[i])
				}
			}
		})
	}
}

// citedRetrieved reports whether a sentence cites at least one chunk that was
// retrieved.
func citedRetrieved(sentence string, known map[string]bool) bool {
	for _, m := range citationPattern.FindAllStringSubmatch(sentence, -1) {
		if known[strings.TrimSpace(m[1])] {
			return true
		}
	}
	return false
}
