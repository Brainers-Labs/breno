package search

import "testing"

// The evidence floor is the one guard standing between a question the corpus
// cannot answer and an invented one, so the property that matters is that a
// fusion cannot be switched on without the floor moving with it. Before this,
// SEARCH_FUSION=rrf left the fixed 0.35 floor in place and every question —
// answerable or not — fell under it: the product stopped answering, in a way
// that looks exactly like a working refusal.
func TestEvidenceFloor_FollowsTheFusion(t *testing.T) {
	weights := Fusion{Mode: FusionWeights}
	if got := weights.EvidenceFloor(); got != EvidenceThreshold {
		t.Errorf("weights floor = %v, want %v", got, EvidenceThreshold)
	}

	// An unset Fusion is what a RankingService nobody called SetFusion on
	// holds; it must behave as weights, not as some third thing.
	var unset Fusion
	if got := unset.EvidenceFloor(); got != EvidenceThreshold {
		t.Errorf("unset floor = %v, want %v", got, EvidenceThreshold)
	}

	// The RRF floor is the score two arms agreeing at the top produce, so it
	// has to track k rather than sit at a number fitted to one k.
	for _, k := range []float64{10, 60, 1000} {
		rrf := ParseFusion(FusionRRF, k)
		want := 2 / (k + 1)
		if got := rrf.EvidenceFloor(); got != want {
			t.Errorf("rrf(k=%v) floor = %v, want %v", k, got, want)
		}
		// One arm's top hit must not clear it — that is the whole point of
		// picking the second agreement rather than the first.
		if rrf.MeetsEvidenceThreshold(1/(k+1), 1) {
			t.Errorf("rrf(k=%v): a single first-place arm cleared the floor", k)
		}
		// Two must.
		if !rrf.MeetsEvidenceThreshold(2/(k+1), 1) {
			t.Errorf("rrf(k=%v): two first-place arms did not clear the floor", k)
		}
	}

	// k defaults to 60 rather than to zero, which would put the floor at 2.0
	// and refuse everything.
	if got, want := (Fusion{Mode: FusionRRF}).EvidenceFloor(), 2.0/(DefaultRRFK+1); got != want {
		t.Errorf("rrf with no k = %v, want %v", got, want)
	}
}

// No candidates is no evidence, whatever the fusion: the floor multiplies a
// count check, and a caller with nothing retrieved must not be able to answer
// by handing in a high score.
func TestMeetsEvidenceThreshold_NoCandidates(t *testing.T) {
	for _, f := range []Fusion{{Mode: FusionWeights}, ParseFusion(FusionRRF, DefaultRRFK)} {
		if f.MeetsEvidenceThreshold(1, 0) {
			t.Errorf("%s: answered with no candidates", f.Mode)
		}
	}
	if MeetsEvidenceThreshold(1, 0) {
		t.Error("weights: answered with no candidates")
	}
}
