package search

// EvidenceThreshold is the minimum best-candidate score below which the RAG
// pipeline refuses to answer ("insufficient information") rather than risk an
// ungrounded response. It is stated in the units the *weights* fusion produces
// — the 0..1 blend in RankingService.applyScore — and is the floor the H3.2
// scorecard pins. Under reciprocal-rank fusion the same number means nothing
// (see Fusion.EvidenceFloor) and the fusion-aware method below is what the
// answer path consults.
const EvidenceThreshold = 0.35

// MemoryEvidenceScore is the answerability score granted by strong memory
// recall (P3): above the refusal threshold — memory-only questions are
// answerable — but below a good document match, so primary evidence always
// outranks it.
const MemoryEvidenceScore = 0.55

// CatalogEvidenceScore is the answerability granted by the library catalog
// (PE): questions about the collection itself ("what have I saved?") have no
// chunk to retrieve, and refusing them made the personal assistant useless
// for its own library. Lowest of the three floors — real evidence and memory
// both outrank a listing.
const CatalogEvidenceScore = 0.45

// WebEvidenceScore is the answerability granted by live web search results
// (Phase 2): enough to answer a "web"/"both" ask with no document match at
// all, but external and unverified relative to the org's own knowledge —
// lowest of the four floors.
const WebEvidenceScore = 0.40

// EvidenceFloor is the best-score floor this fusion's numbers are compared
// against. The two modes do not share a scale and must not share a floor: the
// weights blend is an absolute 0..1 relevance, whereas reciprocal-rank fusion
// deliberately discards magnitude, so its scores are sums of 1/(k+rank) whose
// range depends on k and on how many arms ran.
func (f Fusion) EvidenceFloor() float64 {
	if f.UsesRRF() {
		return rrfAgreementFloor(f.K)
	}
	return EvidenceThreshold
}

// rrfAgreementFloor is the RRF scale's refusal floor: 2/(k+1), the score a
// chunk earns when two arms both rank it first.
//
// The natural reading of an RRF score is "how many arms found this, and how
// near their tops" — it carries no notion of how *relevant* the match is, only
// of agreement. So the floor has to be stated in agreements, and 2 is the
// smallest one that is not degenerate: one arm's top hit scores 1/(k+1), and
// measured against the eval corpus a floor there answers every question,
// answerable or not (a single lexical arm matching a common word is enough).
// At 2/(k+1) a chunk only one arm retrieved cannot answer, while two
// independent retrievers agreeing at the top does.
//
// This is a *different* trade from the weights floor, not a better one, and
// 8D measured both: on the golden set the weights floor answers 26 of 48
// answerable questions and clears 2 of 7 unanswerable ones, this one answers
// 22 and clears 1. Guard accuracy 0.56 against 0.51 — which is why weights is
// the shipped default (see docs/baselines/retrieval-quality.md).
func rrfAgreementFloor(k float64) float64 {
	if k <= 0 {
		k = DefaultRRFK
	}
	return 2 / (k + 1)
}

// MeetsEvidenceThreshold reports whether the retrieved evidence is strong
// enough to attempt an answer, on the weights scale (EvidenceThreshold). Used
// by the H3.2 scorecard, which fixes that constant; the answer path uses the
// fusion-aware method below, because a floor only means something in the units
// the fusion actually produced.
func MeetsEvidenceThreshold(bestScore float64, candidateCount int) bool {
	return candidateCount > 0 && bestScore >= EvidenceThreshold
}

// MeetsEvidenceThreshold reports whether the retrieved evidence is strong
// enough to attempt an answer under this fusion.
//
// Without it, switching SEARCH_FUSION to rrf silently changed the product's
// behaviour rather than its ranking: RRF scores land near 0.03, so the fixed
// 0.35 floor refused every question and Breno stopped answering at all — an
// outage that looks like a working refusal.
func (f Fusion) MeetsEvidenceThreshold(bestScore float64, candidateCount int) bool {
	return candidateCount > 0 && bestScore >= f.EvidenceFloor()
}
