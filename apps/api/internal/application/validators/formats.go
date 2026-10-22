package validators

import (
	"path/filepath"
	"sort"
	"strings"
)

// Canonical MIME types for every format the ingestion pipeline can extract.
// The extractor registry resolves on exactly these strings, so detection
// (DetectMIME) always normalises to one of them.
const (
	MIMEPDF      = "application/pdf"
	MIMEDOCX     = "application/vnd.openxmlformats-officedocument.wordprocessingml.document"
	MIMEPPTX     = "application/vnd.openxmlformats-officedocument.presentationml.presentation"
	MIMEXLSX     = "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet"
	MIMECSV      = "text/csv"
	MIMEHTML     = "text/html"
	MIMEText     = "text/plain"
	MIMEMarkdown = "text/markdown"
	MIMEPNG      = "image/png"
	MIMEJPEG     = "image/jpeg"
	MIMEWEBP     = "image/webp"
	MIMEMP3      = "audio/mpeg"
	MIMEM4A      = "audio/mp4"
	MIMEWAV      = "audio/wav"
	MIMEOGG      = "audio/ogg"
	MIMEFLAC     = "audio/flac"
	MIMEWEBM     = "audio/webm"
	MIMEAAC      = "audio/aac"
	MIMEAIFF     = "audio/aiff"
)

// Format describes one accepted file format, for validation and for the
// limits endpoint the web shows next to the upload button.
type Format struct {
	Label      string   `json:"label"`
	Extensions []string `json:"extensions"`
	MIME       string   `json:"mime"`
	// Kind groups formats for display: document, spreadsheet, presentation,
	// text, web, image, audio.
	Kind string `json:"kind"`
	// Requires names the server capability the format depends on beyond
	// plain parsing ("transcription" for audio, "vision" for images); empty
	// when it is always available.
	Requires string `json:"requires,omitempty"`
}

// SupportedFormats is the single allowed-types list: the extension
// validator, the MIME validator, link capture and the limits endpoint all
// derive from it.
var SupportedFormats = []Format{
	{Label: "PDF", Extensions: []string{".pdf"}, MIME: MIMEPDF, Kind: "document"},
	{Label: "Word", Extensions: []string{".docx"}, MIME: MIMEDOCX, Kind: "document"},
	{Label: "PowerPoint", Extensions: []string{".pptx"}, MIME: MIMEPPTX, Kind: "presentation"},
	{Label: "Excel", Extensions: []string{".xlsx"}, MIME: MIMEXLSX, Kind: "spreadsheet"},
	{Label: "CSV", Extensions: []string{".csv"}, MIME: MIMECSV, Kind: "spreadsheet"},
	{Label: "Text", Extensions: []string{".txt"}, MIME: MIMEText, Kind: "text"},
	{Label: "Markdown", Extensions: []string{".md"}, MIME: MIMEMarkdown, Kind: "text"},
	{Label: "HTML", Extensions: []string{".html", ".htm"}, MIME: MIMEHTML, Kind: "web"},
	{Label: "PNG", Extensions: []string{".png"}, MIME: MIMEPNG, Kind: "image", Requires: "vision"},
	{Label: "JPEG", Extensions: []string{".jpg", ".jpeg"}, MIME: MIMEJPEG, Kind: "image", Requires: "vision"},
	{Label: "WEBP", Extensions: []string{".webp"}, MIME: MIMEWEBP, Kind: "image", Requires: "vision"},
	{Label: "MP3", Extensions: []string{".mp3"}, MIME: MIMEMP3, Kind: "audio", Requires: "transcription"},
	{Label: "M4A", Extensions: []string{".m4a"}, MIME: MIMEM4A, Kind: "audio", Requires: "transcription"},
	{Label: "WAV", Extensions: []string{".wav"}, MIME: MIMEWAV, Kind: "audio", Requires: "transcription"},
	{Label: "OGG", Extensions: []string{".ogg", ".oga", ".opus"}, MIME: MIMEOGG, Kind: "audio", Requires: "transcription"},
	{Label: "FLAC", Extensions: []string{".flac"}, MIME: MIMEFLAC, Kind: "audio", Requires: "transcription"},
	{Label: "WebM audio", Extensions: []string{".webm", ".weba"}, MIME: MIMEWEBM, Kind: "audio", Requires: "transcription"},
	{Label: "AAC", Extensions: []string{".aac"}, MIME: MIMEAAC, Kind: "audio", Requires: "transcription"},
	{Label: "AIFF", Extensions: []string{".aiff", ".aif"}, MIME: MIMEAIFF, Kind: "audio", Requires: "transcription"},
}

// mimeAliases maps the many Content-Type spellings browsers, OSes and web
// servers use onto the canonical type. Windows reports .csv as
// application/vnd.ms-excel; Safari/Chrome disagree on m4a and wav.
var mimeAliases = map[string]string{
	"application/csv":             MIMECSV,
	"text/x-csv":                  MIMECSV,
	"text/comma-separated-values": MIMECSV,
	"application/vnd.ms-excel":    MIMECSV,
	"text/x-markdown":             MIMEMarkdown,
	"application/xhtml+xml":       MIMEHTML,
	"image/jpg":                   MIMEJPEG,
	"image/pjpeg":                 MIMEJPEG,
	"audio/mp3":                   MIMEMP3,
	"audio/mpeg3":                 MIMEMP3,
	"audio/x-mpeg":                MIMEMP3,
	"audio/x-mp3":                 MIMEMP3,
	"audio/x-m4a":                 MIMEM4A,
	"audio/m4a":                   MIMEM4A,
	"audio/x-aac":                 MIMEAAC,
	"audio/x-flac":                MIMEFLAC,
	"audio/x-aiff":                MIMEAIFF,
	"video/webm":                  MIMEWEBM,
	"audio/wave":                  MIMEWAV,
	"audio/x-wav":                 MIMEWAV,
	"audio/vnd.wave":              MIMEWAV,
	"audio/x-pn-wav":              MIMEWAV,
	"application/ogg":             MIMEOGG,
	"audio/vorbis":                MIMEOGG,
	"audio/opus":                  MIMEOGG,
}

// CanonicalMIME normalises a declared Content-Type (parameters and case
// ignored) to the canonical supported type, or "" when it is not one.
func CanonicalMIME(contentType string) string {
	m := strings.ToLower(strings.TrimSpace(contentType))
	if i := strings.IndexByte(m, ';'); i >= 0 {
		m = strings.TrimSpace(m[:i])
	}
	if a, ok := mimeAliases[m]; ok {
		return a
	}
	for _, f := range SupportedFormats {
		if f.MIME == m {
			return m
		}
	}
	return ""
}

// MIMEForExtension returns the canonical MIME for a filename's or URL
// path's extension, or "" when the extension is not supported.
func MIMEForExtension(name string) string {
	ext := strings.ToLower(filepath.Ext(name))
	if ext == "" {
		return ""
	}
	for _, f := range SupportedFormats {
		for _, e := range f.Extensions {
			if e == ext {
				return f.MIME
			}
		}
	}
	return ""
}

// ExtensionForMIME returns the primary extension for a canonical MIME.
func ExtensionForMIME(mime string) string {
	for _, f := range SupportedFormats {
		if f.MIME == mime {
			return f.Extensions[0]
		}
	}
	return ""
}

// SupportedExtensions lists every accepted extension, sorted.
func SupportedExtensions() []string {
	var out []string
	for _, f := range SupportedFormats {
		out = append(out, f.Extensions...)
	}
	sort.Strings(out)
	return out
}

// IsAudioMIME reports whether a canonical MIME is one of the audio formats.
func IsAudioMIME(mime string) bool {
	return strings.HasPrefix(mime, "audio/")
}
