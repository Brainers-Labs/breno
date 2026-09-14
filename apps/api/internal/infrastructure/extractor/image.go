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

	if e.cfg.MockResponseFn != nil {
		text, err := e.cfg.MockResponseFn(ctx, detectedMime, data)
		if err != nil {
			return ExtractedDocument{}, err
		}
		return buildExtractedDoc(text, detectedMime), nil
	}

	// Try Qwen-VL first if API key is present
	if e.cfg.QwenAPIKey != "" {
		text, err := e.extractWithVisionAPI(ctx, e.cfg.QwenBaseURL, e.cfg.QwenAPIKey, "qwen-vl-plus", detectedMime, data)
		if err == nil && text != "" {
			return buildExtractedDoc(text, detectedMime), nil
		}
	}

	// Fallback to OpenAI Vision (gpt-4o-mini)
	if e.cfg.OpenAIAPIKey != "" {
		text, err := e.extractWithVisionAPI(ctx, e.cfg.OpenAIBaseURL, e.cfg.OpenAIAPIKey, "gpt-4o-mini", detectedMime, data)
		if err == nil && text != "" {
			return buildExtractedDoc(text, detectedMime), nil
		}
	}

	// If no vision API key configured or calls failed, provide structured image placeholder
	placeholder := fmt.Sprintf("[Captured Screenshot: %s (%d bytes)]\n(Vision OCR API key not configured or call failed. Uploaded as binary attachment.)", detectedMime, len(data))
	return buildExtractedDoc(placeholder, detectedMime), nil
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
