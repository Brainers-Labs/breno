package services

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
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

	readability "github.com/go-shiori/go-readability"
	"github.com/google/uuid"

	"company-brain/api/internal/ai/providers"
	"company-brain/api/internal/application/docattr"
	"company-brain/api/internal/domain/entities"
	"company-brain/api/internal/domain/repositories"
	"company-brain/api/internal/infrastructure/extractor"
	"company-brain/api/internal/metering"
	"company-brain/api/internal/shared/httpclient"
)

// Capture fetches pull from URLs the user supplies, so every response body is
// treated as hostile until it is bounded: without a cap a single link can
// exhaust memory or fill the disk.
const (
	maxPageBytes  = 5 << 20   // 5 MiB — far beyond any real article or API extract
	maxFeedBytes  = 20 << 20  // 20 MiB — long-running podcast feeds carry years of items
	maxAudioBytes = 500 << 20 // 500 MiB — a long podcast at high bitrate
)

// ErrUploadLimitReached signals the org's plan cap, so the handler can answer
// 429 without string-matching the error text.
var ErrUploadLimitReached = errors.New("upload limit reached (PLAN_LIMIT)")

// ErrBlockedURL: the link points at a private or internal address. Breno reads
// public links only, and this is the person's input to change, not a server fault.
var ErrBlockedURL = errors.New("this address is private or internal, so Breno cannot read it - links must be public")

// ErrTranscriptionUnavailable is returned when no transcription provider is
// configured. Bootstrap only warns when the provider fails to build and leaves
// the transcriber nil, so audio capture has to answer for it rather than
// dereference it.
var ErrTranscriptionUnavailable = errors.New(
	"audio transcription is not configured on this deployment, so media links cannot be captured yet")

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

// usageMeter is the slice of metering the capture path uses. It is an interface
// so the billing decisions here — what gets charged, and when — are testable
// without a database.
type usageMeter interface {
	CheckCap(ctx context.Context, orgID string, action string) (bool, int, error)
	Record(ctx context.Context, orgID, metric string, quantity int64)
}

type CaptureService struct {
	docRepo     repositories.DocumentRepository
	evRepo      repositories.EvidenceRepository
	jobRepo     repositories.ProcessingJobRepository
	meterSvc    usageMeter
	transcriber providers.Transcriber
	log         *slog.Logger
	// extractors reads links that serve a file (PDF, Office, CSV, images)
	// with the same extractors as uploads. Nil: file links are refused.
	extractors extractor.Registry
	// newClient and checkURL default to the SSRF-safe client and checks;
	// tests swap them to reach an httptest server on loopback.
	newClient func(timeout time.Duration) *http.Client
	checkURL  func(u *url.URL) error
	// reader applies the shared read rule to URL dedupe (see DedupeReader).
	reader DedupeReader
	// githubAPI and githubRaw default to GitHub; tests point them at a stub.
	githubAPI string
	githubRaw string
	// oembedURL defaults to YouTube's oEmbed endpoint; tests point it at a stub.
	oembedURL string
}

// SetReadAccess applies the shared read rule to URL dedupe (*access.Checker).
func (s *CaptureService) SetReadAccess(r DedupeReader) { s.reader = r }

// findCapture returns the org's existing capture of targetURL (or, for
// captures made before normalisation, of rawURL as typed) that the caller
// on ctx may be pointed at.
func (s *CaptureService) findCapture(ctx context.Context, orgID, targetURL, rawURL string) (*entities.Document, error) {
	urls := []string{targetURL}
	if rawURL != targetURL {
		urls = append(urls, rawURL)
	}
	for _, u := range urls {
		var cands []*entities.Document
		if c, ok := s.docRepo.(repositories.DocumentDedupeCandidates); ok {
			list, err := c.DedupeCandidatesByURL(ctx, u, orgID)
			if err != nil {
				return nil, err
			}
			cands = list
		} else {
			doc, err := s.docRepo.GetBySourceURL(ctx, u, orgID)
			if err != nil {
				return nil, err
			}
			if doc != nil {
				cands = []*entities.Document{doc}
			}
		}
		doc, err := firstDedupeMatch(ctx, s.reader, orgID, cands)
		if err != nil || doc != nil {
			return doc, err
		}
	}
	return nil, nil
}

// SetExtractors lets links that point at files (a PDF, a spreadsheet…) be
// read with the upload extractors instead of readability.
func (s *CaptureService) SetExtractors(r extractor.Registry) { s.extractors = r }

func (s *CaptureService) client(timeout time.Duration) *http.Client {
	if s.newClient != nil {
		return s.newClient(timeout)
	}
	return httpclient.SSRFSafeClient(timeout)
}

func (s *CaptureService) urlSafe(u *url.URL) error {
	if s.checkURL != nil {
		return s.checkURL(u)
	}
	return httpclient.IsURLSafe(u)
}

func NewCaptureService(
	docRepo repositories.DocumentRepository,
	evRepo repositories.EvidenceRepository,
	jobRepo repositories.ProcessingJobRepository,
	meterSvc usageMeter,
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

// MaxBulkCaptureURLs bounds one bulk request. A bookmarks export is the driving
// case and rarely exceeds a few hundred; the limit keeps a single request from
// pinning a worker.
const MaxBulkCaptureURLs = 500

// BulkCaptureResult is the per-URL outcome of a bulk capture.
type BulkCaptureResult struct {
	URL        string `json:"url"`
	DocumentID string `json:"document_id,omitempty"`
	JobID      string `json:"job_id,omitempty"`
	Status     string `json:"status"`          // "queued" | "rejected"
	Error      string `json:"error,omitempty"` // why it was rejected
	Code       string `json:"code,omitempty"`  // PLAN_LIMIT | SOURCE_UNSUPPORTED | INVALID
}

// QueueCaptureBulk queues many URLs in one request.
//
// Bulk import previously fired one HTTP request per bookmark, which collided
// with the per-endpoint rate limit (20/min): a 200-bookmark file landed ~20 and
// the rest came back 429 and were marked as permanent errors. Queueing is only
// an insert, so the whole batch belongs in one request.
//
// Every URL still goes through QueueCapture, so SSRF checks, dedup and the plan
// cap apply per URL — once the cap is reached the remainder come back as
// PLAN_LIMIT rather than failing the request, so the caller can show exactly
// what was saved and what was not.
func (s *CaptureService) QueueCaptureBulk(ctx context.Context, orgID string, urls []string, depth string) ([]BulkCaptureResult, error) {
	if len(urls) == 0 {
		return nil, fmt.Errorf("no urls supplied")
	}
	if len(urls) > MaxBulkCaptureURLs {
		return nil, fmt.Errorf("too many urls: %d exceeds the limit of %d", len(urls), MaxBulkCaptureURLs)
	}

	results := make([]BulkCaptureResult, 0, len(urls))
	for _, u := range urls {
		r := BulkCaptureResult{URL: u}

		// No per-URL content-type probe in bulk: hundreds of HEAD requests
		// would hold the request for minutes. Unsupported links in a bulk
		// import fail during processing with the same message instead.
		doc, job, err := s.queueCapture(ctx, orgID, u, depth, nil, false, nil)
		switch {
		case err == nil:
			r.Status = "queued"
			r.DocumentID = doc.ID
			if job != nil {
				r.JobID = job.ID
			}
		case errors.Is(err, ErrUploadLimitReached):
			r.Status, r.Code, r.Error = "rejected", "PLAN_LIMIT", err.Error()
		case errors.Is(err, ErrSpotifyUnresolved), errors.Is(err, ErrTranscriptionUnavailable), IsUnsupportedContent(err):
			r.Status, r.Code, r.Error = "rejected", "SOURCE_UNSUPPORTED", err.Error()
		default:
			r.Status, r.Code, r.Error = "rejected", "INVALID", err.Error()
		}
		results = append(results, r)
	}

	return results, nil
}

// QueueCapture checks caps, deduplicates, and creates a queued document and
// processing job. A link whose server says it serves a type Breno can't
// read is refused (ErrUnsupportedContent) before anything is queued.
func (s *CaptureService) QueueCapture(ctx context.Context, orgID string, targetURL string, depth string, tags []string) (*entities.Document, *entities.ProcessingJob, error) {
	return s.queueCapture(ctx, orgID, targetURL, depth, tags, true, nil)
}

// QueueCaptureReportingDuplicate is QueueCapture that also reports whether the
// link was already in the workspace (so clients can say so).
func (s *CaptureService) QueueCaptureReportingDuplicate(ctx context.Context, orgID string, targetURL string, depth string, tags []string) (*entities.Document, *entities.ProcessingJob, bool, error) {
	var dup bool
	doc, job, err := s.queueCapture(ctx, orgID, targetURL, depth, tags, true, &dup)
	return doc, job, dup, err
}

func (s *CaptureService) queueCapture(ctx context.Context, orgID string, rawURL string, depth string, tags []string, probe bool, dup *bool) (*entities.Document, *entities.ProcessingJob, error) {
	// Normalise first so the same page captured with a different fragment,
	// tracking parameters or host case dedupes to one item.
	targetURL, err := NormalizeCaptureURL(rawURL)
	if err != nil {
		return nil, nil, err
	}
	// Validate URL safety first to prevent SSRF
	u, err := url.Parse(targetURL)
	if err != nil {
		return nil, nil, fmt.Errorf("invalid URL: %w", err)
	}
	if err := s.urlSafe(u); err != nil {
		return nil, nil, fmt.Errorf("%w (%v)", ErrBlockedURL, err)
	}

	// Refuse links we know we cannot capture before queueing them, so the user
	// is told now rather than watching a job fail minutes later.
	if s.transcriber == nil && (s.isAudioLink(u) || isPodcastLink(u)) {
		return nil, nil, ErrTranscriptionUnavailable
	}

	// 1. Cap checks: Ingesting counts as an upload limit hit
	allowed, _, err := s.meterSvc.CheckCap(ctx, orgID, "upload")
	if err != nil {
		s.log.Error("failed to check upload cap during capture", "error", err, "org_id", orgID)
	} else if !allowed {
		return nil, nil, ErrUploadLimitReached
	}

	// 2. URL deduplication check, indexed on (source_url) rather than scanning
	// every document the org owns.
	// Only a capture the caller may read counts (DedupeReader): someone
	// else's private capture, or one in a space / under a label the caller
	// cannot open, is captured separately rather than revealed.
	existing, err := s.findCapture(ctx, orgID, targetURL, strings.TrimSpace(rawURL))
	if err != nil {
		return nil, nil, fmt.Errorf("failed checking for an existing capture: %w", err)
	}
	if existing != nil {
		s.log.Info("URL already captured for this organization, returning existing document", "url", targetURL, "doc_id", existing.ID)
		if dup != nil {
			*dup = true
		}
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

	// Ask the server what the link serves before queueing, so an
	// unsupported type is a clear 422 now rather than a failed item later.
	// Hosts and media with their own capture paths are not probed.
	if probe && !s.hasDedicatedPath(u) {
		if ct, ok := s.probeContentType(ctx, targetURL); ok {
			kind, _ := classifyLink(ct, u)
			switch {
			case kind == linkUnsupported:
				return nil, nil, &ErrUnsupportedContent{ContentType: mediaTypeOnly(ct)}
			case kind == linkAudio && s.transcriber == nil:
				return nil, nil, ErrTranscriptionUnavailable
			case kind == linkFile && s.extractors == nil:
				return nil, nil, &ErrUnsupportedContent{ContentType: mediaTypeOnly(ct)}
			}
		}
	}

	now := time.Now()
	docID := uuid.NewString()
	captureMeta := fmt.Sprintf(`{"depth":%q,"source_url":%q}`, depth, targetURL)

	// Create queued document record, attributed to whoever captured it.
	attr := docattr.From(ctx)
	sourceType := attr.SourceTypeOr(docattr.SourceLink)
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
		Tags:            tags,
		CreatedBy:       attr.CreatedByPtr(),
		Visibility:      attr.Visibility,
		SourceType:      &sourceType,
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
	if err := s.urlSafe(u); err != nil {
		return fmt.Errorf("SSRF verification failed: %w", err)
	}

	s.log.Info("processing URL capture", "url", targetURL, "doc_id", doc.ID)

	var extractedText string
	var extractedTitle string
	var ogImage string
	var mode string

	host := strings.ToLower(u.Hostname())
	switch {
	case strings.Contains(host, "wikipedia.org"):
		mode = "wikipedia"
		extractedText, err = s.fetchWikipedia(ctx, u)

	case strings.Contains(host, "youtube.com") || strings.Contains(host, "youtu.be"):
		mode = "youtube"
		extractedTitle = s.youtubeTitle(ctx, targetURL)
		extractedText, err = s.fetchYouTube(ctx, targetURL, doc.OrgID)

	case isGitHubLink(u):
		// Repositories, folders, files, issues and gists are read from GitHub's
		// API, not from the page, which is only navigation.
		mode = "github"
		gh, _ := parseGitHubURL(u)
		extractedText, extractedTitle, err = s.fetchGitHub(ctx, gh)

	case s.isAudioLink(u):
		mode = "podcast"
		extractedText, err = s.transcribeAudioLink(ctx, targetURL, doc.OrgID)

	case isPodcastLink(u):
		// Apple/Spotify/RSS links point at an episode page or a feed, not at
		// audio; resolve to the actual media before transcribing.
		mode = "podcast"
		var audioURL string
		audioURL, err = s.resolvePodcastAudio(ctx, u)
		if err == nil {
			extractedText, err = s.transcribeAudioLink(ctx, audioURL, doc.OrgID)
		}

	default:
		// Branch on what the server actually serves: a PDF or spreadsheet
		// behind a link goes through the file extractors (readability on a
		// PDF stored binary garbage), audio through transcription.
		var l fetchedLink
		l, err = s.fetchLink(ctx, targetURL, doc.OrgID)
		mode, extractedText, extractedTitle, ogImage = l.mode, l.text, l.title, l.image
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
	switch {
	case mode == "wikipedia":
		title = fmt.Sprintf("Wikipedia: %s", filepath.Base(u.Path))
	case mode == "youtube" && extractedTitle == "":
		title = fmt.Sprintf("YouTube video: %s", targetURL)
	case extractedTitle != "":
		// Readability recovered the article's real headline, which reads far
		// better in a card list than the URL placeholder.
		title = extractedTitle
	}

	// A missing thumbnail costs the card its picture, never the capture itself.
	if thumb := s.thumbnailFor(ctx, mode, u, targetURL, ogImage); thumb != "" {
		doc.ThumbnailURL = &thumb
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

// getJSON fetches a JSON endpoint into out, through the SSRF-safe client and
// the shared response cap.
func (s *CaptureService) getJSON(ctx context.Context, apiURL string, out interface{}) error {
	client := httpclient.SSRFSafeClient(15 * time.Second)
	req, err := http.NewRequestWithContext(ctx, "GET", apiURL, nil)
	if err != nil {
		return err
	}
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("returned HTTP %d", resp.StatusCode)
	}
	body, err := readCapped(resp.Body, maxPageBytes)
	if err != nil {
		return err
	}
	return json.Unmarshal(body, out)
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

// fetchYouTube prefers the video's published captions and only transcribes the
// audio when there are none.
//
// The ordering is what keeps the metered transcription minutes honest: most
// videos already carry a caption track, and transcribing those anyway would
// spend a user's monthly media budget to reproduce text YouTube gives away.
// The cap is therefore checked against the audio path only — a captioned video
// costs no minutes and must not be refused when the meter is full.
func (s *CaptureService) fetchYouTube(ctx context.Context, videoURL string, orgID string) (string, error) {
	videoID := s.extractYouTubeID(videoURL)
	if videoID == "" {
		return "", fmt.Errorf("unable to extract YouTube video ID")
	}

	// yt-dlp is the fast path when it is installed and YouTube lets this host
	// through; a server without it, or one YouTube blocks (datacenter
	// addresses often are), reads the video from its address instead.
	var captionErr error
	if ytDlpAvailable() {
		text, err := s.fetchYouTubeCaptions(ctx, videoURL, videoID)
		if err == nil && strings.TrimSpace(text) != "" {
			s.log.Info("captured YouTube captions without transcription", "video_id", videoID)
			return text, nil
		}
		captionErr = err
		s.log.Info("no usable YouTube captions", "video_id", videoID, "reason", err)
	}

	if text, err := s.transcribeVideoByURL(ctx, videoURL, orgID); err == nil {
		return text, nil
	} else if !errors.Is(err, errNoVideoReader) {
		s.log.Warn("reading the YouTube video from its address failed", "video_id", videoID, "error", err)
		if !ytDlpAvailable() {
			return "", fmt.Errorf("this video could not be read: %w", err)
		}
	}

	if !ytDlpAvailable() {
		return "", fmt.Errorf("this server can't read YouTube videos: no transcription provider that reads videos is configured")
	}
	if captionErr != nil {
		s.log.Info("falling back to audio transcription", "video_id", videoID)
	}
	return s.transcribeYouTubeAudio(ctx, videoURL, videoID, orgID)
}

// ytDlpAvailable reports whether the yt-dlp executable is installed.
var ytDlpAvailable = func() bool {
	_, err := exec.LookPath("yt-dlp")
	return err == nil
}

// errNoVideoReader means the configured transcription provider cannot read a
// video from its address.
var errNoVideoReader = errors.New("no video-reading provider configured")

// videoURLTranscriber is implemented by providers that can read a public video
// straight from its address (Gemini).
type videoURLTranscriber interface {
	TranscribeVideoURL(ctx context.Context, videoURL string) (providers.TranscribeResponse, error)
}

// transcribeVideoByURL has the provider read a public video from its address.
// It costs the org transcription time, so the cap is enforced and the video's
// length is recorded.
func (s *CaptureService) transcribeVideoByURL(ctx context.Context, videoURL, orgID string) (string, error) {
	vt, ok := s.transcriber.(videoURLTranscriber)
	if !ok || s.transcriber == nil {
		return "", errNoVideoReader
	}
	allowed, _, err := s.meterSvc.CheckCap(ctx, orgID, "transcription")
	if err != nil {
		s.log.Error("failed to check transcription cap for a video", "error", err)
	} else if !allowed {
		return "", fmt.Errorf("transcription limit reached (PLAN_LIMIT)")
	}
	resp, err := vt.TranscribeVideoURL(ctx, videoURL)
	if err != nil {
		return "", err
	}
	if resp.DurationSeconds > 0 {
		s.meterSvc.Record(ctx, orgID, metering.MetricMediaTranscription, int64(resp.DurationSeconds))
	}
	return resp.Text, nil
}

// youtubeTitle asks YouTube's public oEmbed endpoint for the video's title,
// which needs no key and works from any server. A failure only costs the card
// its real title.
func (s *CaptureService) youtubeTitle(ctx context.Context, videoURL string) string {
	endpoint := s.oembedBase() + "?format=json&url=" + url.QueryEscape(videoURL)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return ""
	}
	resp, err := s.client(8 * time.Second).Do(req)
	if err != nil {
		return ""
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return ""
	}
	var o struct {
		Title  string `json:"title"`
		Author string `json:"author_name"`
	}
	body, err := readCapped(resp.Body, 64<<10)
	if err != nil || json.Unmarshal(body, &o) != nil || strings.TrimSpace(o.Title) == "" {
		return ""
	}
	if o.Author != "" {
		return o.Title + " — " + o.Author
	}
	return o.Title
}

func (s *CaptureService) oembedBase() string {
	if s.oembedURL != "" {
		return s.oembedURL
	}
	return "https://www.youtube.com/oembed"
}

// fetchYouTubeCaptions tries two yt-dlp passes without fetching the video
// itself, in order: a manually-authored English track (trustworthy
// regardless of the video's spoken language, and common enough to check
// first), then the auto-generated track in the video's own original
// language. It deliberately never requests "all" languages in one call — see
// the comment on manualSubtitleLangs/autoOriginalSubtitleLang for why that
// blew up against YouTube's translate-on-demand rate limit during testing.
func (s *CaptureService) fetchYouTubeCaptions(ctx context.Context, videoURL, videoID string) (string, error) {
	if text, err := s.runYtDlpSubtitleFetch(ctx, videoURL, manualSubtitleLangs, false); err == nil {
		return text, nil
	}
	text, err := s.runYtDlpSubtitleFetch(ctx, videoURL, autoOriginalSubtitleLang, true)
	if err != nil {
		return "", fmt.Errorf("no caption track published for this video")
	}
	return text, nil
}

// runYtDlpSubtitleFetch downloads one subtitle pass — manual-only when
// auto is false, auto-generated-only when true — and returns its parsed text.
func (s *CaptureService) runYtDlpSubtitleFetch(ctx context.Context, videoURL, langs string, auto bool) (string, error) {
	dir, err := os.MkdirTemp("", "yt-subs-")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(dir)

	outTmpl := filepath.Join(dir, "%(id)s.%(ext)s")
	args := []string{"--skip-download", "--sub-langs", langs, "--sub-format", "vtt", "-o", outTmpl}
	if auto {
		args = append(args, "--write-auto-subs")
	} else {
		args = append(args, "--write-subs")
	}
	args = append(args, videoURL)

	cmd := exec.CommandContext(ctx, "yt-dlp", args...) // #nosec G204 -- binary path is operator-configured (ffmpeg/yt-dlp); args are separate
	if err := cmd.Run(); err != nil {
		return "", fmt.Errorf("yt-dlp subtitle fetch failed: %w", err)
	}

	files, err := filepath.Glob(filepath.Join(dir, "*.vtt"))
	if err != nil || len(files) == 0 {
		return "", fmt.Errorf("no caption track found for this pass")
	}

	raw, err := os.ReadFile(files[0])
	if err != nil {
		return "", err
	}

	text := parseVTT(string(raw))
	if strings.TrimSpace(text) == "" {
		return "", fmt.Errorf("caption track was empty")
	}
	return text, nil
}

// transcribeYouTubeAudio is the fallback for videos with no captions: it costs
// the org transcription minutes, so the cap is enforced here.
func (s *CaptureService) transcribeYouTubeAudio(ctx context.Context, videoURL, videoID, orgID string) (string, error) {
	allowed, _, err := s.meterSvc.CheckCap(ctx, orgID, "transcription")
	if err != nil {
		s.log.Error("failed to check transcription cap for youtube", "error", err)
	} else if !allowed {
		return "", fmt.Errorf("transcription limit reached (PLAN_LIMIT)")
	}

	// Only a local file will ever exist here: yt-dlp extracts the audio,
	// YouTube exposes no fetchable audio URL to hand a URL-only provider
	// instead. Checked before downloading anything, so an incompatible
	// provider fails fast with a clear, actionable message rather than a
	// wrapped internal error after paying for the download.
	if s.transcriber != nil && !s.transcriber.SupportsLocalFile() {
		return "", fmt.Errorf("this video has no published captions, and the configured transcription provider can't process local audio for a video with no public audio URL — an OpenAI-compatible transcription provider is needed for this fallback")
	}

	tmpFile := filepath.Join(os.TempDir(), fmt.Sprintf("yt-%s.mp3", videoID))
	defer os.Remove(tmpFile)

	cmd := exec.CommandContext(ctx, "yt-dlp", "-x", "--audio-format", "mp3", "-o", tmpFile, videoURL) // #nosec G204 -- binary path is operator-configured (ffmpeg/yt-dlp); args are separate
	if err := cmd.Run(); err != nil {
		return "", fmt.Errorf("yt-dlp download failed: %w", err)
	}

	text, err := s.transcribeAndMeter(ctx, orgID, providers.TranscribeRequest{
		FilePath: tmpFile,
	}, tmpFile)
	if err != nil {
		return "", fmt.Errorf("this video publishes no captions and transcribing its audio failed: %w", err)
	}
	return text, nil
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

	out, err := os.Create(tmpFile) // #nosec G304 -- path is validated or server-generated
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
	out.Close() // #nosec G104 -- best-effort cleanup; the primary error is returned

	// Both are supplied because the providers consume different inputs:
	// DashScope transcribes asynchronously and fetches the URL itself, so a
	// local path is useless to it, while Whisper uploads the bytes we already
	// hold. Sending only the file path made every podcast fail on the default
	// provider with "dashscope requires a remote AudioURL".
	return s.transcribeAndMeter(ctx, orgID, providers.TranscribeRequest{
		AudioURL: audioURL,
		FilePath: tmpFile,
	}, tmpFile)
}

// transcribeAndMeter runs the provider and charges only for work that actually
// happened.
//
// The charge used to be recorded before the provider call, so every failure
// billed the org and the worker's retries multiplied it — one podcast that
// never transcribed consumed an entire month's free allowance. Both audio paths
// go through here so the rule cannot drift apart again.
func (s *CaptureService) transcribeAndMeter(ctx context.Context, orgID string, req providers.TranscribeRequest, probePath string) (string, error) {
	// Bootstrap only warns when the transcriber cannot be built, so this is nil
	// on any deployment without a transcription key. Dereferencing it panicked
	// the worker goroutine and took the whole process down — a pasted podcast
	// link was enough to crash the backend.
	if s.transcriber == nil {
		return "", ErrTranscriptionUnavailable
	}

	resp, err := s.transcriber.Transcribe(ctx, req)
	if err != nil {
		return "", err
	}
	s.meterSvc.Record(ctx, orgID, metering.MetricMediaTranscription, int64(s.transcribedSeconds(resp, probePath)))
	return resp.Text, nil
}

// transcribedSeconds prefers the duration the provider reports, falling back to
// probing the file we downloaded.
func (s *CaptureService) transcribedSeconds(resp providers.TranscribeResponse, path string) int {
	if resp.DurationSeconds > 0 {
		return resp.DurationSeconds
	}
	return s.getAudioDurationSeconds(path)
}

// fetchGeneralWebpage extracts an article's readable body, returning the
// extracted text and the article title (empty when none could be determined).
//
// Readability strips the boilerplate — nav, footers, ads, related-links rails —
// that a plain tag-strip would ingest as though it were the article. Pages that
// are not articles (a search results page, an app shell) defeat it, so a
// tag-strip remains as the fallback rather than failing the capture outright.
func (s *CaptureService) fetchGeneralWebpage(ctx context.Context, targetURL string) (article, error) {
	client := s.client(15 * time.Second)
	req, _ := http.NewRequestWithContext(ctx, "GET", targetURL, nil)
	resp, err := client.Do(req)
	if err != nil {
		return article{}, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return article{}, fmt.Errorf("fetch returned HTTP %d", resp.StatusCode)
	}

	bodyBytes, err := readCapped(resp.Body, maxPageBytes)
	if err != nil {
		return article{}, err
	}

	parsed, err := url.Parse(targetURL)
	if err != nil {
		return article{}, fmt.Errorf("invalid URL: %w", err)
	}

	a := s.extractArticle(bodyBytes, parsed)
	if !a.viaReadability {
		s.log.Info("readability found no article body, falling back to tag-strip", "url", targetURL)
	}
	return a, nil
}

// article is what one readability pass yields from a page.
type article struct {
	text  string
	title string
	// image is the page's lead image as an absolute URL.
	image string
	// viaReadability reports whether readability parsed a body, or the
	// tag-strip fallback was used.
	viaReadability bool
}

// extractArticle pulls the readable body, title and lead image out of an HTML
// page in a single parse.
func (s *CaptureService) extractArticle(body []byte, pageURL *url.URL) article {
	parsed, err := readability.FromReader(bytes.NewReader(body), pageURL)
	if err == nil && strings.TrimSpace(parsed.TextContent) != "" {
		return article{
			text:           strings.TrimSpace(parsed.TextContent),
			title:          strings.TrimSpace(parsed.Title),
			image:          absoluteURL(parsed.Image, pageURL),
			viaReadability: true,
		}
	}
	return article{text: s.stripHTMLTags(string(body))}
}

// absoluteURL resolves a page-relative reference against its page.
//
// Readability hands back og:image exactly as authored, which is routinely a
// site-relative path ("/media/hero.jpg"). Stored as-is it would resolve against
// our own origin in the browser and render as a broken card image.
func absoluteURL(ref string, base *url.URL) string {
	if ref == "" || base == nil {
		return ref
	}
	parsed, err := url.Parse(ref)
	if err != nil {
		return ""
	}
	return base.ResolveReference(parsed).String()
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
	cmd := exec.Command("ffprobe", "-v", "error", "-show_entries", "format=duration", "-of", "default=noprint_wrappers=1:nokey=1", path) // #nosec G204 -- binary path is operator-configured (ffmpeg/yt-dlp); args are separate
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
