package portability

import (
	"fmt"
	"io"
	"strings"
	"time"
)

// Front matter is the format's one footgun (docs/api/export-format.md §3), so
// the rules here are deliberately paranoid:
//
//   - every scalar is double-quoted, so a title of "no", "123" or "true"
//     round-trips as the string it is rather than as a boolean or a number;
//   - escaping is unconditional rather than applied only when a value "looks"
//     like it needs it;
//   - a missing value is written as "" rather than omitted, so a reader may
//     rely on every key being present.
//
// The front matter is hand-written rather than produced by a YAML marshaller
// for one reason: the output has to be byte-stable across library upgrades so
// that two exports of identical content produce identical checksums.

// yamlQuote renders s as a double-quoted YAML scalar.
func yamlQuote(s string) string {
	var b strings.Builder
	b.Grow(len(s) + 2)
	b.WriteByte('"')
	for _, r := range s {
		switch r {
		case '\\':
			b.WriteString(`\\`)
		case '"':
			b.WriteString(`\"`)
		case '\n':
			b.WriteString(`\n`)
		case '\r':
			b.WriteString(`\r`)
		case '\t':
			b.WriteString(`\t`)
		default:
			if r < 0x20 || r == 0x7f {
				fmt.Fprintf(&b, `\u%04X`, r)
				continue
			}
			b.WriteRune(r)
		}
	}
	b.WriteByte('"')
	return b.String()
}

// yamlList renders a flow sequence of quoted scalars; an empty list is "[]".
func yamlList(items []string) string {
	if len(items) == 0 {
		return "[]"
	}
	parts := make([]string, 0, len(items))
	for _, it := range items {
		parts = append(parts, yamlQuote(it))
	}
	return "[" + strings.Join(parts, ", ") + "]"
}

// rfc3339 renders a timestamp for front matter: RFC 3339 in UTC, second
// precision. Second precision is deliberate — it is what the format document
// promises, and a round trip that preserved nanoseconds would produce a
// different file for the same logical content.
func rfc3339(t time.Time) string {
	return t.UTC().Format("2006-01-02T15:04:05Z")
}

// rfc3339Ptr renders an optional timestamp as "" when absent.
func rfc3339Ptr(t *time.Time) string {
	if t == nil {
		return ""
	}
	return rfc3339(*t)
}

// WriteFrontMatter writes the YAML front-matter block for it, ending with the
// closing "---" and a blank line so the body may be written straight after.
func WriteFrontMatter(w io.Writer, it *ItemV2) error {
	owner := it.CreatedBy.Name
	if owner == "" {
		owner = it.CreatedBy.ID
	}
	lines := []string{
		"---",
		"id: " + yamlQuote(it.ID),
		"title: " + yamlQuote(it.Title),
		"created: " + yamlQuote(rfc3339(it.CreatedAt)),
		"updated: " + yamlQuote(rfc3339(it.UpdatedAt)),
		"tags: " + yamlList(it.Tags),
		"source_type: " + yamlQuote(it.SourceType),
		"source_url: " + yamlQuote(provenanceURL(it)),
		"author: " + yamlQuote(authorOf(it)),
		"visibility: " + yamlQuote(it.Visibility),
		"sensitivity: " + yamlQuote(it.Sensitivity),
		"space: " + yamlQuote(it.Space.Name),
		"owner: " + yamlQuote(owner),
		"---",
		"",
		"",
	}
	_, err := io.WriteString(w, strings.Join(lines, "\n"))
	return err
}

// provenanceURL is the item's source URL: the provenance record's url when the
// item was synced, else "". A URL kept only in provenance would be lost on
// read-back otherwise.
func provenanceURL(it *ItemV2) string {
	if it.Provenance != nil {
		return it.Provenance.URL
	}
	return ""
}

// authorOf prefers the provenance author (who wrote the source text) and
// falls back to whoever added it to Breno.
func authorOf(it *ItemV2) string {
	if it.Provenance != nil && it.Provenance.Author != "" {
		return it.Provenance.Author
	}
	if it.CreatedBy.Name != "" {
		return it.CreatedBy.Name
	}
	return it.CreatedBy.ID
}
