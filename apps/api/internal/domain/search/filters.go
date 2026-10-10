package search

import (
	"fmt"
	"strings"
)

// SQLClause renders the filters as an AND-ed SQL fragment over the `documents`
// alias, appending the arguments it needs. It lives in the domain because both
// the retriever arms (application/search) and the vector search
// (infrastructure/search) must render it identically — a filter honoured by
// one retrieval path and quietly ignored by another is the failure mode that
// makes "filtered search" untrustworthy.
//
// nextArg is the first free $n. The returned fragment continues from the
// returned nextArg; a nil or empty filter returns an empty fragment and
// nextArg unchanged.
//
// Values are always bound, never interpolated.
func (f *Filters) SQLClause(alias string, nextArg int) (string, []any, int) {
	if f.IsZero() {
		return "", nil, nextArg
	}

	var clauses []string
	var args []any
	arg := func(v any) string {
		args = append(args, v)
		s := fmt.Sprintf("$%d", nextArg)
		nextArg++
		return s
	}

	if len(f.SpaceIDs) > 0 {
		// Commons (space_id IS NULL) is not a space, so it is not swept in by
		// asking for spaces: filtering to a space means that space.
		clauses = append(clauses, alias+".space_id = ANY("+arg(f.SpaceIDs)+"::uuid[])")
	}
	if len(f.SourceProviders) > 0 {
		clauses = append(clauses, alias+".source_provider = ANY("+arg(f.SourceProviders)+"::text[])")
	}
	if len(f.SourceTypes) > 0 {
		clauses = append(clauses, alias+".source_type = ANY("+arg(f.SourceTypes)+"::text[])")
	}
	if len(f.MimeTypes) > 0 {
		clauses = append(clauses, alias+".mime_type = ANY("+arg(f.MimeTypes)+"::text[])")
	}
	if len(f.Tags) > 0 {
		// Containment, not overlap: asking for two tags means items carrying
		// both. `&&` would widen a two-tag filter into a union.
		clauses = append(clauses, alias+".tags @> "+arg(f.Tags)+"::text[]")
	}
	if len(f.OwnerIDs) > 0 {
		clauses = append(clauses, alias+".created_by = ANY("+arg(f.OwnerIDs)+"::uuid[])")
	}
	if len(f.Visibility) > 0 {
		clauses = append(clauses, alias+".visibility = ANY("+arg(f.Visibility)+"::text[])")
	}
	// Dates land on the source's own timestamp when there is one: "last week"
	// means when the document was written or changed upstream, not when Breno
	// happened to ingest it. Items with no provenance fall back to created_at.
	if f.DateFrom != nil {
		clauses = append(clauses, "COALESCE("+alias+".source_updated_at, "+alias+".created_at) >= "+arg(*f.DateFrom))
	}
	if f.DateTo != nil {
		clauses = append(clauses, "COALESCE("+alias+".source_updated_at, "+alias+".created_at) <= "+arg(*f.DateTo))
	}

	return " AND " + strings.Join(clauses, " AND "), args, nextArg
}
