package validators

import (
	"fmt"
	"path/filepath"
	"strings"
)

type ExtensionValidator struct{}

func NewExtensionValidator() *ExtensionValidator {
	return &ExtensionValidator{}
}

func (v *ExtensionValidator) Validate(filename string) error {
	ext := strings.ToLower(filepath.Ext(filename))
	if ext == "" {
		return fmt.Errorf("filename has no extension")
	}
	if MIMEForExtension(filename) == "" {
		return fmt.Errorf("unsupported file extension: %s — accepted: %s", ext, strings.Join(SupportedExtensions(), ", "))
	}
	return nil
}
