package search

import (
	"context"
	"fmt"
	"strings"
	"unicode"

	"company-brain/api/internal/domain/search"
	"company-brain/api/internal/governance/access"
	"company-brain/api/internal/infrastructure/database/postgres"
)

// KeywordRetriever is the lexical arm: Postgres full-text over the indexed
// text, ranked by ts_rank_cd, with a trigram fallback for the identifiers
// full-text cannot see.
//
// It replaced `extracted_text ILIKE '%<whole question>%'` with a flat 0.80,
// which matched only a verbatim question, ranked every match identically, and
// told the ranking service nothing about which passage was the better one.
type KeywordRetriever struct {
	client *postgres.Client
}

func NewKeywordRetriever(client *postgres.Client) *KeywordRetriever {
	return &KeywordRetriever{client: client}
}

func (r *KeywordRetriever) Retrieve(ctx context.Context, sq *search.StructuredQuery) ([]*search.RetrievalCandidate, error) {
	stmt, args := keywordStatement(sq, callerOf(sq))

	rows, err := r.client.Pool.Query(ctx, stmt, args...)
	if err != nil {
		return nil, fmt.Errorf("failed keyword retrieval: %w", err)
	}
	defer rows.Close()

	var candidates []*search.RetrievalCandidate
	for rows.Next() {
		var chunkID, docID, text string
		var score, confidence float64
		if err := rows.Scan(&chunkID, &docID, &text, &score, &confidence); err != nil {
			return nil, err
		}

		candidates = append(candidates, &search.RetrievalCandidate{
			ChunkID:         chunkID,
			DocumentID:      docID,
			Text:            text,
			Method:          "KEYWORD",
			KeywordScore:    score,
			ConfidenceScore: confidence,
			FinalScore:      score,
		})
	}
	return candidates, rows.Err()
}

// columnSentinel marks where identifierClause should name a column.
const columnSentinel = "@@col@@"

// identifierMatchScore is the score a row gets when the query's identifier
// appears in it verbatim but full-text search cannot rank it. Any positive
// value keeps the row alive past `score > 0`; the magnitude is a first cut —
// 8C's reciprocal-rank fusion scores by the position an arm put a row in
// rather than by the number, which makes this constant stop mattering.
const identifierMatchScore = 0.5

// keywordStatement renders the lexical query and its arguments.
//
// Two shapes of match, unioned:
//
//   - the chunk arm, over evidence_chunk_embeddings — the same unit the
//     semantic arm reads, so a keyword hit and a vector hit describe the same
//     passage and fuse into one candidate (migration 098 indexed it);
//   - the evidence arm, for rows that were never chunked (no embedding
//     provider configured, or indexing failed part-way). Without it a document
//     that ingestion stored but never indexed would be invisible to lexical
//     search, which is the arm that must never depend on the AI stack.
//
// Two queries over the same text, because a question is not a query:
//
//   - q.ts is websearch_to_tsquery's reading of what the user typed — AND of
//     the terms, with quoted phrases and `or` honoured. It is the precise one
//     and it is what should win when it matches.
//   - q.ts_any ORs the query's lexemes, and it is what the arm matches on. A
//     natural-language question ("what are the stages of the engineering
//     interview loop?") almost never has every one of its terms in the
//     document that answers it — "stages" is the asker's word, the document
//     says "rounds" — so an AND match returns nothing for the document that
//     answers the question and, worse, returns some *other* document that
//     happens to contain more of the common words. OR-ing the terms restores
//     the document with three of the four content words, and ts_rank_cd's
//     cover density then ranks it above one that shares only a common term.
//
// Scoring: ts_rank_cd's normalisation flag 32 is rank/(rank+1), which folds
// the unbounded cover-density rank into 0..1 — the same range as the semantic
// arm's cosine similarity, so neither arm wins by having a bigger number. For
// each column the two queries are folded with greatest(), and a title match is
// folded in the same way: a title says what a document is about, and it is
// short enough that its rank usually beats the body's.
//
// Placeholders: $1 org, $2 query, $3/$4 the read rule, the filter arguments,
// the identifier patterns, then the limit. The filter and identifier fragments
// are rendered once and spliced into both halves of the union, so both halves
// bind the same values in the same positions.
func keywordStatement(sq *search.StructuredQuery, caller access.Caller) (string, []any) {
	// $1 org and $2 query are written literally in the SQL below; $3 is the
	// OR query rendered in Go; the read rule's two placeholders and everything
	// after them are numbered here because the fragments that follow have to
	// continue from them.
	const (
		anyArg   = 3
		userArg  = 4
		rolesArg = 5
		firstArg = 6
	)

	filterClause, filterArgs, next := sq.Filters.SQLClause("d", firstArg)

	patterns := identifierPatterns(sq.OriginalQuery)
	identTemplate, identArgs, next := identifierClause(patterns, next)
	chunkIdents := strings.ReplaceAll(identTemplate, columnSentinel, "ce.chunk_text")
	evidenceIdents := strings.ReplaceAll(identTemplate, columnSentinel, "e.extracted_text")

	chunkScore := scoreExpr(chunkIdents,
		"greatest("+rankExpr("ce.chunk_tsv")+", "+rankExpr("d.title_tsv")+")")
	evidenceScore := scoreExpr(evidenceIdents,
		"greatest("+rankExpr("e.text_tsv")+", "+rankExpr("d.title_tsv")+")")

	readRule := access.DocReadPredicate("d", userArg, rolesArg)

	sql := `
	WITH q AS (
		SELECT
			websearch_to_tsquery('simple', $2) AS ts,
			-- ts_any is rendered in Go (contentTermsQuery): OR-ing the terms is
			-- what makes a natural-language question find its document at all,
			-- and dropping the function words is what stops every long document
			-- in the corpus from matching all of them. An empty rendering falls
			-- back to the precise query.
			CASE WHEN $3 = '' THEN websearch_to_tsquery('simple', $2) ELSE to_tsquery('simple', $3) END AS ts_any
	)
	SELECT chunk_id, document_id, text, score, confidence FROM (
		SELECT
			e.id AS chunk_id,
			e.doc_id AS document_id,
			ce.chunk_text AS text,
			` + chunkScore + ` AS score,
			e.confidence_score AS confidence
		FROM evidence_chunk_embeddings ce
		JOIN evidence e ON ce.evidence_id = e.id
		JOIN documents d ON e.doc_id = d.id
		CROSS JOIN q
		WHERE d.deleted_at IS NULL
		  AND d.org_id = $1
		  AND (ce.chunk_tsv @@ q.ts_any OR d.title_tsv @@ q.ts_any OR ` + chunkIdents + `)
		  AND ` + readRule + `
		  ` + filterClause + `
		UNION ALL
		SELECT
			e.id AS chunk_id,
			e.doc_id AS document_id,
			e.extracted_text AS text,
			` + evidenceScore + ` AS score,
			e.confidence_score AS confidence
		FROM evidence e
		JOIN documents d ON e.doc_id = d.id
		CROSS JOIN q
		WHERE d.deleted_at IS NULL
		  AND d.org_id = $1
		  AND NOT EXISTS (SELECT 1 FROM evidence_chunk_embeddings ce WHERE ce.evidence_id = e.id)
		  AND (e.text_tsv @@ q.ts_any OR d.title_tsv @@ q.ts_any OR ` + evidenceIdents + `)
		  AND ` + readRule + `
		  ` + filterClause + `
	) hits
	WHERE score > 0
	ORDER BY score DESC, length(text) ASC
	LIMIT ` + fmt.Sprintf("$%d", next)

	args := []any{sq.OrgID, sq.OriginalQuery, contentTermsQuery(sq.OriginalQuery), caller.UserArg(), caller.RolesArg()}
	args = append(args, filterArgs...)
	args = append(args, identArgs...)
	args = append(args, sq.Limit)
	return sql, args
}

// rankExpr is the full-text score for one column: the better of what the
// precise query and the OR query think of it, both normalised to 0..1.
//
// Flag 32 alone (rank/(rank+1)), deliberately without flag 1: dividing by
// document length as well was tried against the eval corpus and cost more than
// it bought — hit@3 fell from 83% to 73%, because the corpus's documents are all
// of a similar size and the division mainly demoted the answering passage
// relative to shorter, less relevant ones. Recorded in docs/baselines.
func rankExpr(column string) string {
	return fmt.Sprintf("greatest(ts_rank_cd(%s, q.ts, 32), ts_rank_cd(%s, q.ts_any, 32))", column, column)
}

// contentTermsQuery renders the query's content words as an OR tsquery, e.g.
// `'stages' | 'engineering' | 'interview' | 'loop'`.
//
// Two filters, both of which the ranking depends on. Terms shorter than three
// characters and English function words are dropped: with the `simple`
// configuration there is no stopword list and no IDF, so "what", "are" and
// "the" count for as much as "stages", and a long document that merely contains
// them outranks the short one that answers the question. Bare numbers are
// dropped for the same reason ("2026" is in a third of the corpus) — identifiers
// get a trigram probe instead, which is what actually matches them.
//
// The stopword list is English, so a query in another language keeps all of its
// terms, which is the multilingual-safe degradation: `simple` is already the
// config being matched against, and over-keeping terms only costs precision,
// whereas stemming or a language config would break on every language at once.
func contentTermsQuery(query string) string {
	seen := make(map[string]bool)
	var terms []string
	for _, raw := range strings.FieldsFunc(strings.ToLower(query), func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r)
	}) {
		if len(raw) < 3 || seen[raw] || stopwords[raw] || !strings.ContainsFunc(raw, unicode.IsLetter) {
			continue
		}
		seen[raw] = true
		terms = append(terms, "'"+strings.ReplaceAll(raw, "'", "''")+"'")
	}
	return strings.Join(terms, " | ")
}

// stopwords are the English function words dropped from the OR query. Modest on
// purpose: it holds the words a question is built out of and nothing that could
// carry a document's subject.
var stopwords = map[string]bool{
	"about": true, "after": true, "all": true, "also": true, "and": true, "any": true,
	"are": true, "because": true, "been": true, "before": true, "being": true, "between": true,
	"both": true, "but": true, "can": true, "could": true, "did": true, "does": true,
	"doing": true, "done": true, "during": true, "each": true, "for": true, "from": true,
	"had": true, "has": true, "have": true, "how": true, "into": true, "its": true,
	"just": true, "many": true, "more": true, "most": true, "much": true, "must": true,
	"not": true, "now": true, "off": true, "only": true, "other": true, "our": true,
	"out": true, "over": true, "own": true, "per": true, "same": true, "should": true,
	"some": true, "such": true, "than": true, "that": true, "the": true, "their": true,
	"them": true, "then": true, "there": true, "these": true, "they": true, "this": true,
	"those": true, "through": true, "under": true, "very": true, "was": true, "were": true,
	"what": true, "when": true, "where": true, "which": true, "while": true, "who": true,
	"why": true, "will": true, "with": true, "would": true, "you": true, "your": true,
}

// scoreExpr wraps the ts_rank_cd expression so that a row containing one of the
// query's identifiers can never score zero. Without the floor the trigram
// fallback would find the row and then hand the ranking service a 0, which the
// `score > 0` filter below would drop — the fallback would exist and do
// nothing. The floor lifts only rows whose own text contains the identifier,
// so it reorders toward what the user literally typed and never invents a
// match; it is `FALSE` (leaving the rank untouched) when the query carried no
// identifier at all.
func scoreExpr(identifierMatch, rank string) string {
	return fmt.Sprintf("CASE WHEN %s THEN greatest(%s, %v) ELSE %s END", identifierMatch, rank, identifierMatchScore, rank)
}

// identifierClause renders one `column ILIKE $n` per pattern, OR-ed, with the
// column left as a sentinel for the caller to name — the same clause text and
// the same placeholders are spliced into both halves of the union, so the
// arguments are collected exactly once. FALSE when there is nothing
// identifier-shaped in the query, which keeps the call site free of a branch.
//
// Spelled per pattern rather than as `ILIKE ANY($n::text[])` so the planner can
// use the trigram index; an array comparison is opaque to it.
func identifierClause(patterns []string, startArg int) (clause string, args []any, next int) {
	if len(patterns) == 0 {
		return "FALSE", nil, startArg
	}
	parts := make([]string, 0, len(patterns))
	for i, p := range patterns {
		parts = append(parts, fmt.Sprintf("%s ILIKE $%d", columnSentinel, startArg+i))
		args = append(args, p)
	}
	return "(" + strings.Join(parts, " OR ") + ")", args, startArg + len(patterns)
}

// identifierPatterns picks the tokens worth a trigram probe: codes, ticket
// numbers, versions and filenames. Full-text search mishandles them — Postgres
// reads `INC-4471` as the two lexemes `inc` and `-4471`, so a search for
// `4471` matches nothing, and `zebra-12` is a prefix a tsvector has no way to
// express. Ordinary prose yields nothing here and pays nothing.
//
// A token qualifies when it carries a digit and is either mixed
// (letters/separators alongside the digits, as in `INC-4471`, `zebra-123`,
// `v2.1`) or a short bare number (`4471`). Bare numbers longer than seven
// digits are dropped — at that length it is a hash or a phone number, and a
// hash carries letters anyway. A sentence that merely mentions a year
// (`Q3 2024`) does floor rows containing `2024`, which reorders toward
// documents that literally say 2024 — for a question that named that year,
// that is the intended reading rather than an accident.
func identifierPatterns(query string) []string {
	const separators = "-_./@#:"
	const letters = "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ"
	const maxBareNumber = 7

	var out []string
	for _, raw := range strings.FieldsFunc(query, func(r rune) bool {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9':
			return false
		case strings.ContainsRune(separators, r):
			return false
		}
		return true
	}) {
		// A trailing period ("next week.") is punctuation, not part of a code.
		tok := strings.Trim(raw, separators)
		if len(tok) < 2 || len(tok) > 64 || !strings.ContainsAny(tok, "0123456789") {
			continue
		}
		if !strings.ContainsAny(tok, letters+separators) && len(tok) > maxBareNumber {
			continue
		}
		out = append(out, "%"+tok+"%")
		if len(out) == 8 {
			break
		}
	}
	return out
}
