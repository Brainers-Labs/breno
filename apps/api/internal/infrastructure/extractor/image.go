package extractor

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"
)

type ImageVisionConfig struct {
	// Gemini is tried first, to match the chat default (GEMINI > QWEN > GLM), so
	// one GEMINI_API_KEY is enough to read images. It speaks the same OpenAI-style
	// chat protocol as the others, over Gemini's compatibility endpoint.
	GeminiAPIKey   string
	GeminiBaseURL  string
	GeminiModel    string
	QwenAPIKey     string
	QwenBaseURL    string
	OpenAIAPIKey   string
	OpenAIBaseURL  string
	HTTPClient     *http.Client
	MockResponseFn func(ctx context.Context, mime string, data []byte) (string, error)
}

type ImageVisionExtractor struct {
	cfg ImageVisionConfig
}

func NewImageVisionExtractor(cfg ...ImageVisionConfig) *ImageVisionExtractor {
	var c ImageVisionConfig
	if len(cfg) > 0 {
		c = cfg[0]
	}

	if c.GeminiAPIKey == "" {
		c.GeminiAPIKey = os.Getenv("GEMINI_API_KEY")
	}
	if c.GeminiBaseURL == "" {
		c.GeminiBaseURL = os.Getenv("GEMINI_API_BASE")
		if c.GeminiBaseURL == "" {
			c.GeminiBaseURL = "https://generativelanguage.googleapis.com/v1beta/openai"
		}
	}
	if c.GeminiModel == "" {
		c.GeminiModel = os.Getenv("GEMINI_VISION_MODEL")
		if c.GeminiModel == "" {
			c.GeminiModel = os.Getenv("GEMINI_MODEL_NAME")
		}
		if c.GeminiModel == "" {
			c.GeminiModel = "gemini-flash-latest"
		}
	}
	if c.QwenAPIKey == "" {
		c.QwenAPIKey = os.Getenv("QWEN_API_KEY")
	}
	if c.QwenBaseURL == "" {
		c.QwenBaseURL = os.Getenv("QWEN_API_BASE")
		if c.QwenBaseURL == "" {
			c.QwenBaseURL = "https://dashscope-intl.aliyuncs.com/compatible-mode/v1"
		}
	}
	if c.OpenAIAPIKey == "" {
		c.OpenAIAPIKey = os.Getenv("OPENAI_API_KEY")
	}
	if c.OpenAIBaseURL == "" {
		c.OpenAIBaseURL = os.Getenv("OPENAI_API_BASE")
		if c.OpenAIBaseURL == "" {
			c.OpenAIBaseURL = "https://api.openai.com/v1"
		}
	}
	if c.HTTPClient == nil {
		c.HTTPClient = &http.Client{Timeout: 90 * time.Second}
	}

	return &ImageVisionExtractor{cfg: c}
}

// Configured reports whether a vision provider is set up (or a test stub).
func (e *ImageVisionExtractor) Configured() bool {
	return e.cfg.MockResponseFn != nil || e.cfg.GeminiAPIKey != "" || e.cfg.QwenAPIKey != "" || e.cfg.OpenAIAPIKey != ""
}

func (e *ImageVisionExtractor) Supports(mime string) bool {
	m := strings.ToLower(strings.TrimSpace(mime))
	return m == "image/png" || m == "image/jpeg" || m == "image/jpg" || m == "image/webp"
}

func (e *ImageVisionExtractor) Extract(ctx context.Context, file io.Reader) (ExtractedDocument, error) {
	data, err := io.ReadAll(file)
	if err != nil {
		return ExtractedDocument{}, fmt.Errorf("read image stream: %w", err)
	}

	if len(data) == 0 {
		return ExtractedDocument{}, fmt.Errorf("empty image data")
	}

	// Detect image format from magic bytes
	detectedMime := "image/png"
	if len(data) >= 3 && data[0] == 0xFF && data[1] == 0xD8 && data[2] == 0xFF {
		detectedMime = "image/jpeg"
	} else if len(data) >= 12 && string(data[0:4]) == "RIFF" && string(data[8:12]) == "WEBP" {
		detectedMime = "image/webp"
	}

	if text, attempted, _ := e.tryVision(ctx, detectedMime, data); attempted && text != "" {
		return buildExtractedDoc(text, detectedMime), nil
	}

	// If no vision API key configured or calls failed, provide structured image placeholder
	placeholder := fmt.Sprintf("[Captured Screenshot: %s (%d bytes)]\n(Vision OCR API key not configured or call failed. Uploaded as binary attachment.)", detectedMime, len(data))
	return buildExtractedDoc(placeholder, detectedMime), nil
}

// ExtractText is Extract for callers that need real content and must know
// when they didn't get it, rather than a labeled placeholder: mobile photo
// capture shows the extracted text for someone to remember, so silently
// handing back "(Vision OCR API key not configured...)" as if it were their
// photo's content would be exactly the fabricated behavior this product
// avoids. Returns ErrVisionUnavailable when no vision provider is configured,
// or a configured one failed or returned nothing usable.
func (e *ImageVisionExtractor) ExtractText(ctx context.Context, file io.Reader) (string, error) {
	data, err := io.ReadAll(file)
	if err != nil {
		return "", fmt.Errorf("read image stream: %w", err)
	}
	if len(data) == 0 {
		return "", fmt.Errorf("empty image data")
	}
	detectedMime := "image/png"
	if len(data) >= 3 && data[0] == 0xFF && data[1] == 0xD8 && data[2] == 0xFF {
		detectedMime = "image/jpeg"
	} else if len(data) >= 12 && string(data[0:4]) == "RIFF" && string(data[8:12]) == "WEBP" {
		detectedMime = "image/webp"
	}
	text, attempted, lastErr := e.tryVision(ctx, detectedMime, data)
	if !attempted || strings.TrimSpace(text) == "" {
		if lastErr != nil {
			return "", fmt.Errorf("%w: %v", ErrVisionUnavailable, lastErr)
		}
		return "", ErrVisionUnavailable
	}
	return SanitizeText(text), nil
}

// ErrVisionUnavailable: no vision provider is configured, or the call to it
// failed.
var ErrVisionUnavailable = fmt.Errorf("vision extraction is not available")

// tryVision runs the configured vision providers in the same order and with
// the same "keep trying on failure" fallthrough as Extract. attempted is
// true once anything was configured to try, whether or not it worked —
// Extract uses that (plus a non-empty result) to decide between real text
// and the placeholder; ExtractText uses it to tell "nothing configured"
// from "configured but it failed", and returns lastErr for the latter.
func (e *ImageVisionExtractor) tryVision(ctx context.Context, mimeType string, data []byte) (text string, attempted bool, lastErr error) {
	if e.cfg.MockResponseFn != nil {
		text, lastErr = e.cfg.MockResponseFn(ctx, mimeType, data)
		return text, true, lastErr
	}
	if e.cfg.GeminiAPIKey != "" {
		attempted = true
		if t, err := e.extractWithVisionAPI(ctx, e.cfg.GeminiBaseURL, e.cfg.GeminiAPIKey, e.cfg.GeminiModel, mimeType, data); err == nil && t != "" {
			return t, true, nil
		} else if err != nil {
			lastErr = err
		}
	}
	if e.cfg.QwenAPIKey != "" {
		attempted = true
		var err error
		if text, err = e.extractWithVisionAPI(ctx, e.cfg.QwenBaseURL, e.cfg.QwenAPIKey, "qwen-vl-plus", mimeType, data); err == nil && text != "" {
			return text, true, nil
		}
		lastErr = err
	}
	if e.cfg.OpenAIAPIKey != "" {
		attempted = true
		if t, err := e.extractWithVisionAPI(ctx, e.cfg.OpenAIBaseURL, e.cfg.OpenAIAPIKey, "gpt-4o-mini", mimeType, data); err == nil && t != "" {
			return t, true, nil
		} else if err != nil {
			lastErr = err
		}
	}
	return "", attempted, lastErr
}

func (e *ImageVisionExtractor) extractWithVisionAPI(ctx context.Context, baseURL, apiKey, model, mimeType string, data []byte) (string, error) {
	b64 := base64.StdEncoding.EncodeToString(data)
	dataURI := fmt.Sprintf("data:%s;base64,%s", mimeType, b64)

	systemPrompt := "You are an OCR and screenshot perception engine for Breno. " +
		"Extract all visible text accurately: titles, paragraphs, tables, chat messages, dates, deadlines, commitments, and action items. " +
		"Preserve wording and layout. Output the extracted text directly without conversational conversational filler or markdown wrapping if unnecessary."

	reqBody := map[string]any{
		"model": model,
		"messages": []map[string]any{
			{
				"role": "user",
				"content": []any{
					map[string]any{
						"type": "text",
						"text": systemPrompt,
					},
					map[string]any{
						"type": "image_url",
						"image_url": map[string]any{
							"url": dataURI,
						},
					},
				},
			},
		},
		"max_tokens": 2048,
	}

	payload, err := json.Marshal(reqBody)
	if err != nil {
		return "", err
	}

	url := strings.TrimRight(baseURL, "/") + "/chat/completions"
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(payload))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+apiKey)

	resp, err := e.cfg.HTTPClient.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		body, _ := io.ReadAll(resp.Body)
		return "", fmt.Errorf("vision API returned status %d: %s", resp.StatusCode, string(body))
	}

	var chatResp struct {
		Choices []struct {
			Message struct {
				Content string `json:"content"`
			} `json:"message"`
		} `json:"choices"`
	}

	if err := json.NewDecoder(resp.Body).Decode(&chatResp); err != nil {
		return "", err
	}

	if len(chatResp.Choices) == 0 {
		return "", fmt.Errorf("no response choices returned from vision model")
	}

	return strings.TrimSpace(chatResp.Choices[0].Message.Content), nil
}

func buildExtractedDoc(rawText, mimeType string) ExtractedDocument {
	cleaned := SanitizeText(rawText)
	words := len(strings.Fields(cleaned))
	chars := len(cleaned)

	return ExtractedDocument{
		RawText:        cleaned,
		PageCount:      1,
		WordCount:      words,
		CharacterCount: chars,
		Language:       "en",
		Metadata: map[string]string{
			"source_type": "screenshot",
			"mime_type":   mimeType,
			"extractor":   "vision_ocr",
		},
	}
}
