package search

import (
	"company-brain/api/internal/domain/search"
	"context"
	"regexp"
	"strings"
)

type QueryAnalyzer struct{}

func NewQueryAnalyzer() *QueryAnalyzer {
	return &QueryAnalyzer{}
}

func (a *QueryAnalyzer) Analyze(ctx context.Context, query string) (*search.StructuredQuery, error) {
	sq := &search.StructuredQuery{
		OriginalQuery: query,
		SearchMode:    "AUTO",
		Metadata:      make(map[string]string),
		Entities:      []string{},
	}

	orgRegex := regexp.MustCompile(`(?i)(?:in|for|at)\s+([a-zA-Z0-9_\-\s]+)(?:corp|inc|ltd|co)`)
	if matches := orgRegex.FindStringSubmatch(query); len(matches) > 1 {
		orgName := strings.TrimSpace(matches[1])
		sq.Metadata["organization"] = orgName
		sq.Entities = append(sq.Entities, strings.ToUpper(orgName))
	}

	docRegex := regexp.MustCompile(`(?i)(?:document|file|pdf|doc)\s+([a-zA-Z0-9_\-\.]+)(?:\.pdf|\.txt|\.docx)?`)
	if matches := docRegex.FindStringSubmatch(query); len(matches) > 1 {
		sq.Metadata["filename"] = strings.TrimSpace(matches[1])
	}

	words := strings.Fields(query)
	for _, word := range words {
		cleaned := strings.Trim(word, `.,;:()?!"'`)
		if len(cleaned) > 2 && cleaned[0] >= 'A' && cleaned[0] <= 'Z' {
			sq.Entities = append(sq.Entities, strings.ToUpper(cleaned))
		}
	}

	sq.Limit = 15

	return sq, nil
}
