package validators

import (
	"fmt"
	"mime"
	"strings"
)

var supportedMIMETypes = map[string]bool{
	"text/plain":      true,
	"text/markdown":   true,
	"text/x-markdown": true,
	"application/pdf": true,
	"application/vnd.openxmlformats-officedocument.wordprocessingml.document": true,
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
	if !supportedMIMETypes[normalized] {
		return fmt.Errorf("unsupported MIME type: %s — accepted types: pdf, docx, txt, md", normalized)
	}
	return nil
}

// ValidateMagicBytes performs server-side file signature verification
// using the first bytes of the file stream (magic bytes / file header check)
func ValidateMagicBytes(header []byte) (string, error) {
	if len(header) < 4 {
		return "", fmt.Errorf("file too small to detect MIME type")
	}

	// PDF: "%PDF"
	if header[0] == 0x25 && header[1] == 0x50 && header[2] == 0x44 && header[3] == 0x46 {
		return "application/pdf", nil
	}

	// DOCX / ZIP: "PK\x03\x04"
	if header[0] == 0x50 && header[1] == 0x4B && header[2] == 0x03 && header[3] == 0x04 {
		return "application/vnd.openxmlformats-officedocument.wordprocessingml.document", nil
	}

	// Fallback: assume text
	return "text/plain", nil
}
