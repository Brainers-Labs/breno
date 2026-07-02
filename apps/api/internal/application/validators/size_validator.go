package validators

import "fmt"

const MaxFileSizeBytes = 10 * 1024 * 1024 // 10 MB

type SizeValidator struct{}

func NewSizeValidator() *SizeValidator {
	return &SizeValidator{}
}

func (v *SizeValidator) Validate(sizeBytes int64) error {
	if sizeBytes == 0 {
		return fmt.Errorf("uploaded file is empty")
	}
	if sizeBytes > MaxFileSizeBytes {
		return fmt.Errorf("file size %d bytes exceeds maximum allowed size of %d bytes (10 MB)", sizeBytes, MaxFileSizeBytes)
	}
	return nil
}
