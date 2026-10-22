package providers

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"company-brain/api/internal/config"
)

// fakeGemini serves generateContent and the Files API, recording what it was sent.
type fakeGemini struct {
	srv        *httptest.Server
	generate   atomic.Int32
	uploads    atomic.Int32
	deletes    atomic.Int32
	failFirstN int32
	lastBody   atomic.Value // string
	audioTok   int
}

func newFakeGemini(t *testing.T) *fakeGemini {
	f := &fakeGemini{audioTok: 32 * 90} // 90 seconds of audio
	mux := http.NewServeMux()
	mux.HandleFunc("/v1beta/models/", func(w http.ResponseWriter, r *http.Request) {
		n := f.generate.Add(1)
		b, _ := io.ReadAll(r.Body)
		f.lastBody.Store(string(b))
		if n <= f.failFirstN {
			w.WriteHeader(http.StatusTooManyRequests)
			return
		}
		fmt.Fprintf(w, `{"candidates":[{"content":{"parts":[{"text":"  hello world  "}]}}],
			"usageMetadata":{"promptTokensDetails":[{"modality":"TEXT","tokenCount":40},{"modality":"AUDIO","tokenCount":%d}]}}`, f.audioTok)
	})
	mux.HandleFunc("/upload/v1beta/files", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Goog-Upload-URL", f.srv.URL+"/upload-target")
	})
	mux.HandleFunc("/upload-target", func(w http.ResponseWriter, r *http.Request) {
		f.uploads.Add(1)
		io.Copy(io.Discard, r.Body)
		fmt.Fprint(w, `{"file":{"name":"files/abc","uri":"https://files.example/abc","state":"ACTIVE"}}`)
	})
	mux.HandleFunc("/v1beta/files/abc", func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodDelete {
			f.deletes.Add(1)
		}
	})
	f.srv = httptest.NewServer(mux)
	t.Cleanup(f.srv.Close)
	return f
}

func (f *fakeGemini) transcriber() *GeminiTranscriber {
	return &GeminiTranscriber{cfg: config.TranscribeConfig{APIKey: "k", APIBase: f.srv.URL + "/v1beta", ModelName: "m"}}
}

func writeAudio(t *testing.T, size int) string {
	p := filepath.Join(t.TempDir(), "a.m4a")
	if err := os.WriteFile(p, make([]byte, size), 0o600); err != nil {
		t.Fatal(err)
	}
	return p
}

// A short recording goes inline, and the seconds come from the response's
// audio tokens, not from a hard-coded 120.
func TestGeminiTranscribe_SmallAudioIsInlineAndDurationComesFromTokens(t *testing.T) {
	f := newFakeGemini(t)
	resp, err := f.transcriber().Transcribe(context.Background(), TranscribeRequest{FilePath: writeAudio(t, 2<<20)})
	if err != nil {
		t.Fatal(err)
	}
	if resp.Text != "hello world" {
		t.Errorf("text = %q, want it trimmed", resp.Text)
	}
	if resp.DurationSeconds != 90 {
		t.Errorf("duration = %d, want 90 (from 2880 audio tokens)", resp.DurationSeconds)
	}
	if f.uploads.Load() != 0 {
		t.Error("a small file must not use the Files API")
	}
	body := f.lastBody.Load().(string)
	if !strings.Contains(body, "inline_data") {
		t.Error("a small file must be sent inline")
	}
}

// A recording too big to inline goes through the Files API and the uploaded
// copy is deleted afterwards.
func TestGeminiTranscribe_LargeAudioUsesTheFilesAPIAndCleansUp(t *testing.T) {
	f := newFakeGemini(t)
	resp, err := f.transcriber().Transcribe(context.Background(), TranscribeRequest{FilePath: writeAudio(t, geminiInlineLimit+1024)})
	if err != nil {
		t.Fatal(err)
	}
	if resp.Text != "hello world" || f.uploads.Load() != 1 {
		t.Fatalf("text=%q uploads=%d, want one upload", resp.Text, f.uploads.Load())
	}
	body := f.lastBody.Load().(string)
	if !strings.Contains(body, "file_uri") || strings.Contains(body, "inline_data") {
		t.Errorf("a large file must be referenced by uri, not inlined: %.200s", body)
	}
	if f.deletes.Load() != 1 {
		t.Errorf("the uploaded file was deleted %d times, want 1", f.deletes.Load())
	}
}

// The prompt must not name a language (or the model translates), and must say
// not to translate: that is how every language the model knows is supported.
func TestGeminiTranscribe_PromptIsLanguageNeutral(t *testing.T) {
	f := newFakeGemini(t)
	if _, err := f.transcriber().Transcribe(context.Background(), TranscribeRequest{FilePath: writeAudio(t, 1024)}); err != nil {
		t.Fatal(err)
	}
	var sent struct {
		Contents []struct {
			Parts []struct {
				Text string `json:"text"`
			} `json:"parts"`
		} `json:"contents"`
	}
	json.Unmarshal([]byte(f.lastBody.Load().(string)), &sent)
	var prompt string
	for _, p := range sent.Contents[0].Parts {
		prompt += p.Text
	}
	low := strings.ToLower(prompt)
	for _, banned := range []string{"english", "in en", "language: "} {
		if strings.Contains(low, banned) {
			t.Errorf("prompt names a language (%q): %s", banned, prompt)
		}
	}
	if !strings.Contains(low, "do not translate") || !strings.Contains(low, "language or languages actually spoken") {
		t.Errorf("prompt must ask for the spoken language untranslated: %s", prompt)
	}
}

func TestGeminiTranscribe_RetriesARateLimit(t *testing.T) {
	f := newFakeGemini(t)
	f.failFirstN = 1
	resp, err := f.transcriber().Transcribe(context.Background(), TranscribeRequest{FilePath: writeAudio(t, 1024)})
	if err != nil || resp.Text == "" {
		t.Fatalf("err=%v text=%q, want success after one retry", err, resp.Text)
	}
	if f.generate.Load() != 2 {
		t.Errorf("generateContent called %d times, want 2", f.generate.Load())
	}
}

func TestGeminiTranscribeVideoURL_SendsTheAddressNotAFile(t *testing.T) {
	f := newFakeGemini(t)
	resp, err := f.transcriber().TranscribeVideoURL(context.Background(), "https://www.youtube.com/watch?v=abc")
	if err != nil || resp.Text != "hello world" {
		t.Fatalf("err=%v text=%q", err, resp.Text)
	}
	body := f.lastBody.Load().(string)
	if !strings.Contains(body, `"file_uri":"https://www.youtube.com/watch?v=abc"`) {
		t.Errorf("the video address was not sent as file_uri: %.300s", body)
	}
	if f.uploads.Load() != 0 {
		t.Error("a video link must not be downloaded and uploaded")
	}
}

func TestGeminiTranscribe_NoSpeechIsAnErrorNotEmptyText(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `{"candidates":[{"content":{"parts":[{"text":"   "}]}}]}`)
	}))
	defer srv.Close()
	tr := &GeminiTranscriber{cfg: config.TranscribeConfig{APIKey: "k", APIBase: srv.URL + "/v1beta"}}
	if _, err := tr.Transcribe(context.Background(), TranscribeRequest{FilePath: writeAudio(t, 1024)}); err == nil {
		t.Fatal("silence must not become an empty transcript that is saved as knowledge")
	}
}
