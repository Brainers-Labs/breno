package importer

import (
	"strconv"
	"strings"
	"time"
)

// frontMatter splits a Markdown document into its YAML front matter and its
// body, and returns the keys an importer cares about.
//
// This is deliberately not a YAML parser. Front matter in the wild is a flat
// map of scalars and string lists — tags, aliases, dates, a title — and a
// general parser would take on aliases, anchors and merge keys that nothing
// here reads, along with the failure modes that come with them. What it does
// handle: quoted and unquoted scalars, inline lists, block lists, comments, and
// CRLF. Anything it does not understand is left out rather than guessed at, and
// the body is returned whole either way, so an unparsed key costs metadata and
// never content.
func frontMatter(src string) (map[string]any, string) {
	src = stripBOM(src)
	body := src
	// Front matter opens with a "---" line at the very top. A leading blank
	// line means there is none: the delimiter has to be the first thing.
	if !strings.HasPrefix(src, "---\n") && !strings.HasPrefix(src, "---\r\n") {
		return nil, body
	}
	rest := src[strings.IndexByte(src, '\n')+1:]
	end := -1
	offset := 0
	for {
		nl := strings.IndexByte(rest[offset:], '\n')
		var line string
		var width int
		if nl < 0 {
			line = rest[offset:]
			width = len(rest) - offset
		} else {
			line = rest[offset : offset+nl]
			width = nl + 1
		}
		trimmed := strings.TrimRight(line, "\r")
		if trimmed == "---" || trimmed == "..." {
			end = offset
			body = rest[offset+width:]
			break
		}
		if nl < 0 {
			// No closing delimiter: this was not front matter after all.
			return nil, src
		}
		offset += width
	}
	if end < 0 {
		return nil, src
	}

	block := rest[:end]
	out := map[string]any{}
	lines := strings.Split(block, "\n")
	for i := 0; i < len(lines); i++ {
		line := strings.TrimRight(lines[i], "\r")
		if strings.TrimSpace(line) == "" || strings.HasPrefix(strings.TrimSpace(line), "#") {
			continue
		}
		// Only top-level keys: an indented line belongs to whatever came
		// before, and nothing here reads a nested value.
		if line[0] == ' ' || line[0] == '\t' || line[0] == '-' {
			continue
		}
		colon := strings.IndexByte(line, ':')
		if colon <= 0 {
			continue
		}
		key := strings.ToLower(strings.TrimSpace(line[:colon]))
		if key == "" || strings.ContainsAny(key, " \t") {
			continue
		}
		value := strings.TrimSpace(line[colon+1:])
		if value == "" {
			// A block list: the following lines that start with "-", at any
			// deeper indent, are the items.
			var items []string
			for j := i + 1; j < len(lines); j++ {
				next := strings.TrimRight(lines[j], "\r")
				t := strings.TrimSpace(next)
				if t == "" {
					continue
				}
				if !strings.HasPrefix(t, "-") {
					break
				}
				items = append(items, unquote(strings.TrimSpace(strings.TrimPrefix(t, "-"))))
				i = j
			}
			if len(items) > 0 {
				out[key] = items
			} else {
				out[key] = ""
			}
			continue
		}
		if strings.HasPrefix(value, "[") && strings.HasSuffix(value, "]") {
			out[key] = splitInlineList(value[1 : len(value)-1])
			continue
		}
		out[key] = unquote(stripComment(value))
	}
	return out, body
}

// stripComment removes a trailing " # comment" from an unquoted scalar.
func stripComment(v string) string {
	if strings.HasPrefix(v, `"`) || strings.HasPrefix(v, `'`) {
		return v
	}
	if i := strings.Index(v, " #"); i >= 0 {
		return strings.TrimSpace(v[:i])
	}
	return v
}

// unquote removes one layer of matching quotes.
func unquote(v string) string {
	v = strings.TrimSpace(v)
	if len(v) >= 2 {
		if (v[0] == '"' && v[len(v)-1] == '"') || (v[0] == '\'' && v[len(v)-1] == '\'') {
			inner := v[1 : len(v)-1]
			if v[0] == '"' {
				if s, err := strconv.Unquote(v); err == nil {
					return s
				}
			}
			return inner
		}
	}
	return v
}

// splitInlineList splits "[a, b, 'c']" into its items.
func splitInlineList(s string) []string {
	var out []string
	var cur strings.Builder
	var quote byte
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case quote != 0:
			if c == quote {
				quote = 0
			}
			cur.WriteByte(c)
		case c == '"' || c == '\'':
			quote = c
			cur.WriteByte(c)
		case c == ',':
			out = append(out, unquote(cur.String()))
			cur.Reset()
		default:
			cur.WriteByte(c)
		}
	}
	if strings.TrimSpace(cur.String()) != "" {
		out = append(out, unquote(cur.String()))
	}
	return out
}

// fmStrings reads a front-matter value that is a list of strings, accepting the
// scalar form too ("tags: idea" is one tag).
func fmStrings(fm map[string]any, keys ...string) []string {
	for _, k := range keys {
		v, ok := fm[k]
		if !ok {
			continue
		}
		switch t := v.(type) {
		case []string:
			return dedupeStrings(t)
		case string:
			if s := strings.TrimSpace(t); s != "" {
				// A comma-separated scalar is common enough to accept.
				return dedupeStrings(strings.Split(s, ","))
			}
		}
	}
	return nil
}

// fmString reads a scalar front-matter value.
func fmString(fm map[string]any, keys ...string) string {
	for _, k := range keys {
		if v, ok := fm[k]; ok {
			switch t := v.(type) {
			case string:
				return strings.TrimSpace(t)
			case []string:
				if len(t) > 0 {
					return strings.TrimSpace(t[0])
				}
			}
		}
	}
	return ""
}

// fmTime reads a front-matter date, accepting what tools actually write:
// "2024-01-02", "2024-01-02 15:04", RFC3339, and Obsidian's
// "2024-01-02T15:04:05.000Z". An unparsable value is no value.
func fmTime(fm map[string]any, keys ...string) time.Time {
	raw := fmString(fm, keys...)
	if raw == "" {
		return time.Time{}
	}
	return parseTime(raw)
}

// timeLayouts are tried in order. Anything with a date and no zone is read as
// UTC: guessing a local zone would make an import depend on where it ran.
var timeLayouts = []string{
	time.RFC3339Nano,
	time.RFC3339,
	"2006-01-02T15:04:05.999999999",
	"2006-01-02T15:04:05",
	"2006-01-02 15:04:05",
	"2006-01-02 15:04",
	"2006-01-02",
	"2006/01/02 15:04:05",
	"2006/01/02",
	"02-01-2006",
	time.RFC1123Z,
	time.RFC1123,
}

// parseTime reads a date in any of the layouts above, in UTC.
func parseTime(raw string) time.Time {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return time.Time{}
	}
	for _, layout := range timeLayouts {
		if t, err := time.Parse(layout, raw); err == nil {
			return t.UTC()
		}
	}
	// A bare Unix timestamp, in seconds or milliseconds.
	if n, err := strconv.ParseInt(raw, 10, 64); err == nil && n > 0 {
		if n > 1e12 {
			return time.UnixMilli(n).UTC()
		}
		return time.Unix(n, 0).UTC()
	}
	return time.Time{}
}
