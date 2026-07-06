package services

import (
	"fmt"

	"company-brain/api/internal/application/sources"
	"company-brain/api/internal/application/validators"
)

// DocumentValidationService validates document acquisition requests before ingestion
type DocumentValidationService struct {
	mimeValidator      *validators.MIMEValidator
	sizeValidator      *validators.SizeValidator
	extensionValidator *validators.ExtensionValidator
	filenameValidator  *validators.FilenameValidator
}

func NewDocumentValidationService() *DocumentValidationService {
	return &DocumentValidationService{
		mimeValidator:      validators.NewMIMEValidator(),
		sizeValidator:      validators.NewSizeValidator(),
		extensionValidator: validators.NewExtensionValidator(),
		filenameValidator:  validators.NewFilenameValidator(),
	}
}

// Validate runs all validators against an AcquisitionRequest.
// Returns the first validation error encountered.
func (s *DocumentValidationService) Validate(req *sources.AcquisitionRequest) error {
	// 1. Validate filename safety
	if err := s.filenameValidator.Validate(req.Filename); err != nil {
		return fmt.Errorf("filename validation failed: %w", err)
	}

	// 2. Validate extension
	if err := s.extensionValidator.Validate(req.Filename); err != nil {
		return fmt.Errorf("extension validation failed: %w", err)
	}

	// 3. Validate size
	if err := s.sizeValidator.Validate(req.Size); err != nil {
		return fmt.Errorf("size validation failed: %w", err)
	}

	// 4. Validate Content-Type header (browser-declared MIME)
	if err := s.mimeValidator.Validate(req.ContentType); err != nil {
		return fmt.Errorf("MIME validation failed: %w", err)
	}

	return nil
}
