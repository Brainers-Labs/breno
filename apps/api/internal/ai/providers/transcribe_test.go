package providers

import (
	"company-brain/api/internal/config"
	"testing"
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
