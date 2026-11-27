package providers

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

const (
	// geminiInlineLimit is the largest audio sent inside the request body.
	// Gemini caps a whole request at about 20 MB, base64 adds a third, so
	// anything above this goes through the Files API instead.
	geminiInlineLimit = 12 << 20

	// geminiAudioTokensPerSecond is how Gemini counts audio: 32 tokens per
	// second, which lets the response's token usage stand in for a duration
	// the API does not report.
	geminiAudioTokensPerSecond = 32

	// transcribePrompt asks for the speech as spoken. It names no language:
	// the model recognises the language itself, and naming one makes it
	// translate or mis-transcribe everything else.
	transcribePrompt = "Transcribe this recording verbatim, in the language or languages actually spoken. " +
		"Do not translate. Keep each language in its own script. " +
		"Return only the transcript text, with no timestamps, speaker labels, or commentary. " +
		"If there is no speech, return an empty response."

	videoPrompt = "Transcribe everything that is said in this video verbatim, in the language or languages actually spoken. " +
		"Do not translate. Return only the transcript text, with no timestamps or commentary. " +
		"If the video has no speech, describe in a few sentences what it shows and says on screen."
)

func (t *GeminiTranscriber) apiBase() string {
	if t.cfg.APIBase != "" {
		return strings.TrimRight(t.cfg.APIBase, "/")
	}
	return "https://generativelanguage.googleapis.com/v1beta"
}

func (t *GeminiTranscriber) model() string {
	if t.cfg.ModelName != "" {
		return t.cfg.ModelName
	}
	return "gemini-3.1-flash-lite"
}

// uploadBase is the Files API upload origin matching apiBase.
func (t *GeminiTranscriber) uploadBase() string {
	return strings.Replace(t.apiBase(), "/v1beta", "/upload/v1beta", 1)
}

type geminiResult struct {
	Candidates []struct {
		Content struct {
			Parts []struct {
				Text string `json:"text"`
			} `json:"parts"`
		} `json:"content"`
	} `json:"candidates"`
	UsageMetadata struct {
		PromptTokensDetails []struct {
			Modality   string `json:"modality"`
			TokenCount int    `json:"tokenCount"`
		} `json:"promptTokensDetails"`
	} `json:"usageMetadata"`
}

// generate runs one generateContent call and returns the text and the audio
// length it implies (0 when the response does not say).
func (t *GeminiTranscriber) generate(ctx context.Context, parts []map[string]interface{}) (string, int, error) {
	payload, err := json.Marshal(map[string]interface{}{
		"contents": []map[string]interface{}{{"parts": parts}},
	})
	if err != nil {
		return "", 0, fmt.Errorf("gemini transcribe: marshal request: %w", err)
	}
	endpoint := fmt.Sprintf("%s/models/%s:generateContent?key=%s", t.apiBase(), t.model(), url.QueryEscape(t.cfg.APIKey))

	var respBody []byte
	for attempt := 1; ; attempt++ {
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(payload))
		if err != nil {
			return "", 0, err
		}
		req.Header.Set("Content-Type", "application/json")
		resp, err := (&http.Client{Timeout: 10 * time.Minute}).Do(req)
		if err == nil {
			respBody, _ = io.ReadAll(resp.Body)
			resp.Body.Close() // #nosec G104 -- best-effort cleanup; the primary error is returned
			if resp.StatusCode == http.StatusOK {
				break
			}
			// Rate limits and overloads clear; a bad key or request does not.
			if (resp.StatusCode != http.StatusTooManyRequests && resp.StatusCode < 500) || attempt >= 3 {
				return "", 0, fmt.Errorf("gemini transcribe: status %d: %s", resp.StatusCode, truncateForError(respBody))
			}
		} else if attempt >= 3 || ctx.Err() != nil {
			return "", 0, fmt.Errorf("gemini transcribe: request failed: %w", err)
		}
		select {
		case <-ctx.Done():
			return "", 0, ctx.Err()
		case <-time.After(time.Duration(attempt*attempt) * 2 * time.Second):
		}
	}

	var result geminiResult
	if err := json.Unmarshal(respBody, &result); err != nil {
		return "", 0, fmt.Errorf("gemini transcribe: parse response: %w", err)
	}
	if len(result.Candidates) == 0 {
		return "", 0, fmt.Errorf("gemini transcribe: no transcript returned")
	}
	var text strings.Builder
	for _, p := range result.Candidates[0].Content.Parts {
		text.WriteString(p.Text)
	}
	seconds := 0
	for _, d := range result.UsageMetadata.PromptTokensDetails {
		if strings.EqualFold(d.Modality, "AUDIO") && d.TokenCount > 0 {
			seconds = d.TokenCount / geminiAudioTokensPerSecond
		}
	}
	return strings.TrimSpace(text.String()), seconds, nil
}

func truncateForError(b []byte) string {
	if len(b) > 300 {
		return string(b[:300]) + "…"
	}
	return string(b)
}

// audioPart returns the request part carrying audio: inline for a small file,
// a Files API reference for a large one. cleanup deletes any uploaded file.
func (t *GeminiTranscriber) audioPart(ctx context.Context, data []byte, mimeType string) (part map[string]interface{}, cleanup func(), err error) {
	if len(data) <= geminiInlineLimit {
		return map[string]interface{}{"inline_data": map[string]string{
			"mime_type": mimeType,
			"data":      base64.StdEncoding.EncodeToString(data),
		}}, func() {}, nil
	}
	uri, name, err := t.uploadFile(ctx, data, mimeType)
	if err != nil {
		return nil, nil, err
	}
	return map[string]interface{}{"file_data": map[string]string{"mime_type": mimeType, "file_uri": uri}},
		func() { t.deleteFile(name) }, nil
}

// uploadFile sends data to the Files API (resumable upload) and waits until
// the file is ready to be used. It returns the file's URI and resource name.
func (t *GeminiTranscriber) uploadFile(ctx context.Context, data []byte, mimeType string) (uri, name string, err error) {
	key := url.QueryEscape(t.cfg.APIKey)
	client := &http.Client{Timeout: 10 * time.Minute}

	start, err := http.NewRequestWithContext(ctx, http.MethodPost, t.uploadBase()+"/files?key="+key,
		strings.NewReader(`{"file":{"display_name":"breno-recording"}}`))
	if err != nil {
		return "", "", err
	}
	start.Header.Set("X-Goog-Upload-Protocol", "resumable")
	start.Header.Set("X-Goog-Upload-Command", "start")
	start.Header.Set("X-Goog-Upload-Header-Content-Length", fmt.Sprint(len(data)))
	start.Header.Set("X-Goog-Upload-Header-Content-Type", mimeType)
	start.Header.Set("Content-Type", "application/json")
	resp, err := client.Do(start)
	if err != nil {
		return "", "", fmt.Errorf("gemini files: start upload: %w", err)
	}
	io.Copy(io.Discard, resp.Body) // #nosec G104 -- best-effort cleanup; the primary error is returned
	resp.Body.Close() // #nosec G104 -- best-effort cleanup; the primary error is returned
	uploadURL := resp.Header.Get("X-Goog-Upload-URL")
	if resp.StatusCode != http.StatusOK || uploadURL == "" {
		return "", "", fmt.Errorf("gemini files: start upload: status %d", resp.StatusCode)
	}

	send, err := http.NewRequestWithContext(ctx, http.MethodPost, uploadURL, bytes.NewReader(data))
	if err != nil {
		return "", "", err
	}
	send.Header.Set("X-Goog-Upload-Offset", "0")
	send.Header.Set("X-Goog-Upload-Command", "upload, finalize")
	resp, err = client.Do(send)
	if err != nil {
		return "", "", fmt.Errorf("gemini files: upload: %w", err)
	}
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close() // #nosec G104 -- best-effort cleanup; the primary error is returned
	if resp.StatusCode != http.StatusOK {
		return "", "", fmt.Errorf("gemini files: upload: status %d: %s", resp.StatusCode, truncateForError(body))
	}
	var up struct {
		File struct {
			Name  string `json:"name"`
			URI   string `json:"uri"`
			State string `json:"state"`
		} `json:"file"`
	}
	if err := json.Unmarshal(body, &up); err != nil || up.File.URI == "" {
		return "", "", fmt.Errorf("gemini files: unexpected upload response")
	}

	// Audio is processed after upload; using it earlier fails.
	state := up.File.State
	for i := 0; state != "ACTIVE" && i < 60; i++ {
		if state == "FAILED" {
			return "", "", fmt.Errorf("gemini files: the file could not be processed")
		}
		select {
		case <-ctx.Done():
			return "", "", ctx.Err()
		case <-time.After(2 * time.Second):
		}
		get, _ := http.NewRequestWithContext(ctx, http.MethodGet, t.apiBase()+"/"+up.File.Name+"?key="+key, nil)
		r, gerr := client.Do(get)
		if gerr != nil {
			continue
		}
		var st struct {
			State string `json:"state"`
		}
		if err := json.NewDecoder(r.Body).Decode(&st); err != nil {
			_ = r.Body.Close()
			return "", "", fmt.Errorf("gemini files: read processing state: %w", err)
		}
		r.Body.Close() // #nosec G104 -- best-effort cleanup; the primary error is returned
		state = st.State
	}
	if state != "ACTIVE" {
		return "", "", fmt.Errorf("gemini files: the file was not ready in time")
	}
	return up.File.URI, up.File.Name, nil
}

// deleteFile removes an uploaded file; best effort (files expire on their own).
func (t *GeminiTranscriber) deleteFile(name string) {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodDelete, t.apiBase()+"/"+name+"?key="+url.QueryEscape(t.cfg.APIKey), nil)
	if err != nil {
		return
	}
	if r, err := http.DefaultClient.Do(req); err == nil {
		r.Body.Close() // #nosec G104 -- best-effort cleanup; the primary error is returned
	}
}

// TranscribeVideoURL transcribes a public YouTube video straight from its
// address: Gemini reads the video itself, so the server needs no downloader
// (yt-dlp is blocked from datacenter addresses and is not in the production
// image) and no caption track needs to exist.
func (t *GeminiTranscriber) TranscribeVideoURL(ctx context.Context, videoURL string) (TranscribeResponse, error) {
	text, seconds, err := t.generate(ctx, []map[string]interface{}{
		{"file_data": map[string]string{"file_uri": videoURL}},
		{"text": videoPrompt},
	})
	if err != nil {
		return TranscribeResponse{}, err
	}
	if text == "" {
		return TranscribeResponse{}, fmt.Errorf("gemini transcribe: the video produced no text")
	}
	return TranscribeResponse{Text: text, DurationSeconds: seconds}, nil
}

// transcribeBytes is the shared tail of Transcribe: send audio, return text.
func (t *GeminiTranscriber) transcribeBytes(ctx context.Context, audio []byte, mimeType string) (TranscribeResponse, error) {
	part, cleanup, err := t.audioPart(ctx, audio, mimeType)
	if err != nil {
		return TranscribeResponse{}, err
	}
	defer cleanup()
	text, seconds, err := t.generate(ctx, []map[string]interface{}{part, {"text": transcribePrompt}})
	if err != nil {
		return TranscribeResponse{}, err
	}
	if text == "" {
		return TranscribeResponse{}, fmt.Errorf("gemini transcribe: no transcript returned")
	}
	if seconds == 0 {
		// The response did not report audio tokens; assume a modest length
		// rather than none so usage is never recorded as zero.
		seconds = 120
	}
	return TranscribeResponse{Text: text, DurationSeconds: seconds}, nil
}

// readAudio loads the bytes and MIME type for a request's file or URL.
func (t *GeminiTranscriber) readAudio(ctx context.Context, req TranscribeRequest) ([]byte, string, error) {
	switch {
	case req.FilePath != "":
		b, err := os.ReadFile(req.FilePath)
		if err != nil {
			return nil, "", fmt.Errorf("failed to read file %s: %w", req.FilePath, err)
		}
		return b, geminiAudioMimeType(req.FilePath), nil
	case req.AudioURL != "":
		b, err := downloadAudio(ctx, req.AudioURL)
		if err != nil {
			return nil, "", err
		}
		return b, geminiAudioMimeType(req.AudioURL), nil
	}
	return nil, "", fmt.Errorf("either FilePath or AudioURL is required for Gemini transcription")
}
