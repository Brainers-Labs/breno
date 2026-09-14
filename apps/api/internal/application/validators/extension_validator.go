package validators

import (
	"fmt"
	"path/filepath"
	"strings"
)

var supportedExtensions = map[string]bool{
	".pdf":  true,
	".docx": true,
	".txt":  true,
	".md":   true,
	".png":  true,
	".jpg":  true,
	".jpeg": true,
	".webp": true,
}

type ExtensionValidator struct{}

func NewExtensionValidator() *ExtensionValidator {
	return &ExtensionValidator{}
}

func (v *ExtensionValidator) Validate(filename string) error {
	ext := strings.ToLower(filepath.Ext(filename))
	if ext == "" {
		return fmt.Errorf("filename has no extension")
	}
	if !supportedExtensions[ext] {
		return fmt.Errorf("unsupported file extension: %s — accepted: .pdf, .docx, .txt, .md, .png, .jpg, .jpeg, .webp", ext)
	}
	return nil
}
