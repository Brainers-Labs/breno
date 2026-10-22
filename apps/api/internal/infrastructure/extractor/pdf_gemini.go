package extractor

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"
)

// PDFReader reads a whole PDF that the built-in parser cannot open (newer PDF
// versions with compressed object streams, unusual encodings). It returns the
// text in reading order.
type PDFReader interface {
	ReadPDF(ctx context.Context, data []byte) (string, error)
}

// maxInlinePDF is the largest PDF sent in one request: Gemini accepts about
// 20 MB of request body and base64 adds a third.
const maxInlinePDF = 14 << 20

const pdfReadPrompt = "Extract all the text from this PDF document, in reading order, in the language it is written in. " +
	"Keep headings, lists and tables as plain text, one table row per line. Do not summarise, translate or comment. " +
	"Mark each page with a line like '--- Page N ---'. Return only the text."

// GeminiPDFReader reads PDFs with Gemini's native document understanding.
type GeminiPDFReader struct {
	apiKey string
	base   string
	model  string
	client *http.Client
}

// NewGeminiPDFReader returns nil when no Gemini key is configured.
func NewGeminiPDFReader() PDFReader {
	key := os.Getenv("GEMINI_API_KEY")
	if key == "" {
		return nil
	}
	model := os.Getenv("GEMINI_VISION_MODEL")
	if model == "" {
		model = os.Getenv("GEMINI_MODEL_NAME")
	}
	if model == "" {
		model = "gemini-flash-latest"
	}
	return &GeminiPDFReader{
		apiKey: key,
		base:   "https://generativelanguage.googleapis.com/v1beta",
		model:  model,
		client: &http.Client{Timeout: 5 * time.Minute},
	}
}

func (g *GeminiPDFReader) ReadPDF(ctx context.Context, data []byte) (string, error) {
	if len(data) > maxInlinePDF {
		return "", fmt.Errorf("this PDF is too large (%d MB) to be read by the fallback reader", len(data)>>20)
	}
	body, err := json.Marshal(map[string]any{
		"contents": []map[string]any{{"parts": []map[string]any{
			{"inline_data": map[string]string{"mime_type": "application/pdf", "data": base64.StdEncoding.EncodeToString(data)}},
			{"text": pdfReadPrompt},
		}}},
	})
	if err != nil {
		return "", err
	}
	var lastErr error
	for attempt := 0; attempt < 3; attempt++ {
		if attempt > 0 {
			select {
			case <-ctx.Done():
				return "", ctx.Err()
			case <-time.After(time.Duration(attempt*attempt) * 2 * time.Second):
			}
		}
		text, retry, err := g.once(ctx, body)
		if err == nil {
			return text, nil
		}
		lastErr = err
		if !retry {
			break
		}
	}
	return "", lastErr
}

func (g *GeminiPDFReader) once(ctx context.Context, body []byte) (text string, retry bool, err error) {
	endpoint := fmt.Sprintf("%s/models/%s:generateContent?key=%s", g.base, g.model, url.QueryEscape(g.apiKey))
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(body))
	if err != nil {
		return "", false, err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := g.client.Do(req)
	if err != nil {
		return "", true, fmt.Errorf("read PDF: request failed: %w", err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusOK {
		retry := resp.StatusCode == 429 || resp.StatusCode >= 500
		return "", retry, fmt.Errorf("read PDF: status %d", resp.StatusCode)
	}
	var out struct {
		Candidates []struct {
			Content struct {
				Parts []struct {
					Text string `json:"text"`
				} `json:"parts"`
			} `json:"content"`
		} `json:"candidates"`
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		return "", false, fmt.Errorf("read PDF: parse response: %w", err)
	}
	var sb strings.Builder
	for _, c := range out.Candidates {
		for _, p := range c.Content.Parts {
			sb.WriteString(p.Text)
		}
		break
	}
	return strings.TrimSpace(sb.String()), false, nil
}
