package http

import (
	"bytes"
	"context"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	aiProviders "company-brain/api/internal/ai/providers"
	"company-brain/api/internal/shared/types"
	"github.com/google/uuid"
)

type fakeTranscriber struct{ text string }

func (f fakeTranscriber) Transcribe(context.Context, aiProviders.TranscribeRequest) (aiProviders.TranscribeResponse, error) {
	return aiProviders.TranscribeResponse{Text: f.text, DurationSeconds: 3}, nil
}
func (fakeTranscriber) SupportsLocalFile() bool { return true }

func voiceUpload(t *testing.T) *http.Request {
	t.Helper()
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	fw, _ := mw.CreateFormFile("file", "note.m4a")
	_, _ = fw.Write([]byte("fake audio"))
	_ = mw.Close()
	req := httptest.NewRequest(http.MethodPost, "/voice/transcribe", &body)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	return req.WithContext(types.ToContext(req.Context(), &types.RequestContext{
		Identity: &types.Identity{UserID: uuid.New(), OrganizationID: uuid.New()},
	}))
}

func TestVoiceTranscribe_Unconfigured(t *testing.T) {
	w := httptest.NewRecorder()
	NewVoiceHandler(nil).Transcribe(w, voiceUpload(t))
	if w.Code != http.StatusServiceUnavailable {
		t.Fatalf("status = %d, want 503 when no transcriber is configured", w.Code)
	}
}

func TestVoiceTranscribe_ReturnsText(t *testing.T) {
	w := httptest.NewRecorder()
	NewVoiceHandler(fakeTranscriber{text: "Ahmed agreed the API deadline is October 12"}).Transcribe(w, voiceUpload(t))
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), "October 12") {
		t.Fatalf("status = %d body = %s", w.Code, w.Body.String())
	}
}
