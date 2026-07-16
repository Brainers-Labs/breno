package services

import (
	"bytes"
	"strings"
	"testing"
)

func TestReadCappedUnderLimit(t *testing.T) {
	body := strings.Repeat("a", 100)
	got, err := readCapped(bytes.NewBufferString(body), 1000)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(got) != 100 {
		t.Errorf("read %d bytes, want 100", len(got))
	}
}

func TestReadCappedAtLimit(t *testing.T) {
	body := strings.Repeat("a", 100)
	got, err := readCapped(bytes.NewBufferString(body), 100)
	if err != nil {
		t.Fatalf("a body exactly at the limit must be accepted, got: %v", err)
	}
	if len(got) != 100 {
		t.Errorf("read %d bytes, want 100", len(got))
	}
}

// Oversized bodies must error rather than truncate: a half-read article would
// otherwise be ingested as though it were the whole document.
func TestReadCappedOverLimitErrors(t *testing.T) {
	body := strings.Repeat("a", 5000)
	if _, err := readCapped(bytes.NewBufferString(body), 100); err == nil {
		t.Fatal("expected an error for a body over the limit, got nil")
	}
}
