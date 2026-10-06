// Package zoom implements the receiving side of Zoom's Cloud Recording
// webhook: verifying the request came from Zoom, answering the one-time
// endpoint validation handshake, and parsing a recording.completed event down
// to the fields the meetings pipeline needs. It intentionally does not know
// about our database or HTTP framework — those live in the caller
// (interfaces/http) so this package stays unit-testable without a live
// server or credentials.
package zoom

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
)

// Envelope is the outer shape of every Zoom webhook delivery.
type Envelope struct {
	Event   string          `json:"event"`
	Payload json.RawMessage `json:"payload"`
	// DownloadToken is present on recording.completed when the Zoom app
	// enables "include a download token": it authorises downloading this
	// recording without an OAuth token for the (possibly different) account.
	DownloadToken string `json:"download_token,omitempty"`
}

// URLValidationPayload arrives once, when the webhook URL is first registered
// (or re-verified) in the Zoom Marketplace app configuration.
type URLValidationPayload struct {
	PlainToken string `json:"plainToken"`
}

// RecordingFile is one file within a completed cloud recording — a meeting
// typically has several (audio-only, video, chat, transcript); the caller
// picks the one it wants to feed into transcription.
type RecordingFile struct {
	DownloadURL   string `json:"download_url"`
	FileType      string `json:"file_type"`      // e.g. "M4A", "MP4", "TRANSCRIPT"
	FileExtension string `json:"file_extension"` // e.g. "M4A", "MP4"
}

// RecordingCompletedPayload is the "payload" field of a recording.completed
// event: the meeting's identity plus every recorded file for it.
type RecordingCompletedPayload struct {
	// AccountID is the Zoom account that owns the recording — what routes it
	// to a workspace (zoom_accounts).
	AccountID string `json:"account_id"`
	Object    struct {
		UUID           string          `json:"uuid"`
		Topic          string          `json:"topic"`
		RecordingFiles []RecordingFile `json:"recording_files"`
	} `json:"object"`
}

// EncryptToken answers the endpoint.url_validation handshake: Zoom sends a
// plainToken and expects it echoed back alongside its HMAC-SHA256 (hex),
// keyed with the webhook's Secret Token, proving the receiver holds it.
func EncryptToken(secretToken, plainToken string) string {
	mac := hmac.New(sha256.New, []byte(secretToken))
	mac.Write([]byte(plainToken))
	return hex.EncodeToString(mac.Sum(nil))
}

// VerifySignature checks the x-zm-signature header on every non-validation
// delivery. Zoom signs "v0:{timestamp}:{raw body}" with the Secret Token and
// sends "v0=<hex>"; anything else (replay with a stale timestamp is the
// caller's job to reject separately, this only proves authorship) is rejected.
func VerifySignature(secretToken, timestamp, rawBody, signatureHeader string) bool {
	if secretToken == "" || signatureHeader == "" {
		return false
	}
	message := fmt.Sprintf("v0:%s:%s", timestamp, rawBody)
	mac := hmac.New(sha256.New, []byte(secretToken))
	mac.Write([]byte(message))
	expected := "v0=" + hex.EncodeToString(mac.Sum(nil))
	return hmac.Equal([]byte(expected), []byte(signatureHeader))
}

// BestRecordingFile picks the file to transcribe: prefer an audio-only track
// (smaller, faster to transcribe) and fall back to the video file, which
// still carries the audio track transcription needs.
func BestRecordingFile(files []RecordingFile) *RecordingFile {
	var video *RecordingFile
	for i := range files {
		switch files[i].FileType {
		case "M4A":
			return &files[i]
		case "MP4":
			if video == nil {
				video = &files[i]
			}
		}
	}
	return video
}
