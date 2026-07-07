package search

import (
	"strconv"
	"strings"
)

// embeddingDimensions is the single source of truth for embedding vector
// length across providers and the pgvector column. The mock provider
// previously produced 1536-d vectors while GLM produced 1024-d, so mock and
// real embeddings could never be compared and the vector column had no fixed
// dimension. Standardized on GLM's native size.
const embeddingDimensions = 1024

// vectorLiteral formats a float slice as a pgvector text literal ("[a,b,c]")
// for binding to a ::vector parameter.
func vectorLiteral(v []float64) string {
	var b strings.Builder
	b.Grow(len(v) * 8)
	b.WriteByte('[')
	for i, f := range v {
		if i > 0 {
			b.WriteByte(',')
		}
		b.WriteString(strconv.FormatFloat(f, 'f', -1, 64))
	}
	b.WriteByte(']')
	return b.String()
}
