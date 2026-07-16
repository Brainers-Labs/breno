package services

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"github.com/google/uuid"
	"html"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"company-brain/api/internal/ai/providers"
	"company-brain/api/internal/domain/entities"
	"company-brain/api/internal/domain/repositories"
	"company-brain/api/internal/metering"
	"company-brain/api/internal/shared/httpclient"
)

// Capture fetches pull from URLs the user supplies, so every response body is
// treated as hostile until it is bounded: without a cap a single link can
// exhaust memory or fill the disk.
const (
	maxPageBytes  = 5 << 20   // 5 MiB — far beyond any real article or API extract
	maxAudioBytes = 500 << 20 // 500 MiB — a long podcast at high bitrate
)

// readCapped reads at most limit bytes, failing rather than silently truncating
// so a partial document is never ingested as if it were whole.
func readCapped(r io.Reader, limit int64) ([]byte, error) {
	b, err := io.ReadAll(io.LimitReader(r, limit+1))
	if err != nil {
		return nil, err
	}
	if int64(len(b)) > limit {
		return nil, fmt.Errorf("response exceeds the %d byte limit", limit)
	}
	return b, nil
}

type CaptureService struct {
	docRepo     repositories.DocumentRepository
	evRepo      repositories.EvidenceRepository
	jobRepo     repositories.ProcessingJobRepository
	meterSvc    *metering.Service
	transcriber providers.Transcriber
	log         *slog.Logger
}

func NewCaptureService(
	docRepo repositories.DocumentRepository,
	evRepo repositories.EvidenceRepository,
	jobRepo repositories.ProcessingJobRepository,
	meterSvc *metering.Service,
	transcriber providers.Transcriber,
	log *slog.Logger,
) *CaptureService {
	return &CaptureService{
		docRepo:     docRepo,
		evRepo:      evRepo,
		jobRepo:     jobRepo,
		meterSvc:    meterSvc,
		transcriber: transcriber,
		log:         log,
	}
}

// QueueCapture checks caps, deduplicates, and creates a queued document and processing job.
func (s *CaptureService) QueueCapture(ctx context.Context, orgID string, targetURL string, depth string) (*entities.Document, *entities.ProcessingJob, error) {
	// Validate URL safety first to prevent SSRF
	u, err := url.Parse(targetURL)
	if err != nil {
		return nil, nil, fmt.Errorf("invalid URL: %w", err)
	}
	if err := httpclient.IsURLSafe(u); err != nil {
		return nil, nil, fmt.Errorf("SSRF validation failed: %w", err)
	}

	// 1. Cap checks: Ingesting counts as an upload limit hit
	allowed, _, err := s.meterSvc.CheckCap(ctx, orgID, "upload")
	if err != nil {
		s.log.Error("failed to check upload cap during capture", "error", err, "org_id", orgID)
	} else if !allowed {
		return nil, nil, fmt.Errorf("upload limit reached (PLAN_LIMIT)")
	}

	// 2. URL deduplication check, indexed on (source_url) rather than scanning
	// every document the org owns.
	existing, err := s.docRepo.GetBySourceURL(ctx, targetURL, orgID)
	if err != nil {
		return nil, nil, fmt.Errorf("failed checking for an existing capture: %w", err)
	}
	if existing != nil {
		s.log.Info("URL already captured for this organization, returning existing document", "url", targetURL, "doc_id", existing.ID)
		job, err := s.jobRepo.GetByDocumentID(ctx, existing.ID)
		if err != nil {
			// The document outlived its job; queue a fresh one so the capture
			// can still be processed.
			now := time.Now()
			job = &entities.ProcessingJob{
				ID:        uuid.NewString(),
				DocID:     existing.ID,
				OrgID:     orgID,
				Status:    "queued",
				CreatedAt: now,
				UpdatedAt: now,
			}
			if err := s.jobRepo.Create(ctx, job); err != nil {
				return nil, nil, fmt.Errorf("failed re-queuing job for existing capture: %w", err)
			}
		}
		return existing, job, nil
	}

	now := time.Now()
	docID := uuid.NewString()
	captureMeta := fmt.Sprintf(`{"depth":%q,"source_url":%q}`, depth, targetURL)

	// Create queued document record
	doc := &entities.Document{
		ID:              docID,
		OrgID:           orgID,
		Title:           fmt.Sprintf("Capture: %s", targetURL),
		ContentHash:     fmt.Sprintf("%x", sha256.Sum256([]byte(targetURL))),
		StoragePath:     "",
		Status:          "queued",
		CreatedAt:       now,
		UpdatedAt:       now,
		SourceURL:       &targetURL,
		CaptureMetadata: &captureMeta,
	}

	if err := s.docRepo.Create(ctx, doc); err != nil {
		return nil, nil, fmt.Errorf("failed to create captured document: %w", err)
	}

	// Create queued processing job
	job := &entities.ProcessingJob{
		ID:        uuid.NewString(),
		DocID:     docID,
		OrgID:     orgID,
		Status:    "queued",
		CreatedAt: now,
		UpdatedAt: now,
	}
	if err := s.jobRepo.Create(ctx, job); err != nil {
		return nil, nil, fmt.Errorf("failed to create processing job for capture: %w", err)
	}

	// Record the upload event on successful queuing
	s.meterSvc.Record(ctx, orgID, metering.MetricDocumentIngest, 1)

	return doc, job, nil
}

// ProcessCapture performs the actual fetch, transcription, extraction and stores the text in evidence table.
func (s *CaptureService) ProcessCapture(ctx context.Context, doc *entities.Document) error {
	if doc.SourceURL == nil || *doc.SourceURL == "" {
		return fmt.Errorf("document has no source URL")
	}

	targetURL := *doc.SourceURL
	u, err := url.Parse(targetURL)
	if err != nil {
		return fmt.Errorf("invalid source URL: %w", err)
	}
	if err := httpclient.IsURLSafe(u); err != nil {
		return fmt.Errorf("SSRF verification failed: %w", err)
	}

	s.log.Info("processing URL capture", "url", targetURL, "doc_id", doc.ID)

	var extractedText string
	var mode string

	host := strings.ToLower(u.Host)
	if strings.Contains(host, "wikipedia.org") {
		mode = "wikipedia"
		extractedText, err = s.fetchWikipedia(ctx, u)
	} else if strings.Contains(host, "youtube.com") || strings.Contains(host, "youtu.be") {
		mode = "youtube"
		extractedText, err = s.fetchYouTube(ctx, targetURL, doc.OrgID)
	} else if s.isAudioLink(u) {
		mode = "podcast"
		extractedText, err = s.transcribeAudioLink(ctx, targetURL, doc.OrgID)
	} else {
		mode = "article"
		extractedText, err = s.fetchGeneralWebpage(ctx, targetURL)
	}

	if err != nil {
		return fmt.Errorf("capture failed (%s): %w", mode, err)
	}

	if strings.TrimSpace(extractedText) == "" {
		return fmt.Errorf("capture extracted empty content")
	}

	// Compute real content hash from text
	hash := fmt.Sprintf("%x", sha256.Sum256([]byte(extractedText)))

	// Update document title, content hash, and status
	title := doc.Title
	if mode == "wikipedia" {
		title = fmt.Sprintf("Wikipedia: %s", filepath.Base(u.Path))
	} else if mode == "youtube" {
		title = fmt.Sprintf("YouTube video: %s", targetURL)
	}

	doc.Title = title
	doc.ContentHash = hash
	doc.Status = "text_extracted"
	doc.UpdatedAt = time.Now()
	if err := s.docRepoUpdate(ctx, s.docRepo, doc); err != nil {
		return fmt.Errorf("failed updating document metadata: %w", err)
	}

	// Create Evidence record
	ev := &entities.Evidence{
		ID:              uuid.NewString(),
		DocID:           doc.ID,
		ExtractedText:   extractedText,
		ConfidenceScore: 1.0,
		Metadata:        fmt.Sprintf(`{"captured_at":"%s","mode":"%s","url":"%s"}`, time.Now().Format(time.RFC3339), mode, targetURL),
	}

	if err := s.evRepo.Create(ctx, ev); err != nil {
		return fmt.Errorf("failed saving captured evidence text: %w", err)
	}

	s.log.Info("capture processing completed successfully", "doc_id", doc.ID, "mode", mode)
	return nil
}

func (s *CaptureService) isAudioLink(u *url.URL) bool {
	ext := strings.ToLower(filepath.Ext(u.Path))
	return ext == ".mp3" || ext == ".wav" || ext == ".m4a" || ext == ".aac" || ext == ".ogg"
}

func (s *CaptureService) fetchWikipedia(ctx context.Context, u *url.URL) (string, error) {
	// Extract Wikipedia title
	parts := strings.Split(strings.Trim(u.Path, "/"), "/")
	if len(parts) == 0 {
		return "", fmt.Errorf("invalid wikipedia path")
	}
	title := parts[len(parts)-1]

	apiURL := fmt.Sprintf("https://en.wikipedia.org/w/api.php?action=query&prop=extracts&explaintext=1&redirects=1&titles=%s&format=json&origin=*", url.QueryEscape(title))
	client := httpclient.SSRFSafeClient(15 * time.Second)
	req, _ := http.NewRequestWithContext(ctx, "GET", apiURL, nil)
	resp, err := client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("wikipedia API returned HTTP %d", resp.StatusCode)
	}

	body, err := readCapped(resp.Body, maxPageBytes)
	if err != nil {
		return "", err
	}

	var data struct {
		Query struct {
			Pages map[string]struct {
				Extract string `json:"extract"`
			} `json:"pages"`
		} `json:"query"`
	}

	if err := json.Unmarshal(body, &data); err != nil {
		return "", err
	}

	for _, page := range data.Query.Pages {
		if page.Extract != "" {
			return page.Extract, nil
		}
	}

	return "", fmt.Errorf("no content found in wikipedia query")
}

func (s *CaptureService) fetchYouTube(ctx context.Context, videoURL string, orgID string) (string, error) {
	// Try fetching captions / transcript via scraping fallback
	// For this Hackathon MVP, we attempt downloading using yt-dlp first
	// Check transcription caps before doing audio translation
	allowed, _, err := s.meterSvc.CheckCap(ctx, orgID, "transcription")
	if err != nil {
		s.log.Error("failed to check transcription cap for youtube", "error", err)
	} else if !allowed {
		return "", fmt.Errorf("transcription limit reached (PLAN_LIMIT)")
	}

	videoID := s.extractYouTubeID(videoURL)
	if videoID == "" {
		return "", fmt.Errorf("unable to extract YouTube video ID")
	}

	tmpFile := filepath.Join(os.TempDir(), fmt.Sprintf("yt-%s.mp3", videoID))
	defer os.Remove(tmpFile)

	// Invoke yt-dlp to download the audio stream directly
	cmd := exec.CommandContext(ctx, "yt-dlp", "-x", "--audio-format", "mp3", "-o", tmpFile, videoURL)
	if err := cmd.Run(); err != nil {
		return "", fmt.Errorf("yt-dlp download failed: %w", err)
	}

	// Determine audio duration (approximate or use ffprobe)
	durationSeconds := s.getAudioDurationSeconds(tmpFile)

	// Charge the organization for the transcription minutes
	s.meterSvc.Record(ctx, orgID, "media_transcription_seconds", int64(durationSeconds))

	// Transcribe the saved file
	resp, err := s.transcriber.Transcribe(ctx, providers.TranscribeRequest{
		FilePath: tmpFile,
	})
	if err != nil {
		return "", fmt.Errorf("audio transcription failed: %w", err)
	}

	return resp.Text, nil
}

func (s *CaptureService) transcribeAudioLink(ctx context.Context, audioURL string, orgID string) (string, error) {
	allowed, _, err := s.meterSvc.CheckCap(ctx, orgID, "transcription")
	if err != nil {
		s.log.Error("failed to check transcription cap for podcast", "error", err)
	} else if !allowed {
		return "", fmt.Errorf("transcription limit reached (PLAN_LIMIT)")
	}

	// Download audio to a temp file
	tmpFile := filepath.Join(os.TempDir(), fmt.Sprintf("podcast-%d.mp3", time.Now().UnixNano()))
	defer os.Remove(tmpFile)

	client := httpclient.SSRFSafeClient(5 * time.Minute)
	req, _ := http.NewRequestWithContext(ctx, "GET", audioURL, nil)
	resp, err := client.Do(req)
	if err != nil {
		return "", fmt.Errorf("failed downloading podcast audio: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("podcast audio returned HTTP %d", resp.StatusCode)
	}

	out, err := os.Create(tmpFile)
	if err != nil {
		return "", err
	}
	defer out.Close()

	written, err := io.Copy(out, io.LimitReader(resp.Body, maxAudioBytes+1))
	if err != nil {
		return "", err
	}
	if written > maxAudioBytes {
		return "", fmt.Errorf("podcast audio exceeds the %d byte limit", maxAudioBytes)
	}
	out.Close()

	durationSeconds := s.getAudioDurationSeconds(tmpFile)
	s.meterSvc.Record(ctx, orgID, "media_transcription_seconds", int64(durationSeconds))

	tResp, err := s.transcriber.Transcribe(ctx, providers.TranscribeRequest{
		FilePath: tmpFile,
	})
	if err != nil {
		return "", err
	}

	return tResp.Text, nil
}

func (s *CaptureService) fetchGeneralWebpage(ctx context.Context, targetURL string) (string, error) {
	client := httpclient.SSRFSafeClient(15 * time.Second)
	req, _ := http.NewRequestWithContext(ctx, "GET", targetURL, nil)
	resp, err := client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("fetch returned HTTP %d", resp.StatusCode)
	}

	bodyBytes, err := readCapped(resp.Body, maxPageBytes)
	if err != nil {
		return "", err
	}

	// Basic HTML scraper strip tags
	rawHTML := string(bodyBytes)
	stripped := s.stripHTMLTags(rawHTML)
	return stripped, nil
}

func (s *CaptureService) extractYouTubeID(u string) string {
	r := regexp.MustCompile(`(?:v=|\/embed\/|\/13\/|\/v\/|https:\/\/youtu\.be\/)([^"&?\/ ]{11})`)
	matches := r.FindStringSubmatch(u)
	if len(matches) > 1 {
		return matches[1]
	}
	return ""
}

func (s *CaptureService) getAudioDurationSeconds(path string) int {
	cmd := exec.Command("ffprobe", "-v", "error", "-show_entries", "format=duration", "-of", "default=noprint_wrappers=1:nokey=1", path)
	out, err := cmd.Output()
	if err != nil {
		return 300 // fallback to 5 minutes default if ffprobe fails
	}
	var dur float64
	_, _ = fmt.Sscanf(string(out), "%f", &dur)
	if dur <= 0 {
		return 300
	}
	return int(dur)
}

func (s *CaptureService) stripHTMLTags(src string) string {
	// Strip script and style blocks
	reScript := regexp.MustCompile(`(?s)<script.*?>.*?</script>`)
	src = reScript.ReplaceAllString(src, "")
	reStyle := regexp.MustCompile(`(?s)<style.*?>.*?</style>`)
	src = reStyle.ReplaceAllString(src, "")

	// Strip remaining HTML tags
	reTag := regexp.MustCompile(`<[^>]*>`)
	src = reTag.ReplaceAllString(src, " ")

	// Decode HTML entities
	src = html.UnescapeString(src)

	// Clean whitespace
	reSpace := regexp.MustCompile(`\s+`)
	src = reSpace.ReplaceAllString(src, " ")

	return strings.TrimSpace(src)
}

// docRepoUpdate maps the update invocation cleanly back to standard update query.
func (s *CaptureService) docRepoUpdate(ctx context.Context, repo repositories.DocumentRepository, doc *entities.Document) error {
	return repo.Update(ctx, doc)
}
