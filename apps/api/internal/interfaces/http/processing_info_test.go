package http

import (
	"testing"
	"time"

	"company-brain/api/internal/domain/entities"
)

func TestProcessingInfo(t *testing.T) {
	future := time.Now().Add(10 * time.Minute)

	failed := processingInfo(&entities.Document{Status: "failed"}, &entities.ProcessingJob{Status: "failed", ErrorMessage: "fetch returned HTTP 404", Attempts: 1, MaxAttempts: 5})
	if failed.FailureReason != "fetch returned HTTP 404" || failed.EnrichmentWarning != "" {
		t.Fatalf("failed: %+v", failed)
	}
	if noJob := processingInfo(&entities.Document{Status: "failed"}, nil); noJob.FailureReason == "" {
		t.Fatal("a failed document without a job must still carry a reason")
	}

	retrying := processingInfo(&entities.Document{Status: "queued"}, &entities.ProcessingJob{Status: "queued", ErrorMessage: "HTTP 503", NextAttemptAt: &future, Attempts: 2, MaxAttempts: 5})
	if retrying.RetryAt == nil || retrying.LastError != "HTTP 503" || retrying.FailureReason != "" {
		t.Fatalf("retrying: %+v", retrying)
	}

	notEnriched := processingInfo(&entities.Document{Status: "completed"}, &entities.ProcessingJob{Status: "completed", EnrichmentWarning: "Searchable, but not enriched"})
	if notEnriched.EnrichmentWarning == "" || notEnriched.FailureReason != "" {
		t.Fatalf("not enriched: %+v", notEnriched)
	}

	ready := processingInfo(&entities.Document{Status: "completed"}, &entities.ProcessingJob{Status: "completed"})
	if ready.EnrichmentWarning != "" || ready.FailureReason != "" || ready.RetryAt != nil {
		t.Fatalf("ready: %+v", ready)
	}
}
