package search

// EvidenceThreshold is the minimum best-candidate score below which the RAG
// pipeline refuses to answer ("insufficient information") rather than risk an
// ungrounded response. Exported so the evaluation harness (H3.2) exercises the
// exact production guard.
const EvidenceThreshold = 0.35

// MeetsEvidenceThreshold reports whether the retrieved evidence is strong
// enough to attempt an answer.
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

func MeetsEvidenceThreshold(bestScore float64, candidateCount int) bool {
	return candidateCount > 0 && bestScore >= EvidenceThreshold
}
