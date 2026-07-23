package providers

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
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

func (t *OpenAITranscriber) Transcribe(ctx context.Context, req TranscribeRequest) (TranscribeResponse, error) {
	apiURL := t.cfg.APIBase
	if apiURL == "" {
		apiURL = "https://api.openai.com/v1/audio/transcriptions"
	}

	var fileReader io.Reader
	var filename string
	var err error

	if req.FilePath != "" {
		file, err := os.Open(req.FilePath)
		if err != nil {
			return TranscribeResponse{}, fmt.Errorf("failed to open file %s: %w", req.FilePath, err)
		}
		defer file.Close()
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
		fileReader = getResp.Body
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
		return TranscribeResponse{}, fmt.Errorf("openai whisper rejected request (status %d): %s", resp.StatusCode, string(b))
	}

	var results struct {
		Text string `json:"text"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&results); err != nil {
		return TranscribeResponse{}, fmt.Errorf("failed parsing transcription response: %w", err)
	}

	return TranscribeResponse{
		Text:            results.Text,
		DurationSeconds: 120, // default placeholder duration for Whisper upload unless metadata resolved
	}, nil
}
