package metering

import (
	"context"
	"testing"
	"time"
)

func TestCheckCap_NilPoolReturnsTrue(t *testing.T) {
	svc := NewService(nil)
	allowed, rem, err := svc.CheckCap(context.Background(), "", "chat")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !allowed || rem != 999999 {
		t.Errorf("expected allowed=true, remaining=999999, got %v, %d", allowed, rem)
	}

	allowedTrans, remTrans, err := svc.CheckCap(context.Background(), "", "transcription")
	if err != nil {
		t.Fatalf("unexpected error on transcription check: %v", err)
	}
	if !allowedTrans || remTrans != 999999 {
		t.Errorf("expected allowed=true for transcription, got %v, %d", allowedTrans, remTrans)
	}
}

// Report must degrade gracefully like the rest of the service's nil-pool
// paths (CheckCap, Record) — calling pool.Query on a nil *pgxpool.Pool
// panics rather than errors, so this is a real crash risk if it regresses.
func TestReport_NilPoolReturnsEmptyRollupNoError(t *testing.T) {
	svc := NewService(nil)
	rollups, err := svc.Report(context.Background(), "some-org", time.Now().AddDate(0, 0, -30))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(rollups) != 0 {
		t.Errorf("expected an empty rollup slice, got %v", rollups)
	}
}
