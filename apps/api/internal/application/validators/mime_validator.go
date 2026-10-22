package validators

import (
	"bytes"
	"fmt"
	"mime"
	"strings"
)

// genericBinaryMIMEs are what browsers and HTTP clients send when they don't
// know a file's type (curl, some Windows setups for .md/.m4a). The declared
// type is advisory — the extension list and the magic-byte check in
// DetectMIME are what actually decide — so these are accepted and the
// content itself is identified.
var genericBinaryMIMEs = map[string]bool{
	"application/octet-stream": true,
	"binary/octet-stream":      true,
}

type MIMEValidator struct{}

func NewMIMEValidator() *MIMEValidator {
	return &MIMEValidator{}
}

func (v *MIMEValidator) Validate(contentType string) error {
	// Parse media type and strip boundary parameters
	mediaType, _, err := mime.ParseMediaType(contentType)
	if err != nil {
		return fmt.Errorf("invalid Content-Type header: %s", contentType)
	}

	normalized := strings.ToLower(strings.TrimSpace(mediaType))
	if CanonicalMIME(normalized) == "" && !genericBinaryMIMEs[normalized] {
		return fmt.Errorf("unsupported MIME type: %s — accepted types: pdf, docx, pptx, xlsx, csv, txt, md, html, png, jpeg, webp, mp3, m4a, wav, ogg, flac, webm, aac, aiff", normalized)
	}
	return nil
}

// ValidateMagicBytes performs server-side file signature verification
// using the first bytes of the file stream (magic bytes / file header check).
// Kept for callers that only have the header; DetectMIME refines its answer
// with the filename for the formats a signature alone can't tell apart.
func ValidateMagicBytes(header []byte) (string, error) {
	if len(header) < 4 {
		return "", fmt.Errorf("file too small to detect MIME type")
	}

	// PDF: "%PDF"
	if header[0] == 0x25 && header[1] == 0x50 && header[2] == 0x44 && header[3] == 0x46 {
		return MIMEPDF, nil
	}

	// PNG: "\x89PNG"
	if header[0] == 0x89 && header[1] == 0x50 && header[2] == 0x4E && header[3] == 0x47 {
		return MIMEPNG, nil
	}

	// JPEG: "\xFF\xD8\xFF"
	if header[0] == 0xFF && header[1] == 0xD8 && header[2] == 0xFF {
		return MIMEJPEG, nil
	}

	// WEBP: "RIFF" .... "WEBP"
	if len(header) >= 12 &&
		header[0] == 'R' && header[1] == 'I' && header[2] == 'F' && header[3] == 'F' &&
		header[8] == 'W' && header[9] == 'E' && header[10] == 'B' && header[11] == 'P' {
		return MIMEWEBP, nil
	}

	// DOCX / ZIP: "PK\x03\x04"
	if header[0] == 0x50 && header[1] == 0x4B && header[2] == 0x03 && header[3] == 0x04 {
		return MIMEDOCX, nil
	}

	// Fallback: assume text
	return MIMEText, nil
}

// sniffAudio identifies the audio containers the pipeline transcribes.
func sniffAudio(h []byte) string {
	switch {
	case len(h) >= 12 && bytes.Equal(h[0:4], []byte("RIFF")) && bytes.Equal(h[8:12], []byte("WAVE")):
		return MIMEWAV
	case len(h) >= 4 && bytes.Equal(h[0:4], []byte("OggS")):
		return MIMEOGG
	case len(h) >= 3 && bytes.Equal(h[0:3], []byte("ID3")):
		return MIMEMP3
	case len(h) >= 8 && bytes.Equal(h[4:8], []byte("ftyp")):
		// ISO base media (M4A/MP4): "....ftyp<brand>".
		return MIMEM4A
	case len(h) >= 4 && bytes.Equal(h[0:4], []byte("fLaC")):
		return MIMEFLAC
	case len(h) >= 12 && bytes.Equal(h[0:4], []byte("FORM")) && (bytes.Equal(h[8:12], []byte("AIFF")) || bytes.Equal(h[8:12], []byte("AIFC"))):
		return MIMEAIFF
	}
	return ""
}

// sniffAudioByExtension identifies the audio containers whose signature is
// shared with something else, and so only counts for a file named as audio:
// WebM is an EBML file (video and Matroska use the same header), and a bare AAC
// stream is an ADTS frame sync that is too weak to trust on its own.
func sniffAudioByExtension(h []byte, byExt string) string {
	switch {
	case byExt == MIMEWEBM && len(h) >= 4 && h[0] == 0x1A && h[1] == 0x45 && h[2] == 0xDF && h[3] == 0xA3:
		return MIMEWEBM
	case byExt == MIMEAAC && len(h) >= 2 && h[0] == 0xFF && (h[1]&0xF6) == 0xF0:
		return MIMEAAC
	}
	return ""
}

// DetectMIME identifies an uploaded file from its leading bytes, using the
// filename only where the signature can't decide on its own:
//   - every OOXML file is a ZIP, so .pptx/.xlsx/.docx is chosen by extension;
//   - CSV, HTML, Markdown and text have no signature, so text content is
//     classified by extension.
//
// A file whose extension promises a binary format (PDF, Office, image,
// audio) but whose bytes are neither that format nor any other known one is
// rejected rather than ingested as if it were text.
func DetectMIME(header []byte, filename string) (string, error) {
	if a := sniffAudio(header); a != "" {
		return a, nil
	}
	byExt := MIMEForExtension(filename)
	if a := sniffAudioByExtension(header, byExt); a != "" {
		return a, nil
	}
	// A bare MPEG audio frame (no ID3 tag) starts with an 11-bit frame sync
	// and a non-reserved layer. That pattern is too weak to trust on its own
	// (a UTF-16 BOM is FF FE), so it only counts for a file named .mp3.
	if byExt == MIMEMP3 && len(header) >= 2 && header[0] == 0xFF && (header[1]&0xE0) == 0xE0 && (header[1]&0x06) != 0 {
		return MIMEMP3, nil
	}
	base, err := ValidateMagicBytes(header)
	if err != nil {
		return "", err
	}
	switch base {
	case MIMEDOCX: // any ZIP
		switch byExt {
		case MIMEPPTX, MIMEXLSX, MIMEDOCX:
			return byExt, nil
		case "":
			return MIMEDOCX, nil
		default:
			return "", fmt.Errorf("file content is a ZIP archive, which doesn't match its %s extension", extOf(filename))
		}
	case MIMEText:
		switch byExt {
		case MIMECSV, MIMEHTML, MIMEMarkdown, MIMEText, "":
			if byExt == MIMEMarkdown || byExt == "" {
				// Markdown and plain text share one extractor; keep the
				// historical text/plain so downstream behaviour is unchanged.
				return MIMEText, nil
			}
			return byExt, nil
		default:
			return "", fmt.Errorf("file content doesn't match its %s extension — the file may be damaged or renamed", extOf(filename))
		}
	}
	return base, nil
}

func extOf(name string) string {
	if i := strings.LastIndexByte(name, '.'); i >= 0 {
		return strings.ToLower(name[i:])
	}
	return "(none)"
}
