package validators

import "fmt"

// MaxFileSizeBytes is the per-file upload limit. 25 MB matches the largest
// audio file the transcription provider (Whisper) accepts, so every format
// shares one limit the web can show.
const MaxFileSizeBytes = 25 * 1024 * 1024 // 25 MB

type SizeValidator struct{}

func NewSizeValidator() *SizeValidator {
	return &SizeValidator{}
}

func (v *SizeValidator) Validate(sizeBytes int64) error {
	if sizeBytes == 0 {
		return fmt.Errorf("uploaded file is empty")
	}
	if sizeBytes > MaxFileSizeBytes {
		return fmt.Errorf("file size %d bytes exceeds maximum allowed size of %d bytes (25 MB)", sizeBytes, MaxFileSizeBytes)
	}
	return nil
}
