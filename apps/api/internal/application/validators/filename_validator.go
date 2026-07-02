package validators

import (
	"fmt"
	"path/filepath"
	"regexp"
	"strings"
)

var (
	// Allow only safe filename characters; reject path traversal patterns
	safeFilenameRe     = regexp.MustCompile(`^[a-zA-Z0-9_\-. ]+$`)
	pathTraversalMarks = []string{"..", "/", "\\", "~"}
)

type FilenameValidator struct{}

func NewFilenameValidator() *FilenameValidator {
	return &FilenameValidator{}
}

func (v *FilenameValidator) Validate(filename string) error {
	if strings.TrimSpace(filename) == "" {
		return fmt.Errorf("filename cannot be empty")
	}

	// Check the RAW input for path traversal sequences BEFORE stripping directory components
	for _, mark := range pathTraversalMarks {
		if strings.Contains(filename, mark) {
			return fmt.Errorf("filename contains illegal path traversal character: %s", mark)
		}
	}

	// Strip directory components as a secondary safety measure
	base := filepath.Base(filename)

	// Enforce safe character set
	if !safeFilenameRe.MatchString(base) {
		return fmt.Errorf("filename contains illegal characters: %s", base)
	}

	return nil
}
