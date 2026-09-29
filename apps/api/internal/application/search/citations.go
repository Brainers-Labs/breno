package search

import (
	"regexp"
	"strings"

	"company-brain/api/internal/domain/search"
)

var (
	citationPattern = regexp.MustCompile(`\s?\[Chunk ID:\s*([^\]]*)\]`)
	// "[long_term memory]", "[memory]", "[working memory, confidence 0.8]":
	// labels a model copies from the memory section instead of citing.
	memoryLabelPattern = regexp.MustCompile(`(?i)\s?\[(?:[a-z_]+ )?memory(?:[,:][^\]]*)?\]`)
	// "[What the workspace remembers]", "[Decisions: …]", "[Changes: …]":
	// the context packet's section names, which models echo as sources.
	// A fact line quoted back in brackets: "[Policy B … (true since Jul 1, 2026)]".
	quotedFactPattern  = regexp.MustCompile(`\s?\[[^\[\]]*\((?:true since|true from|your correction|remembered)[^\[\]]*\)\]`)
	packetLabelPattern = regexp.MustCompile(`(?i)\s?\[(?:what the workspace remembers|(?:current |remembered )?facts?|decisions?|changes|later versions|disputed facts)(?:[:\s][^\]]*)?\]`)
)

// stripUnknownCitations removes [Chunk ID: X] markers whose X is not a chunk
// the model was actually given. Memory and graph lines carry no chunk id, and
// models asked to cite every claim invent ones like "long_term memory" — those
// would render as broken citations on every client.
func stripUnknownCitations(answer string, included []*search.RetrievalCandidate) string {
	known := make(map[string]bool, len(included))
	for _, c := range included {
		known[c.ChunkID] = true
	}
	answer = memoryLabelPattern.ReplaceAllString(answer, "")
	answer = packetLabelPattern.ReplaceAllString(answer, "")
	answer = quotedFactPattern.ReplaceAllString(answer, "")
	return citationPattern.ReplaceAllStringFunc(answer, func(m string) string {
		id := strings.TrimSpace(citationPattern.FindStringSubmatch(m)[1])
		if known[id] {
			return m
		}
		return ""
	})
}
