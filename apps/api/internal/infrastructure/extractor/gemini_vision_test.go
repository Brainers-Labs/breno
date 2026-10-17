package extractor_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"company-brain/api/internal/infrastructure/extractor"
)

// visionServer answers like an OpenAI-style chat endpoint and records what it
// was sent, so a test can assert on the request without a real provider.
func visionServer(t *testing.T, status int, reply string, got *map[string]any, gotAuth, gotPath *string) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		*gotAuth, *gotPath = r.Header.Get("Authorization"), r.URL.Path
		_ = json.NewDecoder(r.Body).Decode(got)
		w.WriteHeader(status)
		if status == http.StatusOK {
			_ = json.NewEncoder(w).Encode(map[string]any{
				"choices": []map[string]any{{"message": map[string]any{"content": reply}}},
			})
		}
	}))
}

func clearOtherVisionKeys(t *testing.T) {
	t.Helper()
	for _, k := range []string{"QWEN_API_KEY", "OPENAI_API_KEY", "GEMINI_API_KEY"} {
		t.Setenv(k, "")
	}
}

// One GEMINI_API_KEY is enough to read an image: the request goes to Gemini's
// OpenAI-compatible chat endpoint with the key and the configured model, and
// carries the image as a data URI.
func TestImageVision_GeminiAloneReadsAnImage(t *testing.T) {
	clearOtherVisionKeys(t)
	var body map[string]any
	var auth, path string
	srv := visionServer(t, http.StatusOK, "Invoice 2291, due 30 October", &body, &auth, &path)
	defer srv.Close()

	e := extractor.NewImageVisionExtractor(extractor.ImageVisionConfig{
		GeminiAPIKey: "gem-key", GeminiBaseURL: srv.URL, GeminiModel: "gemini-test-model",
	})
	if !e.Configured() {
		t.Fatal("a Gemini key alone must count as a configured vision provider")
	}
	text, err := e.ExtractText(context.Background(), bytes.NewReader(fakePNG()))
	if err != nil || text != "Invoice 2291, due 30 October" {
		t.Fatalf("text = %q, err = %v", text, err)
	}
	if auth != "Bearer gem-key" || path != "/chat/completions" {
		t.Fatalf("auth = %q, path = %q", auth, path)
	}
	if body["model"] != "gemini-test-model" {
		t.Fatalf("model = %v", body["model"])
	}
	if !strings.Contains(toJSON(t, body), "data:image/png;base64,") {
		t.Fatal("the image was not sent as a data URI")
	}
}

// When Gemini fails, the next configured provider still gets a turn, and the
// caller still gets real text rather than a placeholder.
func TestImageVision_FallsThroughWhenGeminiFails(t *testing.T) {
	clearOtherVisionKeys(t)
	var b1, b2 map[string]any
	var a1, p1, a2, p2 string
	gemini := visionServer(t, http.StatusInternalServerError, "", &b1, &a1, &p1)
	defer gemini.Close()
	qwen := visionServer(t, http.StatusOK, "from the fallback", &b2, &a2, &p2)
	defer qwen.Close()

	e := extractor.NewImageVisionExtractor(extractor.ImageVisionConfig{
		GeminiAPIKey: "g", GeminiBaseURL: gemini.URL,
		QwenAPIKey: "q", QwenBaseURL: qwen.URL,
	})
	text, err := e.ExtractText(context.Background(), bytes.NewReader(fakePNG()))
	if err != nil || text != "from the fallback" {
		t.Fatalf("text = %q, err = %v", text, err)
	}
	if a1 != "Bearer g" || a2 != "Bearer q" {
		t.Fatalf("both providers should have been tried in order, got %q then %q", a1, a2)
	}
}

// A configured Gemini that fails with nothing behind it is an error the caller
// can see, never a made-up transcription.
func TestImageVision_GeminiFailureIsReportedNotFaked(t *testing.T) {
	clearOtherVisionKeys(t)
	var b map[string]any
	var a, p string
	srv := visionServer(t, http.StatusTooManyRequests, "", &b, &a, &p)
	defer srv.Close()

	e := extractor.NewImageVisionExtractor(extractor.ImageVisionConfig{GeminiAPIKey: "g", GeminiBaseURL: srv.URL})
	if _, err := e.ExtractText(context.Background(), bytes.NewReader(fakePNG())); err == nil {
		t.Fatal("expected an error when the only provider fails")
	}
}

func toJSON(t *testing.T, v any) string {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}
