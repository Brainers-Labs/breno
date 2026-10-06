package validators_test

import (
	"company-brain/api/internal/application/validators"
	"testing"
)

func TestMIMEValidator(t *testing.T) {
	v := validators.NewMIMEValidator()

	tests := []struct {
		name        string
		contentType string
		wantErr     bool
	}{
		{"plain text", "text/plain", false},
		{"markdown", "text/markdown", false},
		{"pdf", "application/pdf", false},
		{"docx", "application/vnd.openxmlformats-officedocument.wordprocessingml.document", false},
		{"png", "image/png", false},
		{"jpeg", "image/jpeg", false},
		{"webp", "image/webp", false},
		{"json rejected", "application/json", true},
		{"html accepted", "text/html", false},
		{"zip rejected", "application/zip", true},
		{"empty rejected", "", true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := v.Validate(tt.contentType)
			if (err != nil) != tt.wantErr {
				t.Errorf("Validate(%q) error = %v, wantErr %v", tt.contentType, err, tt.wantErr)
			}
		})
	}
}

func TestMagicBytesValidation(t *testing.T) {
	tests := []struct {
		name     string
		header   []byte
		wantMIME string
		wantErr  bool
	}{
		{"PDF magic bytes", []byte{0x25, 0x50, 0x44, 0x46}, "application/pdf", false},
		{"DOCX/ZIP magic bytes", []byte{0x50, 0x4B, 0x03, 0x04}, "application/vnd.openxmlformats-officedocument.wordprocessingml.document", false},
		{"PNG magic bytes", []byte{0x89, 0x50, 0x4E, 0x47, 0x0D, 0x0A, 0x1A, 0x0A}, "image/png", false},
		{"JPEG magic bytes", []byte{0xFF, 0xD8, 0xFF, 0xE0}, "image/jpeg", false},
		{"WEBP magic bytes", []byte{'R', 'I', 'F', 'F', 0, 0, 0, 0, 'W', 'E', 'B', 'P'}, "image/webp", false},
		{"plain text fallback", []byte{0x48, 0x65, 0x6C, 0x6C}, "text/plain", false},
		{"too small", []byte{0x25}, "", true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			mime, err := validators.ValidateMagicBytes(tt.header)
			if (err != nil) != tt.wantErr {
				t.Errorf("ValidateMagicBytes error = %v, wantErr %v", err, tt.wantErr)
				return
			}
			if !tt.wantErr && mime != tt.wantMIME {
				t.Errorf("ValidateMagicBytes = %q, want %q", mime, tt.wantMIME)
			}
		})
	}
}

func TestSizeValidator(t *testing.T) {
	v := validators.NewSizeValidator()

	tests := []struct {
		name    string
		size    int64
		wantErr bool
	}{
		{"valid small file", 1024, false},
		{"valid large file", 24 * 1024 * 1024, false},
		{"empty file", 0, true},
		{"over 25MB", 26 * 1024 * 1024, true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := v.Validate(tt.size)
			if (err != nil) != tt.wantErr {
				t.Errorf("Validate(%d) error = %v, wantErr %v", tt.size, err, tt.wantErr)
			}
		})
	}
}

func TestExtensionValidator(t *testing.T) {
	v := validators.NewExtensionValidator()

	tests := []struct {
		name     string
		filename string
		wantErr  bool
	}{
		{"txt file", "doc.txt", false},
		{"md file", "notes.md", false},
		{"pdf file", "report.pdf", false},
		{"docx file", "letter.docx", false},
		{"json rejected", "data.json", true},
		{"exe rejected", "virus.exe", true},
		{"no extension", "noext", true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := v.Validate(tt.filename)
			if (err != nil) != tt.wantErr {
				t.Errorf("Validate(%q) error = %v, wantErr %v", tt.filename, err, tt.wantErr)
			}
		})
	}
}

func TestFilenameValidator(t *testing.T) {
	v := validators.NewFilenameValidator()

	tests := []struct {
		name     string
		filename string
		wantErr  bool
	}{
		{"valid name", "document.pdf", false},
		{"with spaces", "my document.txt", false},
		{"with underscores", "my_report_2024.md", false},
		// Separators and control characters are sanitised, not rejected: the
		// display name never reaches a filesystem path (see filename_validator_test.go).
		{"path traversal sanitised", "../etc/passwd", false},
		{"empty string", "", true},
		{"only dots", "..", true},
		{"null bytes stripped", "file\x00.txt", false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := v.Validate(tt.filename)
			if (err != nil) != tt.wantErr {
				t.Errorf("Validate(%q) error = %v, wantErr %v", tt.filename, err, tt.wantErr)
			}
		})
	}
}
