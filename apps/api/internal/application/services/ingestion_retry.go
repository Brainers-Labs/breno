package services

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"

	"company-brain/api/internal/domain/entities"
	"company-brain/api/internal/infrastructure/database/postgres"
	appErrors "company-brain/api/internal/shared/errors"
	"github.com/google/uuid"
)

// Retry policy for processing jobs (migration 089). A transient failure
// (network blip, provider 5xx/429, embedding outage, DB hiccup) re-queues the
// job with exponential backoff; a permanent one (no text to read, a 404 page,
// an unsupported source) fails at once with its reason. Either way the last
// attempt (processing_jobs.max_attempts, default 5) fails for good.
const (
	DefaultRetryBase  = 30 * time.Second
	DefaultRetryCap   = 30 * time.Minute
	DefaultJobLease   = 2 * time.Minute
	reapBatchLimit    = 100
	directWorkerLabel = "direct"
)

// ErrJobInFlight: a retry was asked for while the document's job is running.
var ErrJobInFlight = errors.New("this item is being processed right now")

// ErrJobNotClaimable: ProcessJob found the job not queued (already running
// elsewhere, finished, or failed).
var ErrJobNotClaimable = errors.New("processing job is not queued or is held by another worker")

// permanentError marks a failure retrying cannot fix.
type permanentError struct{ err error }

func (p *permanentError) Error() string { return p.err.Error() }
func (p *permanentError) Unwrap() error { return p.err }

// Permanent wraps err so the job fails without automatic retries.
func Permanent(err error) error {
	if err == nil {
		return nil
	}
	return &permanentError{err: err}
}

var httpStatusRe = regexp.MustCompile(`HTTP (\d{3})`)

// IsPermanent reports whether a job failure should not be retried
// automatically. Explicitly wrapped errors are permanent; capture failures
// are classified by what they say, because CaptureService reports most
// outcomes as formatted errors: a 4xx (other than 408/425/429), an SSRF
// refusal, an invalid URL, empty content, or an unsupported source will not
// fix themselves. Everything else — timeouts, 5xx, 429, provider outages —
// is transient.
func IsPermanent(err error) bool {
	if err == nil {
		return false
	}
	var p *permanentError
	if errors.As(err, &p) {
		return true
	}
	if errors.Is(err, ErrTranscriptionUnavailable) || errors.Is(err, ErrSpotifyUnresolved) {
		return true
	}
	msg := err.Error()
	for _, marker := range []string{"SSRF", "invalid source URL", "document has no source URL", "extracted empty content", "no extractable text"} {
		if strings.Contains(msg, marker) {
			return true
		}
	}
	if m := httpStatusRe.FindStringSubmatch(msg); m != nil {
		code, _ := strconv.Atoi(m[1])
		if code >= 400 && code < 500 && code != 408 && code != 425 && code != 429 {
			return true
		}
	}
	return false
}

// Backoff is the delay before retry number `attempt` (1-based: the delay
// after the first failed attempt is base). Doubles per attempt, capped.
func Backoff(attempt int, base, max time.Duration) time.Duration {
	if attempt < 1 {
		attempt = 1
	}
	d := base
	for i := 1; i < attempt; i++ {
		d *= 2
		if d >= max {
			return max
		}
	}
	if d > max {
		return max
	}
	return d
}

// SetRetryPolicy overrides the backoff base/cap and the job lease (tests and
// operators); zero values keep the defaults.
func (s *AIPipelineService) SetRetryPolicy(base, max, lease time.Duration) {
	if base > 0 {
		s.retryBase = base
	}
	if max > 0 {
		s.retryCap = max
	}
	if lease > 0 {
		s.lease = lease
	}
}

// SetWakeHook is called after a retry re-queues a job, so a local worker
// picks it up immediately instead of on its next poll.
func (s *AIPipelineService) SetWakeHook(fn func()) { s.wake = fn }

// RetryDocument re-runs a document's whole processing path: its latest job
// is reset (attempts, error and warning cleared; due now) and the document
// returns to "queued". A URL capture is re-fetched (force_capture), so a
// retry after a dead link or a paywall actually goes back to the source.
//
// Billing is untouched: the ingestion debit is keyed on the document
// ("ingest_<doc id>") and was charged once at upload; retries never pass
// through the ingestion path again.
func (s *AIPipelineService) RetryDocument(ctx context.Context, orgID, docID string) (*entities.ProcessingJob, error) {
	if s.queue == nil {
		return nil, errors.New("processing queue unavailable")
	}
	if orgUUID, err := uuid.Parse(orgID); err == nil {
		ctx = postgres.WithOrgID(ctx, orgUUID)
	}
	doc, err := s.docRepo.GetByIDForOrg(ctx, docID, orgID)
	if err != nil {
		return nil, err
	}

	job, err := s.jobRepo.GetByDocumentID(ctx, docID)
	if err != nil && !errors.Is(err, appErrors.ErrNotFound) {
		return nil, err
	}
	if job == nil || job.OrgID != orgID {
		// The document outlived its job (or never had one): queue a fresh
		// one rather than leaving the item stuck.
		now := time.Now()
		job = &entities.ProcessingJob{ID: uuid.NewString(), DocID: docID, OrgID: orgID, Status: "queued", CreatedAt: now, UpdatedAt: now}
		if err := s.jobRepo.Create(ctx, job); err != nil {
			return nil, fmt.Errorf("create processing job: %w", err)
		}
	}

	isURL := doc.SourceURL != nil && *doc.SourceURL != ""
	ok, err := s.queue.Requeue(ctx, job.ID, isURL)
	if err != nil {
		return nil, err
	}
	if !ok {
		return job, ErrJobInFlight
	}
	s.setDocStatus(ctx, docID, "queued")
	if s.wake != nil {
		s.wake()
	}
	if fresh, err := s.jobRepo.GetByJobID(ctx, job.ID); err == nil {
		job = fresh
	}
	return job, nil
}

// RetryIfFailed re-queues docID only when it failed — what re-capturing an
// already-captured URL should do (the capture service hands back the existing
// document; a failed one must not just be pointed at again).
func (s *AIPipelineService) RetryIfFailed(ctx context.Context, orgID, docID string) (*entities.ProcessingJob, bool, error) {
	if orgUUID, err := uuid.Parse(orgID); err == nil {
		ctx = postgres.WithOrgID(ctx, orgUUID)
	}
	doc, err := s.docRepo.GetByIDForOrg(ctx, docID, orgID)
	if err != nil {
		return nil, false, err
	}
	if doc.Status != "failed" {
		return nil, false, nil
	}
	job, err := s.RetryDocument(ctx, orgID, docID)
	if err != nil {
		return nil, false, err
	}
	return job, true, nil
}

// ReapExpired reclaims jobs whose worker lease lapsed (a crashed or hung
// worker) and brings their documents' status in line: back to "queued" for a
// re-queued job, "failed" once its attempts are exhausted.
func (s *AIPipelineService) ReapExpired(ctx context.Context) (int, error) {
	if s.queue == nil {
		return 0, nil
	}
	jobs, err := s.queue.ReapExpired(ctx, reapBatchLimit)
	if err != nil {
		return 0, err
	}
	for _, j := range jobs {
		jctx := ctx
		if orgUUID, perr := uuid.Parse(j.OrgID); perr == nil {
			jctx = postgres.WithOrgID(ctx, orgUUID)
		}
		status := "queued"
		if j.Status == "failed" {
			status = "failed"
		}
		s.setDocStatus(jctx, j.DocID, status)
		s.log.Warn("reaped processing job with lapsed lease", "job_id", j.ID, "doc_id", j.DocID, "attempts", j.Attempts, "now", j.Status)
	}
	return len(jobs), nil
}

// setDocStatus re-reads the document before writing, so a status change never
// overwrites a title/thumbnail the capture stage just stored.
func (s *AIPipelineService) setDocStatus(ctx context.Context, docID, status string) {
	doc, err := s.docRepo.GetByID(ctx, docID)
	if err != nil {
		s.log.Warn("could not load document to set status", "doc_id", docID, "status", status, "error", err)
		return
	}
	if doc.Status == status {
		return
	}
	doc.Status = status
	doc.UpdatedAt = time.Now()
	if err := s.docRepo.Update(ctx, doc); err != nil {
		s.log.Warn("could not set document status", "doc_id", docID, "status", status, "error", err)
	}
}
