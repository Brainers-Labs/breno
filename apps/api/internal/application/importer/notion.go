package importer

import (
	"encoding/csv"
	"fmt"
	"net/url"
	"path"
	"regexp"
	"sort"
	"strings"
)

// notionIDSuffix is the 32-hex page id Notion appends to every exported file
// and folder name: "Roadmap 1f2a3b4c5d6e7f8091a2b3c4d5e6f708.md".
var notionIDSuffix = regexp.MustCompile(`\s+[0-9a-fA-F]{32}$`)

// MaxNotionRowItems bounds the "one item per row" expansion of a small Notion
// database. A 40-row CRM export is 40 useful items; a 5,000-row one is a table
// and should stay a table.
const MaxNotionRowItems = 500

// MaxNotionRowsPerDatabase is how large a database may be and still be
// expanded into one item per row.
const MaxNotionRowsPerDatabase = 50

// ReadNotion reads a Notion "Export for Markdown & CSV" archive.
//
// The mapping choices:
//   - a page is one item, titled with the id suffix stripped;
//   - the exported folder hierarchy becomes a **collection** path, with each
//     folder's id suffix stripped too — Notion's folders are its page tree,
//     which is what a collection is;
//   - a database is one item holding the whole table (its CSV), because a
//     table is a unit of knowledge; when it is small enough to read row by
//     row, each row is also an item, so the rows are searchable individually;
//   - an attachment becomes its own file item, linked from the page that
//     embeds it.
func ReadNotion(fs FileSet) (*Archive, error) {
	a := &Archive{Format: FormatNotion}

	paths := make([]string, 0, len(fs))
	for p := range fs {
		paths = append(paths, p)
	}
	sort.Strings(paths)

	type pending struct{ item int }
	var pages []pending

	// Pages first: a wikilink-style reference resolves to a page, and every
	// page's item must exist before an attachment is linked from one.
	for _, p := range paths {
		if ignoredPath(p) || !isNotionPage(p) {
			continue
		}
		body, fm := splitMarkdown(fs[p])
		title := firstNonEmpty(fmString(fm, "title"), notionTitle(p))
		text := strings.TrimSpace(body)
		clipped := false
		if text, clipped = clipText(text); clipped {
			a.warn(title, "page was truncated to the %d-byte limit", MaxItemTextBytes)
		}
		item := Item{
			SourceKey:    "notion:" + p,
			SourceItemID: "notion:" + p,
			Title:        normaliseTitle(title),
			Text:         text,
			SourceType:   "import",
			CreatedAt:    fmTime(fm, "created", "created_time", "date"),
			UpdatedAt:    fmTime(fm, "updated", "last_edited_time", "modified"),
			Tags:         dedupeStrings(fmStrings(fm, "tags", "tag")),
		}
		if c := notionCollection(p); c != "" {
			item.Collections = []string{c}
		}
		a.Items = append(a.Items, item)
		pages = append(pages, pending{item: len(a.Items) - 1})
	}

	// Databases. Notion writes the view as "<Name> <id>.csv" and the complete
	// table as "<Name> <id>_all.csv"; when both are there the _all file is the
	// one to read, or every row the view happened to show would be imported a
	// second time.
	for _, p := range paths {
		if ignoredPath(p) || !isNotionDatabaseCSV(p) {
			continue
		}
		if !strings.HasSuffix(strings.ToLower(p), "_all.csv") {
			if _, hasAll := fs[strings.TrimSuffix(p, ".csv")+"_all.csv"]; hasAll {
				continue
			}
		}
		item, rows, err := notionDatabase(p, fs[p], notionTitle(p), notionCollection(p))
		if err != nil {
			a.warn(notionTitle(p), "database could not be read: %v", err)
			continue
		}
		a.Items = append(a.Items, item)
		if len(a.Items) >= 2*MaxMembers {
			return nil, fmt.Errorf("archive has too many items")
		}
		for _, r := range rows {
			a.Items = append(a.Items, r)
		}
		if len(a.Items) >= 2*MaxMembers {
			return nil, fmt.Errorf("archive has too many items")
		}
	}
	if len(a.Items) == 0 {
		return nil, fmt.Errorf("%w: no pages or databases found", ErrNotThisFormat)
	}

	// Attachments: any file that is neither a page nor a database, and that a
	// page embeds.
	byBasename := map[string]string{}
	for _, p := range paths {
		if !isNotionPage(p) && !isNotionDatabaseCSV(p) {
			byBasename[strings.ToLower(path.Base(p))] = p
		}
	}
	attachmentItem := map[string]string{}
	for _, pg := range pages {
		for _, ref := range attachmentRefs(a.Items[pg.item].Text) {
			target, ok := lookupBasename(byBasename, ref)
			if !ok {
				continue
			}
			key, done := attachmentItem[target]
			if !done {
				key = "notion:" + target
				attachmentItem[target] = key
				a.Items = append(a.Items, Item{
					SourceKey:        key,
					SourceItemID:     key,
					Title:            normaliseTitle(path.Base(target)),
					SourceType:       "file",
					OriginalFilename: path.Base(target),
					SizeBytes:        int64(len(fs[target])),
					File:             &File{Name: path.Base(target), Bytes: fs[target]},
				})
			}
			a.Items[pg.item].Links = append(a.Items[pg.item].Links, key)
		}
		a.Items[pg.item].Links = dedupeStrings(a.Items[pg.item].Links)
	}
	return a, nil
}

// isNotionPage reports whether a path is an exported Notion page.
func isNotionPage(p string) bool {
	if !isTextPath(p) {
		return false
	}
	// The export's own index files are not pages.
	base := strings.ToLower(path.Base(p))
	return base != "index.md" && base != "readme.md"
}

// isNotionDatabaseCSV reports whether a path is a database export. Notion
// writes both "<Name> <id>.csv" (the view) and "<Name> <id>_all.csv" (every
// row, including ones the view filtered out). The _all file wins where both
// exist, and only one of them is read.
func isNotionDatabaseCSV(p string) bool {
	if !strings.HasSuffix(strings.ToLower(p), ".csv") {
		return false
	}
	return !ignoredPath(p)
}

// notionTitle strips the id suffix from a file or folder name.
func notionTitle(p string) string {
	name := path.Base(p)
	name = strings.TrimSuffix(name, path.Ext(name))
	// Notion writes a database twice — "<Name> <id>.csv" for the view and
	// "<Name> <id>_all.csv" for every row, and the second one does not end in
	// the id. Taking the marker off first is what lets the id come off both,
	// so the table and its rows are titled "CRM", not "CRM 1f2a…_all".
	name = strings.TrimSuffix(name, "_all")
	return strings.TrimSpace(notionIDSuffix.ReplaceAllString(name, ""))
}

// notionCollection turns the exported folder hierarchy into a collection path,
// with every segment's id suffix stripped. The export root — Notion wraps
// everything in a "Export-<hash>" or workspace-name folder — is not part of it.
func notionCollection(p string) string {
	dir := path.Dir(p)
	if dir == "." || dir == "/" || dir == "" {
		return ""
	}
	segs := strings.Split(dir, "/")
	// Drop the export root, which is the first segment when one was used.
	if len(segs) > 1 {
		segs = segs[1:]
	} else if notionIDSuffix.MatchString(segs[0]) || strings.HasPrefix(strings.ToLower(segs[0]), "export-") {
		return ""
	}
	var out []string
	for _, s := range segs {
		s = strings.TrimSpace(notionIDSuffix.ReplaceAllString(s, ""))
		if s != "" {
			out = append(out, s)
		}
	}
	return strings.Join(out, "/")
}

// notionDatabase turns one CSV export into a table item and, when it is small
// enough, one item per row.
func notionDatabase(p string, data []byte, title, collection string) (Item, []Item, error) {
	// A table longer than the per-item limit is truncated for the item; the
	// rows below are read from the original bytes regardless, so a huge table
	// still yields its rows.
	text, _ := clipText(string(data))
	table := Item{
		SourceKey:    "notion:" + p + "#table",
		SourceItemID: "notion:" + p + "#table",
		Title:        normaliseTitle(title + " (table)"),
		Text:         text,
		SourceType:   "import",
	}
	if collection != "" {
		table.Collections = []string{collection}
	}

	r, err := csv.NewReader(strings.NewReader(string(data))).ReadAll()
	if err != nil {
		// A table that does not parse is still an item: its text is what
		// Notion wrote, and the reader is free to see it.
		return table, nil, nil
	}
	if len(r) < 2 || len(r)-1 > MaxNotionRowsPerDatabase {
		return table, nil, nil
	}
	header := r[0]
	rows := make([]Item, 0, len(r)-1)
	for i, row := range r[1:] {
		if len(rows) >= MaxNotionRowItems {
			break
		}
		var b strings.Builder
		label := ""
		for j, cell := range row {
			cell = strings.TrimSpace(cell)
			if cell == "" {
				continue
			}
			key := fmt.Sprintf("column %d", j+1)
			if j < len(header) && strings.TrimSpace(header[j]) != "" {
				key = strings.TrimSpace(header[j])
			}
			if label == "" {
				label = cell
			}
			fmt.Fprintf(&b, "%s: %s\n", key, cell)
		}
		if b.Len() == 0 {
			continue
		}
		rowItem := Item{
			SourceKey:    fmt.Sprintf("notion:%s#row/%d", p, i+1),
			SourceItemID: fmt.Sprintf("notion:%s#row/%d", p, i+1),
			Title:        normaliseTitle(title + " — " + label),
			Text:         b.String(),
			SourceType:   "import",
		}
		if collection != "" {
			rowItem.Collections = []string{collection}
		}
		rows = append(rows, rowItem)
	}
	return table, rows, nil
}

// lookupBasename finds a file by its URL-decoded basename, which is how Notion
// writes an attachment reference.
func lookupBasename(idx map[string]string, ref string) (string, bool) {
	ref = strings.TrimPrefix(ref, "./")
	if dec, err := url.PathUnescape(ref); err == nil {
		ref = dec
	}
	name := strings.ToLower(path.Base(ref))
	p, ok := idx[name]
	return p, ok
}
