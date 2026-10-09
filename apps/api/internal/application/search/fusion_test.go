package search

import (
	"context"
	"math"
	"testing"

	"company-brain/api/internal/domain/search"
)

// candidate is a chunk of a given length; RRF must not care which scores it
// carries, only where the arms put it.
func rrfCandidate(id string, textLen int) *search.RetrievalCandidate {
	text := make([]byte, textLen)
	for i := range text {
		text[i] = 'x'
	}
	return &search.RetrievalCandidate{ChunkID: id, Text: string(text)}
}

func TestParseFusion(t *testing.T) {
	cases := []struct {
		mode string
		k    float64
		want Fusion
	}{
		{"rrf", 60, Fusion{Mode: FusionRRF, K: 60}},
		{"rrf", 0, Fusion{Mode: FusionRRF, K: DefaultRRFK}},
		{"rrf", 10, Fusion{Mode: FusionRRF, K: 10}},
		{"weights", 60, Fusion{Mode: FusionWeights}},
		{"", 60, Fusion{Mode: FusionWeights}},
		// An unrecognised mode must not silently select a behaviour.
		{"rrf2", 60, Fusion{Mode: FusionWeights}},
	}
	for _, tc := range cases {
		if got := ParseFusion(tc.mode, tc.k); got != tc.want {
			t.Errorf("ParseFusion(%q, %v) = %+v, want %+v", tc.mode, tc.k, got, tc.want)
		}
	}
}

// An arm that agrees with another must lift a chunk above one only a single arm
// found, even when the single arm placed it first: that is the whole point of
// fusing by rank rather than trusting the top of one list.
func TestApplyRRF_AgreementBeatsASingleFirstPlace(t *testing.T) {
	merged := map[string]*search.RetrievalCandidate{
		"a": rrfCandidate("a", 300),
		"b": rrfCandidate("b", 300),
	}
	arms := [][]*search.RetrievalCandidate{
		{{ChunkID: "a"}, {ChunkID: "b"}}, // a first
		{{ChunkID: "b"}, {ChunkID: "c"}}, // b first, a absent
	}

	applyRRF(merged, arms, 60)

	wantA := 1.0 / 61        // first in one arm, absent from the other
	wantB := 1.0/62 + 1.0/61 // second in one arm, first in the other
	if math.Abs(merged["a"].RRFScore-wantA) > 1e-12 {
		t.Errorf("a = %v, want %v", merged["a"].RRFScore, wantA)
	}
	if math.Abs(merged["b"].RRFScore-wantB) > 1e-12 {
		t.Errorf("b = %v, want %v", merged["b"].RRFScore, wantB)
	}
	if merged["b"].RRFScore <= merged["a"].RRFScore {
		t.Error("two arms placing b high must beat one arm placing a first")
	}
}

// A chunk the arms placed at the same positions scores identically regardless
// of which arm is which — fusion cannot prefer an arm.
func TestApplyRRF_IsSymmetricAcrossArms(t *testing.T) {
	merged := map[string]*search.RetrievalCandidate{
		"x": rrfCandidate("x", 300),
		"y": rrfCandidate("y", 300),
	}
	applyRRF(merged, [][]*search.RetrievalCandidate{
		{{ChunkID: "x"}, {ChunkID: "y"}},
		{{ChunkID: "x"}, {ChunkID: "y"}},
		{{ChunkID: "y"}, {ChunkID: "x"}},
	}, 60)

	wantX := 1.0/61 + 1.0/61 + 1.0/62
	wantY := 1.0/62 + 1.0/62 + 1.0/61
	if math.Abs(merged["x"].RRFScore-wantX) > 1e-12 || math.Abs(merged["y"].RRFScore-wantY) > 1e-12 {
		t.Errorf("x = %v (want %v), y = %v (want %v)", merged["x"].RRFScore, wantX, merged["y"].RRFScore, wantY)
	}
	if merged["x"].RRFScore <= merged["y"].RRFScore {
		t.Error("two firsts must outrank one first")
	}
}

// The graph arm returns the same evidence once per triple it supports; that
// must count once, at its best position, or a chatty triple would outvote a
// whole arm.
func TestApplyRRF_DuplicateWithinAnArmCountsOnce(t *testing.T) {
	merged := map[string]*search.RetrievalCandidate{
		"dup":   rrfCandidate("dup", 300),
		"other": rrfCandidate("other", 300),
	}
	applyRRF(merged, [][]*search.RetrievalCandidate{
		{{ChunkID: "dup"}, {ChunkID: "dup"}, {ChunkID: "dup"}, {ChunkID: "other"}},
	}, 60)

	if math.Abs(merged["dup"].RRFScore-1.0/61) > 1e-12 {
		t.Errorf("dup = %v, want %v (rank 1, counted once)", merged["dup"].RRFScore, 1.0/61)
	}
	// "other" is second in the arm because the duplicates did not consume
	// positions.
	if math.Abs(merged["other"].RRFScore-1.0/62) > 1e-12 {
		t.Errorf("other = %v, want %v", merged["other"].RRFScore, 1.0/62)
	}
}

func TestApplyRRF_NonPositiveKFallsBackToDefault(t *testing.T) {
	merged := map[string]*search.RetrievalCandidate{"a": rrfCandidate("a", 300)}
	applyRRF(merged, [][]*search.RetrievalCandidate{{{ChunkID: "a"}}}, 0)
	if math.Abs(merged["a"].RRFScore-1.0/(DefaultRRFK+1)) > 1e-12 {
		t.Errorf("a = %v, want %v", merged["a"].RRFScore, 1.0/(DefaultRRFK+1))
	}
}

// Ranking under RRF orders by fusion, and freshness only breaks exact ties.
// applyScore is called directly because Rank's freshness comes from the
// database, which is nil here.
func TestApplyScore_RRFOrdersByFusionNotFreshness(t *testing.T) {
	low := rrfCandidate("low", 300)
	low.RRFScore, low.FreshnessScore = 0.02, 1.0
	high := rrfCandidate("high", 300)
	high.RRFScore, high.FreshnessScore = 0.05, 0.0

	applyScore(low, true)
	applyScore(high, true)

	if high.FinalScore <= low.FinalScore {
		t.Fatalf("freshness outranked fusion: low=%v high=%v", low.FinalScore, high.FinalScore)
	}
}

func TestApplyScore_RRFBreaksExactTiesByFreshness(t *testing.T) {
	stale := rrfCandidate("stale", 300)
	stale.RRFScore, stale.FreshnessScore = 0.02, 0.1
	fresh := rrfCandidate("fresh", 300)
	fresh.RRFScore, fresh.FreshnessScore = 0.02, 0.9

	applyScore(stale, true)
	applyScore(fresh, true)

	if fresh.FinalScore <= stale.FinalScore {
		t.Fatalf("equal fusion must be broken by freshness: stale=%v fresh=%v", stale.FinalScore, fresh.FinalScore)
	}
}

// The length factor survives fusion: a bare graph triple still cannot crowd out
// a passage it fused level with.
func TestApplyScore_RRFStillDampsUngroundingCandidates(t *testing.T) {
	triple := rrfCandidate("triple", 40)
	triple.RRFScore, triple.FreshnessScore = 0.02, 0.5
	passage := rrfCandidate("passage", 300)
	passage.RRFScore, passage.FreshnessScore = 0.02, 0.5

	applyScore(triple, true)
	applyScore(passage, true)

	if passage.FinalScore <= triple.FinalScore {
		t.Fatalf("short candidate was not damped: triple=%v passage=%v", triple.FinalScore, passage.FinalScore)
	}
}

// The tie-break must be too small to reorder candidates that fused differently.
func TestRrfFreshnessTieBreak_CannotOverturnADistinctFusionScore(t *testing.T) {
	smallestRRFGap := 1.0/(DefaultRRFK+1) - 1.0/(DefaultRRFK+2)
	if rrfFreshnessTieBreak >= smallestRRFGap {
		t.Fatalf("tie-break %v >= smallest fusion gap %v", rrfFreshnessTieBreak, smallestRRFGap)
	}
}

// Candidates that carry no fusion at all (an arm we do not know about, a test
// fixture) still get the weighted score under RRF config, rather than being
// ordered by freshness alone.
func TestRank_RRFConfigWithoutFusionScoresFallsBackToWeights(t *testing.T) {
	s := NewRankingService(nil)
	s.SetFusion(ParseFusion(FusionRRF, DefaultRRFK))

	candidates := []*search.RetrievalCandidate{
		{ChunkID: "weak", Text: longText(), SemanticScore: 0.1},
		{ChunkID: "strong", Text: longText(), SemanticScore: 0.9},
	}
	ranked, _ := s.Rank(context.Background(), "00000000-0000-0000-0000-000000000001", candidates)
	if ranked[0].ChunkID != "strong" {
		t.Fatalf("expected the weighted score to still decide, got %s first", ranked[0].ChunkID)
	}
}

func longText() string {
	text := make([]byte, 300)
	for i := range text {
		text[i] = 'y'
	}
	return string(text)
}
