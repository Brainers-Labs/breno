package eval

import (
	"context"
	"hash/fnv"
	"math"
	"strings"
	"unicode"

	"company-brain/api/internal/domain/search"
)

// Dimensions matches the pgvector column every provider writes to
// (infrastructure/search.embeddingDimensions); an eval vector of another size
// cannot be stored next to a real one.
const Dimensions = 1024

// DeterministicEmbedder turns text into a fixed vector without a network call,
// so the retrieval eval runs in CI with no API key and gives the same numbers
// on every machine.
//
// It is a hashed bag of words with word bigrams, L2-normalised: two texts with
// overlapping vocabulary get a high cosine similarity and a shared phrase
// pushes it higher. That is deliberately weaker than a real embedding model —
// it matches on words, not on meaning — which is exactly why the gate it feeds
// is stated for the deterministic run, and why the same golden set runs nightly
// against the real provider and is recorded separately. It must never be
// selected by bootstrap: an embedding is a retrieval input, and a stand-in that
// silently replaced the real one would degrade every answer while looking
// healthy.
type DeterministicEmbedder struct{}

func NewDeterministicEmbedder() *DeterministicEmbedder { return &DeterministicEmbedder{} }

func (e *DeterministicEmbedder) GenerateEmbedding(_ context.Context, text string) ([]float64, error) {
	return e.Vector(text), nil
}

func (e *DeterministicEmbedder) Name() string    { return "deterministic-bow" }
func (e *DeterministicEmbedder) Version() string { return "v1" }
func (e *DeterministicEmbedder) Dimensions() int { return Dimensions }

// bigramWeight is how much a repeated word pair counts against a single word.
// Below 1 so a shared phrase sharpens a match without letting word order
// outweigh actual shared vocabulary.
const bigramWeight = 0.5

// Vector is GenerateEmbedding without the context, for seeding a corpus.
func (e *DeterministicEmbedder) Vector(text string) []float64 {
	vec := make([]float64, Dimensions)
	tokens := Tokenize(text)
	for i, tok := range tokens {
		vec[hashToken(tok)%Dimensions]++
		if i > 0 {
			vec[hashToken(tokens[i-1]+" "+tok)%Dimensions] += bigramWeight
		}
	}
	var norm float64
	for _, v := range vec {
		norm += v * v
	}
	if norm == 0 {
		// An empty text has no direction. Returning a zero vector would make
		// cosine distance NaN; a fixed unit vector keeps it comparable and
		// scores it as dissimilar to everything.
		vec[0] = 1
		return vec
	}
	norm = math.Sqrt(norm)
	for i := range vec {
		vec[i] /= norm
	}
	return vec
}

// Tokenize lowercases and splits on anything that is not a letter or digit.
// Single characters are dropped: they carry almost no signal and every corpus
// is full of them.
func Tokenize(text string) []string {
	fields := strings.FieldsFunc(strings.ToLower(text), func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r)
	})
	out := fields[:0]
	for _, f := range fields {
		if len([]rune(f)) > 1 {
			out = append(out, f)
		}
	}
	return out
}

func hashToken(tok string) uint32 {
	h := fnv.New32a()
	_, _ = h.Write([]byte(tok))
	return h.Sum32()
}

// Compile-time proof that the instrument satisfies the real provider contract.
var _ search.EmbeddingProvider = (*DeterministicEmbedder)(nil)
