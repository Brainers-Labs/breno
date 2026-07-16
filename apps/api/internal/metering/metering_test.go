package metering

import (
	"context"
	"testing"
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
