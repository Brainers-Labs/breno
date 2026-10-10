package importer

import (
	"fmt"
	"path"
	"strings"

	"company-brain/api/internal/application/portability"
)

// KnownFormats lists the formats a caller may name, for validation and for the
// error message a wrong name gets.
var KnownFormats = []string{FormatBreno, FormatObsidian, FormatNotion}

// ValidFormat reports whether s is a format this importer reads.
func ValidFormat(s string) bool {
	if s == FormatAuto {
		return true
	}
	for _, f := range KnownFormats {
		if s == f {
			return true
		}
	}
	return false
}

// detectZip names the format of an archive.
//
// The order is the whole point of the function:
//   - A Breno archive is identified by its manifest, which nothing else has.
//   - A Notion export is identified by its ids — every page and folder carries
//     a 32-hex suffix — or, failing that, by holding a CSV at all, since a
//     Markdown-and-CSV archive is what Notion writes.
//   - Everything else that holds Markdown is a vault.
//
// A wrong guess is recoverable: the caller may name the format instead, and
// the readers overlap enough (all three read Markdown) that the worst case is
// metadata read less precisely, not a failed import.
func detectZip(r *Reader) string {
	if r.Has(portability.BundleName) {
		return FormatBreno
	}
	for _, n := range r.Names() {
		stem := strings.TrimSuffix(path.Base(n), path.Ext(n))
		if notionIDSuffix.MatchString(stem) {
			return FormatNotion
		}
	}
	for _, n := range r.Names() {
		if strings.HasSuffix(strings.ToLower(n), ".csv") {
			return FormatNotion
		}
	}
	return FormatObsidian
}

// ReadZip reads an archive in the requested format, or in whatever it turns
// out to be when the request said `auto`.
func ReadZip(format string, r *Reader) (*Archive, error) {
	if format == "" || format == FormatAuto {
		format = detectZip(r)
	}
	switch format {
	case FormatBreno:
		return ReadBrenoV2(r)
	case FormatNotion:
		return ReadNotion(FileSetFromZip(r))
	case FormatObsidian:
		return ReadObsidian(FileSetFromZip(r))
	default:
		return nil, fmt.Errorf("unknown import format %q", format)
	}
}

// ReadFile reads an upload that is not an archive: a Breno bundle handed over as
// JSON, or a single Markdown note.
func ReadFile(format, filename string, data []byte) (*Archive, error) {
	if format == "" || format == FormatAuto {
		if _, ok := DetectBrenoJSON(data); ok {
			format = FormatBreno
		} else {
			format = FormatObsidian
		}
	}
	switch format {
	case FormatBreno:
		return ReadBrenoV1(data)
	case FormatNotion, FormatObsidian:
		name := SafeEntryName(filename)
		if name == "" {
			name = "note.md"
		}
		if !isTextPath(name) {
			return nil, fmt.Errorf("%w: %q is not a text file", ErrNotThisFormat, filename)
		}
		return ReadObsidian(FileSet{name: data})
	default:
		return nil, fmt.Errorf("unknown import format %q", format)
	}
}

// SafeEntryName reduces an uploaded filename to a single safe path segment, so
// a caller cannot name a file "../../etc/passwd" and have it indexed as one.
func SafeEntryName(name string) string {
	name = strings.ReplaceAll(name, "\\", "/")
	if i := strings.LastIndexByte(name, '/'); i >= 0 {
		name = name[i+1:]
	}
	name = strings.TrimSpace(name)
	if name == "" || name == "." || name == ".." {
		return ""
	}
	return name
}

// IsZip reports whether the bytes begin with a ZIP local-file header. An
// upload's own name is a claim; this is the check.
func IsZip(data []byte) bool {
	return len(data) >= 4 && data[0] == 'P' && data[1] == 'K' &&
		(data[2] == 3 || data[2] == 5 || data[2] == 7) && (data[3] == 4 || data[3] == 6 || data[3] == 8)
}
