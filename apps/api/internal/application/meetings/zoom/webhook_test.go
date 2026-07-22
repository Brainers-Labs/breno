package zoom

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"testing"
)

func TestEncryptToken(t *testing.T) {
	got := EncryptToken("secret", "abc123")
	mac := hmac.New(sha256.New, []byte("secret"))
	mac.Write([]byte("abc123"))
	want := hex.EncodeToString(mac.Sum(nil))
	if got != want {
		t.Fatalf("EncryptToken() = %q, want %q", got, want)
	}
}

func TestVerifySignature(t *testing.T) {
	secret := "webhook-secret-token"
	timestamp := "1700000000"
	body := `{"event":"recording.completed"}`

	message := "v0:" + timestamp + ":" + body
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(message))
	validSig := "v0=" + hex.EncodeToString(mac.Sum(nil))

	if !VerifySignature(secret, timestamp, body, validSig) {
		t.Fatal("expected a correctly computed signature to verify")
	}
	if VerifySignature(secret, timestamp, body, "v0=deadbeef") {
		t.Fatal("expected a wrong signature to fail verification")
	}
	if VerifySignature(secret, timestamp, body+"tampered", validSig) {
		t.Fatal("expected a tampered body to fail verification")
	}
	if VerifySignature("", timestamp, body, validSig) {
		t.Fatal("expected an empty secret to fail verification")
	}
	if VerifySignature(secret, timestamp, body, "") {
		t.Fatal("expected an empty signature header to fail verification")
	}
}

func TestBestRecordingFile(t *testing.T) {
	if got := BestRecordingFile(nil); got != nil {
		t.Fatalf("expected nil for no files, got %+v", got)
	}

	// Audio-only wins even when it's listed after the video file.
	files := []RecordingFile{
		{DownloadURL: "https://example.com/video.mp4", FileType: "MP4"},
		{DownloadURL: "https://example.com/audio.m4a", FileType: "M4A"},
	}
	got := BestRecordingFile(files)
	if got == nil || got.FileType != "M4A" {
		t.Fatalf("expected the M4A file to be preferred, got %+v", got)
	}

	// No audio track: falls back to video.
	videoOnly := []RecordingFile{
		{DownloadURL: "https://example.com/chat.txt", FileType: "CHAT"},
		{DownloadURL: "https://example.com/video.mp4", FileType: "MP4"},
	}
	got = BestRecordingFile(videoOnly)
	if got == nil || got.FileType != "MP4" {
		t.Fatalf("expected the MP4 fallback, got %+v", got)
	}

	// Neither present: nothing usable.
	if got := BestRecordingFile([]RecordingFile{{FileType: "CHAT"}}); got != nil {
		t.Fatalf("expected nil with no audio/video file, got %+v", got)
	}
}
