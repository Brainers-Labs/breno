package extractor

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"strings"
)

// AudioTranscriber is the slice of the transcription provider the audio
// extractor needs — the same provider /voice/transcribe uses, adapted in
// bootstrap so this package takes no dependency on the AI providers.
type AudioTranscriber interface {
	TranscribeFile(ctx context.Context, path string) (text string, durationSeconds int, err error)
}

// ErrTranscriptionUnavailable means no transcription provider that accepts
// uploaded files is configured, so audio can't become text. The upload is
// refused with this message instead of storing an empty item.
var ErrTranscriptionUnavailable = errors.New("audio transcription is not configured on this server, so audio files can't be added yet")

// AudioExtractor turns an uploaded recording (M4A, MP3, WAV, OGG) into a
// transcript, which becomes the document's text.
type AudioExtractor struct {
	transcriber AudioTranscriber
}

// NewAudioExtractor builds the extractor; t may be nil (not configured), in
// which case Extract fails with ErrTranscriptionUnavailable.
func NewAudioExtractor(t AudioTranscriber) *AudioExtractor {
	return &AudioExtractor{transcriber: t}
}

// Available reports whether audio uploads can be transcribed.
func (e *AudioExtractor) Available() bool { return e.transcriber != nil }

func (e *AudioExtractor) Supports(mime string) bool {
	switch strings.ToLower(mime) {
	case "audio/mpeg", "audio/mp4", "audio/wav", "audio/ogg", "audio/flac", "audio/webm", "audio/aac", "audio/aiff":
		return true
	}
	return false
}

// audioExt names the temp file by container: the providers infer the format
// from the file name (Whisper rejects an unknown extension).
func audioExt(h []byte) string {
	switch {
	case len(h) >= 12 && bytes.Equal(h[0:4], []byte("RIFF")) && bytes.Equal(h[8:12], []byte("WAVE")):
		return ".wav"
	case len(h) >= 4 && bytes.Equal(h[0:4], []byte("OggS")):
		return ".ogg"
	case len(h) >= 4 && bytes.Equal(h[0:4], []byte("fLaC")):
		return ".flac"
	case len(h) >= 4 && h[0] == 0x1A && h[1] == 0x45 && h[2] == 0xDF && h[3] == 0xA3:
		return ".webm"
	case len(h) >= 12 && bytes.Equal(h[0:4], []byte("FORM")) && (bytes.Equal(h[8:12], []byte("AIFF")) || bytes.Equal(h[8:12], []byte("AIFC"))):
		return ".aiff"
	case len(h) >= 2 && h[0] == 0xFF && (h[1]&0xF6) == 0xF0:
		return ".aac"
	case len(h) >= 8 && bytes.Equal(h[4:8], []byte("ftyp")):
		return ".m4a"
	default:
		return ".mp3"
	}
}

func (e *AudioExtractor) Extract(ctx context.Context, file io.Reader) (ExtractedDocument, error) {
	if e.transcriber == nil {
		return ExtractedDocument{}, ErrTranscriptionUnavailable
	}
	if deferSlow(ctx) {
		return ExtractedDocument{}, ErrDeferred
	}
	data, err := io.ReadAll(file)
	if err != nil {
		return ExtractedDocument{}, fmt.Errorf("read audio: %w", err)
	}
	if len(data) == 0 {
		return ExtractedDocument{}, fmt.Errorf("the audio file is empty")
	}
	ext := audioExt(data)
	tmp, err := os.CreateTemp("", "upload-audio-*"+ext)
	if err != nil {
		return ExtractedDocument{}, fmt.Errorf("buffer audio: %w", err)
	}
	defer os.Remove(tmp.Name())
	if _, err := tmp.Write(data); err != nil {
		tmp.Close() // #nosec G104 -- best-effort cleanup; the primary error is returned
		return ExtractedDocument{}, fmt.Errorf("buffer audio: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return ExtractedDocument{}, fmt.Errorf("buffer audio: %w", err)
	}

	text, seconds, err := e.transcriber.TranscribeFile(ctx, tmp.Name())
	if err != nil {
		return ExtractedDocument{}, fmt.Errorf("the transcription provider could not process this recording: %w", err)
	}
	text = strings.TrimSpace(text)
	if text == "" {
		return ExtractedDocument{}, fmt.Errorf("no speech could be transcribed from this recording")
	}
	// PageCount drives ingestion billing (coins per page); for audio a
	// "page" is a started minute — the same rate /voice/transcribe charges.
	minutes := int(math.Ceil(float64(seconds) / 60))
	if minutes < 1 {
		minutes = 1
	}
	words, chars := textStats(text)
	return ExtractedDocument{
		RawText:        text,
		PageCount:      minutes,
		WordCount:      words,
		CharacterCount: chars,
		// The spoken language is whatever the speaker used; the transcript does
		// not say, so none is claimed.
		Metadata: map[string]string{
			"format":           strings.TrimPrefix(ext, "."),
			"extractor":        "transcription",
			"duration_seconds": fmt.Sprintf("%d", seconds),
		},
	}, nil
}
