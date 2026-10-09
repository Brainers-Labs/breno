package importer

import (
	"fmt"
	"path"
	"regexp"
	"sort"
	"strings"
)

// FileSet is the input every non-Breno adapter reads: a flat map of
// archive-relative path to bytes. A vault ZIP and a handful of loose files the
// caller dragged in both become this, so an adapter never knows which it got.
type FileSet map[string][]byte

// FileSetFromZip turns an archive into a FileSet, skipping members that are
// oversized or path-hostile and reporting them.
func FileSetFromZip(r *Reader) FileSet {
	fs := make(FileSet, len(r.idx))
	for name := range r.idx {
		f := r.idx[name]
		if f.UncompressedSize64 > MaxMemberBytes {
			r.warnings = append(r.warnings, fmt.Sprintf("skipped %q: larger than %d bytes", name, MaxMemberBytes))
			continue
		}
		b, err := r.ReadAll(name)
		if err != nil {
			r.warnings = append(r.warnings, fmt.Sprintf("skipped %q: %v", name, err))
			continue
		}
		fs[name] = b
	}
	return fs
}

// textExtensions are the files a vault treats as notes.
var textExtensions = map[string]bool{
	".md": true, ".markdown": true, ".txt": true, ".mdx": true,
}

// ignoredDirs are the parts of a vault that are not knowledge. Reading them
// would import Obsidian's own bookkeeping as notes.
var ignoredDirs = []string{".obsidian/", ".trash/", ".git/", ".smart-env/", ".stfolder/"}

// wikilinkRe matches [[Target]], [[Target|label]] and [[Target#heading]].
var wikilinkRe = regexp.MustCompile(`\[\[([^\[\]|#]+)(?:#[^\[\]|]*)?(?:\|([^\[\]]*))?\]\]`)

// mdImageRe matches ![alt](path) inline image and file links.
var mdImageRe = regexp.MustCompile(`!\[[^\]]*\]\(([^)\s]+)(?:\s+"[^"]*")?\)`)

// tagRe matches an inline #tag, including nested ones like #project/acme.
var tagRe = regexp.MustCompile(`(?:^|[\s(])#([\p{L}\p{N}_][\p{L}\p{N}_\-/]*)`)

// fenceRe matches a fenced code block, which is not where tags or links live.
var fenceRe = regexp.MustCompile("(?s)```.*?```")

// ReadObsidian reads an Obsidian or plain Markdown vault.
//
// The mapping choices, made once rather than per file:
//   - a note is one item; its text is the body without front matter;
//   - the containing folder becomes a **collection** (not a tag), because a
//     folder is a place a note lives in and a tag is a thing it is about —
//     the vault's own distinction, kept;
//   - front-matter and inline tags both become tags;
//   - [[wikilinks]] become links between the imported items, resolved after
//     every note exists, and an alias resolves to the note that declares it;
//   - an attachment referenced by ![[…]] or ![](…) becomes its own file item,
//     linked from the note that references it — so its bytes are re-ingested
//     and its text extracted, rather than being lost inside a note.
func ReadObsidian(fs FileSet) (*Archive, error) {
	a := &Archive{Format: FormatObsidian}

	paths := make([]string, 0, len(fs))
	for p := range fs {
		paths = append(paths, p)
	}
	sort.Strings(paths)

	type pending struct {
		item   int // index into a.Items
		links  []string
		attach []string
	}
	var notes []pending
	// Every path that became an item, so an attachment reference can be
	// resolved to the item it produced.
	byPath := map[string]string{} // archive path -> SourceKey

	next := 0
	// Notes first: a wikilink target is a note, and a note's own item must
	// exist before an attachment can point at it.
	for _, p := range paths {
		if ignoredPath(p) || !isTextPath(p) {
			continue
		}
		body, fm := splitMarkdown(fs[p])
		title := firstNonEmpty(fmString(fm, "title"), titleFromPath(p))
		text := strings.TrimSpace(body)
		if text == "" && len(fm) == 0 {
			continue
		}
		clipped := false
		if text, clipped = clipText(text); clipped {
			a.warn(title, "note was truncated to the %d-byte limit", MaxItemTextBytes)
		}
		key := "obsidian:" + p
		byPath[p] = key
		item := Item{
			SourceKey:    key,
			SourceItemID: key,
			Title:        normaliseTitle(title),
			Text:         text,
			SourceType:   "import",
			CreatedAt:    fmTime(fm, "created", "date", "created_at"),
			UpdatedAt:    fmTime(fm, "updated", "modified", "updated_at", "last_modified"),
			Tags:         dedupeStrings(append(fmStrings(fm, "tags", "tag"), inlineTags(body)...)),
			Sensitivity:  fmString(fm, "sensitivity"),
			Visibility:   fmString(fm, "visibility"),
			SpaceName:    fmString(fm, "space"),
		}
		if c := collectionFor(p); c != "" {
			item.Collections = []string{c}
		}
		a.Items = append(a.Items, item)
		notes = append(notes, pending{
			item:   next,
			links:  wikilinkTargets(body),
			attach: attachmentRefs(body),
		})
		next++
	}
	if len(a.Items) == 0 {
		return nil, fmt.Errorf("%w: no Markdown notes found", ErrNotThisFormat)
	}

	// The resolution index: a note is reachable by its path, its basename and
	// any alias it declares.
	byName := map[string]string{}
	for _, p := range paths {
		key, ok := byPath[p]
		if !ok {
			continue
		}
		stem := strings.TrimSuffix(p, path.Ext(p))
		indexName(byName, stem, key)
		indexName(byName, path.Base(stem), key)
		_, fm := splitMarkdown(fs[p])
		for _, alias := range fmStrings(fm, "aliases", "alias") {
			indexName(byName, alias, key)
		}
	}

	// Attachments: a referenced non-note file becomes its own item.
	attachmentItem := map[string]string{} // archive path -> SourceKey
	for _, n := range notes {
		for _, ref := range n.attach {
			target, ok := resolveAttachment(fs, ref)
			if !ok {
				a.warn(a.Items[n.item].Title, "attachment %q was not in the vault", ref)
				continue
			}
			key, done := attachmentItem[target]
			if !done {
				key = "obsidian:" + target
				attachmentItem[target] = key
				byPath[target] = key
				if len(a.Items) >= 2*MaxMembers {
					return nil, fmt.Errorf("vault has too many attachments")
				}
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
			a.Items[n.item].Links = append(a.Items[n.item].Links, key)
		}
	}

	// Wikilinks, now that every note exists.
	for _, n := range notes {
		for _, target := range n.links {
			key, ok := resolveLink(byName, target)
			if !ok {
				// A link to a note that was not exported is a dangling link
				// in the vault itself, not an import failure.
				continue
			}
			if key == a.Items[n.item].SourceKey {
				continue // a note linking to itself is not a link
			}
			a.Items[n.item].Links = append(a.Items[n.item].Links, key)
		}
		a.Items[n.item].Links = dedupeStrings(a.Items[n.item].Links)
	}
	return a, nil
}

// splitMarkdown separates front matter from the body.
func splitMarkdown(b []byte) (string, map[string]any) {
	s := stripBOM(string(b))
	fm, body := frontMatter(s)
	return body, fm
}

// ignoredPath reports whether a vault path is bookkeeping rather than notes.
func ignoredPath(p string) bool {
	lower := strings.ToLower(p)
	for _, dir := range ignoredDirs {
		if strings.HasPrefix(lower, dir) || strings.Contains(lower, "/"+dir) {
			return true
		}
	}
	return strings.HasPrefix(path.Base(lower), ".")
}

func isTextPath(p string) bool { return textExtensions[strings.ToLower(path.Ext(p))] }

// titleFromPath is the note's name without its folder or extension: what
// Obsidian itself calls the note.
func titleFromPath(p string) string {
	stem := strings.TrimSuffix(path.Base(p), path.Ext(p))
	return strings.ReplaceAll(stem, "-", " ")
}

// collectionFor turns a note's folder into a collection name. The vault root
// is not a collection — a note at the top level belongs to none.
func collectionFor(p string) string {
	dir := path.Dir(p)
	if dir == "." || dir == "/" || dir == "" {
		return ""
	}
	// Obsidian's attachment folder and hidden folders are not knowledge.
	if ignoredPath(dir + "/") {
		return ""
	}
	return dir
}

// indexName adds one lookup name for a note.
func indexName(idx map[string]string, name, key string) {
	n := strings.ToLower(strings.TrimSpace(name))
	if n == "" {
		return
	}
	if _, taken := idx[n]; !taken {
		idx[n] = key
	}
}

// resolveLink finds the note a wikilink names.
func resolveLink(idx map[string]string, target string) (string, bool) {
	t := strings.ToLower(strings.TrimSpace(target))
	if t == "" {
		return "", false
	}
	if key, ok := idx[t]; ok {
		return key, true
	}
	// A link may carry a folder and an extension that the note's own title
	// does not, or omit a folder the note has.
	if key, ok := idx[strings.TrimSuffix(t, path.Ext(t))]; ok {
		return key, true
	}
	if key, ok := idx[path.Base(t)]; ok {
		return key, true
	}
	if key, ok := idx[strings.TrimSuffix(path.Base(t), path.Ext(t))]; ok {
		return key, true
	}
	return "", false
}

// resolveAttachment finds the file an attachment reference names, by exact
// path first and then by basename — the order Obsidian itself uses.
func resolveAttachment(fs FileSet, ref string) (string, bool) {
	ref = strings.TrimPrefix(ref, "./")
	if _, ok := fs[ref]; ok {
		return ref, true
	}
	base := strings.ToLower(path.Base(ref))
	var matches []string
	for p := range fs {
		if isTextPath(p) || ignoredPath(p) {
			continue
		}
		if strings.ToLower(path.Base(p)) == base {
			matches = append(matches, p)
		}
	}
	if len(matches) == 0 {
		return "", false
	}
	sort.Strings(matches)
	return matches[0], true
}

// wikilinkTargets lists the notes a body links to.
func wikilinkTargets(body string) []string {
	var out []string
	for _, m := range wikilinkRe.FindAllStringSubmatch(stripCode(body), -1) {
		out = append(out, strings.TrimSpace(m[1]))
	}
	return out
}

// attachmentRefs lists the files a body embeds: ![[…]] and ![](…).
func attachmentRefs(body string) []string {
	body = stripCode(body)
	var out []string
	for _, m := range wikilinkRe.FindAllStringSubmatch(body, -1) {
		// An embed is a wikilink with a leading "!".
		idx := strings.Index(body, m[0])
		if idx > 0 && body[idx-1] == '!' {
			out = append(out, strings.TrimSpace(m[1]))
		}
	}
	for _, m := range mdImageRe.FindAllStringSubmatch(body, -1) {
		ref := strings.TrimSpace(m[1])
		if strings.HasPrefix(ref, "http://") || strings.HasPrefix(ref, "https://") || strings.HasPrefix(ref, "data:") {
			continue
		}
		out = append(out, ref)
	}
	return dedupeStrings(out)
}

// inlineTags lists the #tags a body carries.
func inlineTags(body string) []string {
	var out []string
	for _, m := range tagRe.FindAllStringSubmatch(stripCode(body), -1) {
		out = append(out, m[1])
	}
	return dedupeStrings(out)
}

// stripCode blanks out fenced code blocks so a tag or a link inside an example
// is not read as one.
func stripCode(body string) string {
	return fenceRe.ReplaceAllString(body, "")
}

// firstNonEmpty returns the first non-empty string.
func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if strings.TrimSpace(v) != "" {
			return v
		}
	}
	return ""
}
