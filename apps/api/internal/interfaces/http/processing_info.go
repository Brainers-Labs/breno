package http

import (
	"context"
	"time"

	"company-brain/api/internal/application/dto"
	"company-brain/api/internal/domain/entities"
)

// latestJobsLookup is the batched job read the document list needs; the
// postgres job repository provides it (repositories.ProcessingJobQueue).
type latestJobsLookup interface {
	LatestForDocs(ctx context.Context, docIDs []string) (map[string]*entities.ProcessingJob, error)
}

// latestJobs returns each document's newest job, or an empty map when the
// repository can't batch (a test fake) or the read fails — a list without
// failure reasons is still a list.
func (h *DocumentHandler) latestJobs(ctx context.Context, docs []*entities.Document) map[string]*entities.ProcessingJob {
	out := map[string]*entities.ProcessingJob{}
	l, ok := h.jobRepo.(latestJobsLookup)
	if !ok || len(docs) == 0 {
		return out
	}
	ids := make([]string, 0, len(docs))
	for _, d := range docs {
		ids = append(ids, d.ID)
	}
	found, err := l.LatestForDocs(ctx, ids)
	if err != nil {
		h.log.Warn("could not load processing state for documents", "error", err)
		return out
	}
	return found
}

// processingInfo derives the user-facing processing detail for a document
// from its newest job (see dto.ProcessingInfo).
func processingInfo(doc *entities.Document, job *entities.ProcessingJob) dto.ProcessingInfo {
	var info dto.ProcessingInfo
	if job == nil {
		if doc.Status == "failed" {
			info.FailureReason = "Processing failed."
		}
		return info
	}
	info.Attempts, info.MaxAttempts = job.Attempts, job.MaxAttempts
	switch {
	case doc.Status == "failed":
		info.FailureReason = job.ErrorMessage
		if info.FailureReason == "" {
			info.FailureReason = "Processing failed."
		}
	case job.Status == "queued" && job.ErrorMessage != "":
		info.LastError = job.ErrorMessage
		if job.NextAttemptAt != nil && job.NextAttemptAt.After(time.Now()) {
			t := *job.NextAttemptAt
			info.RetryAt = &t
		}
	case job.Status == "processing" && job.ErrorMessage != "":
		info.LastError = job.ErrorMessage
	}
	if job.Status == "completed" {
		info.EnrichmentWarning = job.EnrichmentWarning
	}
	return info
}
