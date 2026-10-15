package providers

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"company-brain/api/internal/config"
	"company-brain/api/internal/shared/httpclient"
)

type TranscribeRequest struct {
	AudioURL string
	FilePath string
}

type TranscribeResponse struct {
	Text            string
	DurationSeconds int
}

type Transcriber interface {
	Transcribe(ctx context.Context, req TranscribeRequest) (TranscribeResponse, error)
	// SupportsLocalFile reports whether this provider can transcribe a local
	// file directly (uploaded as bytes) as opposed to requiring a remote,
	// fetchable AudioURL. DashScope's async job API fetches the URL itself
	// and cannot be handed bytes, so a caller with only a local file (e.g. a
	// YouTube video with no captions, where the audio never had a public URL
	// to begin with) needs to check this before calling Transcribe, rather
	// than surface DashScope's internal "requires a remote AudioURL" error.
	SupportsLocalFile() bool
}

// NewTranscriber creates a Transcriber based on config.
func NewTranscriber(cfg config.TranscribeConfig) (Transcriber, error) {
	if cfg.APIKey == "" {
		return nil, fmt.Errorf("transcription not configured: API key is missing")
	}

	switch cfg.Provider {
	case "dashscope":
		return &DashScopeTranscriber{cfg: cfg}, nil
	case "openai":
		return &OpenAITranscriber{cfg: cfg}, nil
	case "gemini":
		return &GeminiTranscriber{cfg: cfg}, nil
	default:
		return nil, fmt.Errorf("unsupported transcription provider: %s", cfg.Provider)
	}
}

// DashScopeTranscriber implements Transcriber for Alibaba DashScope.
type DashScopeTranscriber struct {
	cfg config.TranscribeConfig
}

// dashScopeOrigin reduces the configured submission URL to its scheme+host,
// falling back to the international origin on a malformed base.
func dashScopeOrigin(apiBase string) string {
	if u, err := url.Parse(apiBase); err == nil && u.Scheme != "" && u.Host != "" {
		return u.Scheme + "://" + u.Host
	}
	return "https://dashscope-intl.aliyuncs.com"
}

// SupportsLocalFile is always false: DashScope's async job API fetches
// AudioURL itself and has no endpoint that accepts uploaded bytes.
func (t *DashScopeTranscriber) SupportsLocalFile() bool { return false }

func (t *DashScopeTranscriber) Transcribe(ctx context.Context, req TranscribeRequest) (TranscribeResponse, error) {
	if req.AudioURL == "" {
		return TranscribeResponse{}, fmt.Errorf("dashscope requires a remote AudioURL for async transcription")
	}

	client := httpclient.SSRFSafeClient(60 * time.Second)

	bodyMap := map[string]interface{}{
		"model": t.cfg.ModelName,
		"input": map[string]interface{}{
			"file_urls": []string{req.AudioURL},
		},
	}
	bodyBytes, _ := json.Marshal(bodyMap)

	httpReq, err := http.NewRequestWithContext(ctx, "POST", t.cfg.APIBase, bytes.NewReader(bodyBytes))
	if err != nil {
		return TranscribeResponse{}, err
	}
	httpReq.Header.Set("Authorization", "Bearer "+t.cfg.APIKey)
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("X-DashScope-Async", "Enable")

	resp, err := client.Do(httpReq)
	if err != nil {
		return TranscribeResponse{}, fmt.Errorf("failed to submit DashScope task: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		b, _ := io.ReadAll(resp.Body)
		return TranscribeResponse{}, fmt.Errorf("dashscope task submission rejected (status %d): %s", resp.StatusCode, string(b))
	}

	var submitResp struct {
		Output struct {
			TaskID     string `json:"task_id"`
			TaskStatus string `json:"task_status"`
		} `json:"output"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&submitResp); err != nil {
		return TranscribeResponse{}, fmt.Errorf("failed to decode DashScope task submission response: %w", err)
	}

	taskID := submitResp.Output.TaskID
	if taskID == "" {
		return TranscribeResponse{}, fmt.Errorf("no task ID returned by DashScope")
	}

	// Poll on the same host the task was submitted to. DashScope keys are
	// region-bound (intl vs mainland), so a hardcoded mainland poll host 401s
	// for every international account even after a successful submission.
	pollURL := fmt.Sprintf("%s/api/v1/tasks/%s", dashScopeOrigin(t.cfg.APIBase), taskID)
	ticker := time.NewTicker(5 * time.Second)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return TranscribeResponse{}, ctx.Err()
		case <-ticker.C:
			pollReq, err := http.NewRequestWithContext(ctx, "GET", pollURL, nil)
			if err != nil {
				return TranscribeResponse{}, err
			}
			pollReq.Header.Set("Authorization", "Bearer "+t.cfg.APIKey)

			pollResp, err := client.Do(pollReq)
			if err != nil {
				continue
			}

			var statusResp struct {
				Output struct {
					TaskStatus string `json:"task_status"`
					TaskResult struct {
						TranscriptionURL string `json:"transcription_url"`
						Duration         int    `json:"duration"` // in ms or seconds? Assume ms
					} `json:"task_result"`
					Results []struct {
						TranscriptionURL string `json:"transcription_url"`
						SubtaskResult    []struct {
							Text string `json:"text"`
						} `json:"subtask_result"`
					} `json:"results"`
				} `json:"output"`
			}
			err = json.NewDecoder(pollResp.Body).Decode(&statusResp)
			pollResp.Body.Close()
			if err != nil {
				continue
			}

			status := statusResp.Output.TaskStatus
			if status == "SUCCEEDED" {
				// Parse transcription_url content
				transURL := statusResp.Output.TaskResult.TranscriptionURL
				if transURL == "" && len(statusResp.Output.Results) > 0 {
					transURL = statusResp.Output.Results[0].TranscriptionURL
				}

				if transURL == "" {
					return TranscribeResponse{}, fmt.Errorf("dashscope completed successfully but returned no transcription URL")
				}

				// Fetch raw transcripts from URL
				dataReq, err := http.NewRequestWithContext(ctx, "GET", transURL, nil)
				if err != nil {
					return TranscribeResponse{}, err
				}
				dataResp, err := client.Do(dataReq)
				if err != nil {
					return TranscribeResponse{}, fmt.Errorf("failed fetching transcripts from DashScope output URL: %w", err)
				}
				defer dataResp.Body.Close()

				var resultsData struct {
					Transcripts []struct {
						Text string `json:"text"`
					} `json:"transcripts"`
				}
				_ = json.NewDecoder(dataResp.Body).Decode(&resultsData)

				fullText := ""
				for _, sentence := range resultsData.Transcripts {
					fullText += sentence.Text + " "
				}

				durationSec := statusResp.Output.TaskResult.Duration / 1000
				if durationSec == 0 {
					durationSec = 60 // fallback to 60 seconds
				}

				return TranscribeResponse{
					Text:            fullText,
					DurationSeconds: durationSec,
				}, nil
			}

			if status == "FAILED" || status == "CANCELED" {
				return TranscribeResponse{}, fmt.Errorf("dashscope task finished with status: %s", status)
			}
		}
	}
}

// OpenAITranscriber transcribes audio using OpenAI's Whisper API.
type OpenAITranscriber struct {
	cfg config.TranscribeConfig
}

// SupportsLocalFile is always true: the Whisper endpoint accepts an uploaded
// file directly via multipart/form-data.
func (t *OpenAITranscriber) SupportsLocalFile() bool { return true }

// MaxWhisperFileSize is the maximum payload size accepted by OpenAI's Whisper API (25 MB).
const MaxWhisperFileSize = 25 * 1024 * 1024

func (t *OpenAITranscriber) Transcribe(ctx context.Context, req TranscribeRequest) (TranscribeResponse, error) {
	apiURL := t.cfg.APIBase
	if apiURL == "" {
		apiURL = "https://api.openai.com/v1/audio/transcriptions"
	}

	var fileReader io.Reader
	var filename string

	if req.FilePath != "" {
		file, err := os.Open(req.FilePath)
		if err != nil {
			return TranscribeResponse{}, fmt.Errorf("failed to open file %s: %w", req.FilePath, err)
		}
		defer file.Close()

		stat, err := file.Stat()
		if err != nil {
			return TranscribeResponse{}, fmt.Errorf("failed to stat file %s: %w", req.FilePath, err)
		}
		if stat.Size() > MaxWhisperFileSize {
			return TranscribeResponse{}, fmt.Errorf("audio file exceeds OpenAI Whisper 25MB limit (%d bytes)", stat.Size())
		}

		fileReader = file
		filename = filepath.Base(req.FilePath)
	} else if req.AudioURL != "" {
		client := httpclient.SSRFSafeClient(30 * time.Second)
		getReq, err := http.NewRequestWithContext(ctx, "GET", req.AudioURL, nil)
		if err != nil {
			return TranscribeResponse{}, err
		}
		getResp, err := client.Do(getReq)
		if err != nil {
			return TranscribeResponse{}, fmt.Errorf("failed to download audio URL: %w", err)
		}
		defer getResp.Body.Close()

		if getResp.ContentLength > MaxWhisperFileSize {
			return TranscribeResponse{}, fmt.Errorf("remote audio exceeds OpenAI Whisper 25MB limit (%d bytes)", getResp.ContentLength)
		}

		audioData, err := io.ReadAll(io.LimitReader(getResp.Body, MaxWhisperFileSize+1))
		if err != nil {
			return TranscribeResponse{}, fmt.Errorf("failed reading audio data: %w", err)
		}
		if int64(len(audioData)) > MaxWhisperFileSize {
			return TranscribeResponse{}, fmt.Errorf("remote audio exceeds OpenAI Whisper 25MB limit")
		}

		fileReader = bytes.NewReader(audioData)
		filename = "audio.mp3"
	} else {
		return TranscribeResponse{}, fmt.Errorf("either FilePath or AudioURL is required for OpenAI Whisper")
	}

	body := &bytes.Buffer{}
	writer := multipart.NewWriter(body)

	part, err := writer.CreateFormFile("file", filename)
	if err != nil {
		return TranscribeResponse{}, err
	}
	_, err = io.Copy(part, fileReader)
	if err != nil {
		return TranscribeResponse{}, err
	}

	_ = writer.WriteField("model", t.cfg.ModelName)
	_ = writer.WriteField("response_format", "verbose_json")
	_ = writer.Close()

	client := &http.Client{Timeout: 5 * time.Minute}
	httpReq, err := http.NewRequestWithContext(ctx, "POST", apiURL, body)
	if err != nil {
		return TranscribeResponse{}, err
	}
	httpReq.Header.Set("Authorization", "Bearer "+t.cfg.APIKey)
	httpReq.Header.Set("Content-Type", writer.FormDataContentType())

	resp, err := client.Do(httpReq)
	if err != nil {
		return TranscribeResponse{}, fmt.Errorf("failed connecting to OpenAI Whisper API: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		b, _ := io.ReadAll(resp.Body)
		var errResp struct {
			Error struct {
				Message string `json:"message"`
			} `json:"error"`
		}
		if jsonErr := json.Unmarshal(b, &errResp); jsonErr == nil && errResp.Error.Message != "" {
			return TranscribeResponse{}, fmt.Errorf("openai whisper rejected request (status %d): %s", resp.StatusCode, errResp.Error.Message)
		}
		return TranscribeResponse{}, fmt.Errorf("openai whisper rejected request (status %d): %s", resp.StatusCode, string(b))
	}

	var results struct {
		Text     string  `json:"text"`
		Duration float64 `json:"duration"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&results); err != nil {
		return TranscribeResponse{}, fmt.Errorf("failed parsing transcription response: %w", err)
	}

	durationSec := int(results.Duration)
	if durationSec <= 0 && results.Duration > 0 {
		durationSec = 1
	} else if durationSec <= 0 {
		durationSec = 60 // fallback placeholder
	}

	return TranscribeResponse{
		Text:            results.Text,
		DurationSeconds: durationSec,
	}, nil
}

// GeminiTranscriber transcribes audio via Gemini's native multimodal
// generateContent endpoint (audio sent as inline base64 data + a
// transcription instruction) rather than a dedicated Whisper-style REST
// shape — Gemini has no such endpoint. Reuses whichever GEMINI_API_KEY is
// already configured for text generation elsewhere in this app, so it
// needs no separate credential.
type GeminiTranscriber struct {
	cfg config.TranscribeConfig
}

// SupportsLocalFile is always true: audio is sent as inline base64 bytes in
// the request body, so a local file or a fetched-then-inlined remote URL
// both work — no public URL requirement like DashScope's async job API.
func (t *GeminiTranscriber) SupportsLocalFile() bool { return true }

func geminiAudioMimeType(name string) string {
	switch strings.ToLower(filepath.Ext(name)) {
	case ".wav":
		return "audio/wav"
	case ".m4a":
		return "audio/mp4"
	case ".ogg", ".oga":
		return "audio/ogg"
	case ".flac":
		return "audio/flac"
	case ".aac":
		return "audio/aac"
	case ".webm":
		// Browser MediaRecorder output (the web voice capture page).
		return "audio/webm"
	default:
		return "audio/mpeg"
	}
}

func (t *GeminiTranscriber) Transcribe(ctx context.Context, req TranscribeRequest) (TranscribeResponse, error) {
	var audioBytes []byte
	var mimeType string
	var err error

	switch {
	case req.FilePath != "":
		audioBytes, err = os.ReadFile(req.FilePath)
		if err != nil {
			return TranscribeResponse{}, fmt.Errorf("failed to read file %s: %w", req.FilePath, err)
		}
		mimeType = geminiAudioMimeType(req.FilePath)
	case req.AudioURL != "":
		client := httpclient.SSRFSafeClient(60 * time.Second)
		getReq, reqErr := http.NewRequestWithContext(ctx, "GET", req.AudioURL, nil)
		if reqErr != nil {
			return TranscribeResponse{}, reqErr
		}
		getResp, doErr := client.Do(getReq)
		if doErr != nil {
			return TranscribeResponse{}, fmt.Errorf("failed to download audio URL: %w", doErr)
		}
		defer getResp.Body.Close()
		audioBytes, err = io.ReadAll(getResp.Body)
		if err != nil {
			return TranscribeResponse{}, fmt.Errorf("failed to read downloaded audio: %w", err)
		}
		mimeType = geminiAudioMimeType(req.AudioURL)
	default:
		return TranscribeResponse{}, fmt.Errorf("either FilePath or AudioURL is required for Gemini transcription")
	}

	apiBase := t.cfg.APIBase
	if apiBase == "" {
		apiBase = "https://generativelanguage.googleapis.com/v1beta"
	}
	model := t.cfg.ModelName
	if model == "" {
		model = "gemini-3.1-flash-lite"
	}

	body := map[string]interface{}{
		"contents": []map[string]interface{}{
			{
				"parts": []map[string]interface{}{
					{"inline_data": map[string]string{
						"mime_type": mimeType,
						"data":      base64.StdEncoding.EncodeToString(audioBytes),
					}},
					{"text": "Transcribe this audio recording verbatim. Return only the transcript text, with no timestamps, speaker labels, or additional commentary."},
				},
			},
		},
	}
	payload, err := json.Marshal(body)
	if err != nil {
		return TranscribeResponse{}, fmt.Errorf("gemini transcribe: marshal request: %w", err)
	}

	endpoint := fmt.Sprintf("%s/models/%s:generateContent?key=%s", apiBase, model, url.QueryEscape(t.cfg.APIKey))
	httpReq, err := http.NewRequestWithContext(ctx, "POST", endpoint, bytes.NewReader(payload))
	if err != nil {
		return TranscribeResponse{}, err
	}
	httpReq.Header.Set("Content-Type", "application/json")

	client := &http.Client{Timeout: 5 * time.Minute}
	resp, err := client.Do(httpReq)
	if err != nil {
		return TranscribeResponse{}, fmt.Errorf("gemini transcribe: request failed: %w", err)
	}
	defer resp.Body.Close()
	respBody, _ := io.ReadAll(resp.Body)

	if resp.StatusCode != http.StatusOK {
		return TranscribeResponse{}, fmt.Errorf("gemini transcribe: status %d: %s", resp.StatusCode, string(respBody))
	}

	var result struct {
		Candidates []struct {
			Content struct {
				Parts []struct {
					Text string `json:"text"`
				} `json:"parts"`
			} `json:"content"`
		} `json:"candidates"`
	}
	if err := json.Unmarshal(respBody, &result); err != nil {
		return TranscribeResponse{}, fmt.Errorf("gemini transcribe: parse response: %w", err)
	}
	if len(result.Candidates) == 0 || len(result.Candidates[0].Content.Parts) == 0 {
		return TranscribeResponse{}, fmt.Errorf("gemini transcribe: no transcript returned")
	}

	var text strings.Builder
	for _, p := range result.Candidates[0].Content.Parts {
		text.WriteString(p.Text)
	}

	return TranscribeResponse{
		Text:            text.String(),
		DurationSeconds: 120, // Gemini's response carries no audio duration; same placeholder convention as the OpenAI path above.
	}, nil
}
