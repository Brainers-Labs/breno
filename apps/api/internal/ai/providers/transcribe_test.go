package providers

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"company-brain/api/internal/config"
)

func TestNewTranscriberFallback(t *testing.T) {
	// Missing API key should return clean error
	cfg := config.TranscribeConfig{
		Provider: "dashscope",
		APIKey:   "",
	}
	_, err := NewTranscriber(cfg)
	if err == nil {
		t.Fatal("expected error on empty transcription API key, got nil")
	}

	// Supported config should initialize
	cfgOk := config.TranscribeConfig{
		Provider:  "dashscope",
		APIKey:    "test-key",
		APIBase:   "https://dashscope.aliyuncs.com/api/v1/services/audio/asr/transcription",
		ModelName: "paraformer-v1",
	}
	tr, err := NewTranscriber(cfgOk)
	if err != nil {
		t.Fatalf("failed to initialize transcriber: %v", err)
	}
	if tr == nil {
		t.Fatal("expected transcriber instance, got nil")
	}
}

func TestOpenAITranscriber(t *testing.T) {
	// 1. Check initialization
	cfg := config.TranscribeConfig{
		Provider:  "openai",
		APIKey:    "sk-test-key",
		APIBase:   "",
		ModelName: "whisper-1",
	}
	tr, err := NewTranscriber(cfg)
	if err != nil {
		t.Fatalf("failed initializing OpenAITranscriber: %v", err)
	}
	if !tr.SupportsLocalFile() {
		t.Fatal("expected SupportsLocalFile() to be true for OpenAITranscriber")
	}

	// 2. Mock HTTP server simulating OpenAI Whisper endpoint
	mockServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "POST" {
			t.Errorf("expected POST, got %s", r.Method)
		}
		if auth := r.Header.Get("Authorization"); auth != "Bearer sk-test-key" {
			t.Errorf("unexpected Authorization header: %s", auth)
		}

		// Read multipart form
		err := r.ParseMultipartForm(10 << 20)
		if err != nil {
			t.Errorf("failed parsing multipart form: %v", err)
		}
		if r.FormValue("model") != "whisper-1" {
			t.Errorf("expected model=whisper-1, got %s", r.FormValue("model"))
		}
		if r.FormValue("response_format") != "verbose_json" {
			t.Errorf("expected response_format=verbose_json, got %s", r.FormValue("response_format"))
		}

		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"task":"transcribe","language":"english","duration":45.8,"text":"This is a test transcription from OpenAI Whisper."}`))
	}))
	defer mockServer.Close()

	openaiTr := &OpenAITranscriber{
		cfg: config.TranscribeConfig{
			Provider:  "openai",
			APIKey:    "sk-test-key",
			APIBase:   mockServer.URL,
			ModelName: "whisper-1",
		},
	}

	// Create temp audio file
	tmpFile, err := os.CreateTemp("", "test-audio-*.mp3")
	if err != nil {
		t.Fatalf("failed creating temp file: %v", err)
	}
	defer os.Remove(tmpFile.Name())
	_, _ = tmpFile.WriteString("fake audio content")
	tmpFile.Close()

	resp, err := openaiTr.Transcribe(context.Background(), TranscribeRequest{
		FilePath: tmpFile.Name(),
	})
	if err != nil {
		t.Fatalf("transcription failed: %v", err)
	}

	if resp.Text != "This is a test transcription from OpenAI Whisper." {
		t.Errorf("unexpected text: %s", resp.Text)
	}
	if resp.DurationSeconds != 45 {
		t.Errorf("expected duration 45 seconds, got %d", resp.DurationSeconds)
	}
}

func TestOpenAITranscriber_ErrorHandling(t *testing.T) {
	mockServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte(`{"error":{"message":"Invalid audio file format","type":"invalid_request_error"}}`))
	}))
	defer mockServer.Close()

	openaiTr := &OpenAITranscriber{
		cfg: config.TranscribeConfig{
			Provider:  "openai",
			APIKey:    "sk-test-key",
			APIBase:   mockServer.URL,
			ModelName: "whisper-1",
		},
	}

	tmpFile, err := os.CreateTemp("", "test-audio-*.mp3")
	if err != nil {
		t.Fatalf("failed creating temp file: %v", err)
	}
	defer os.Remove(tmpFile.Name())
	tmpFile.Close()

	_, err = openaiTr.Transcribe(context.Background(), TranscribeRequest{
		FilePath: tmpFile.Name(),
	})
	if err == nil {
		t.Fatal("expected error from 400 response, got nil")
	}
	if !strings.Contains(err.Error(), "Invalid audio file format") {
		t.Errorf("expected error message to contain 'Invalid audio file format', got: %v", err)
	}
}
