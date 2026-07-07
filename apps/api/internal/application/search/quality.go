package search

// EvidenceThreshold is the minimum best-candidate score below which the RAG
// pipeline refuses to answer ("insufficient information") rather than risk an
// ungrounded response. Exported so the evaluation harness (H3.2) exercises the
// exact production guard.
const EvidenceThreshold = 0.35

// MeetsEvidenceThreshold reports whether the retrieved evidence is strong
// enough to attempt an answer.
func MeetsEvidenceThreshold(bestScore float64, candidateCount int) bool {
	return candidateCount > 0 && bestScore >= EvidenceThreshold
}
