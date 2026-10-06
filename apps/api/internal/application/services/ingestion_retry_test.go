package services

import (
	"errors"
	"fmt"
	"testing"
	"time"
)

func TestBackoff_DoublesAndCaps(t *testing.T) {
	base, max := 30*time.Second, 5*time.Minute
	want := []time.Duration{30 * time.Second, time.Minute, 2 * time.Minute, 4 * time.Minute, 5 * time.Minute, 5 * time.Minute}
	for i, w := range want {
		if got := Backoff(i+1, base, max); got != w {
			t.Errorf("Backoff(%d) = %v, want %v", i+1, got, w)
		}
	}
	if got := Backoff(0, base, max); got != base {
		t.Errorf("Backoff(0) = %v, want base", got)
	}
}

func TestIsPermanent_Classifies(t *testing.T) {
	permanent := []error{
		Permanent(errors.New("anything")),
		fmt.Errorf("stage 1 — capture: %w", ErrTranscriptionUnavailable),
		fmt.Errorf("stage 1 — capture: %w", ErrSpotifyUnresolved),
		errors.New("capture failed (article): fetch returned HTTP 404"),
		errors.New("capture failed (article): fetch returned HTTP 403"),
		errors.New("SSRF verification failed: private address"),
		errors.New("capture extracted empty content"),
	}
	for _, err := range permanent {
		if !IsPermanent(err) {
			t.Errorf("IsPermanent(%q) = false, want true", err)
		}
	}
	transient := []error{
		errors.New("capture failed (article): fetch returned HTTP 503"),
		errors.New("capture failed (article): fetch returned HTTP 429"),
		errors.New("capture failed (article): fetch returned HTTP 408"),
		errors.New("stage 5b — embedding chunk 0: dial tcp: i/o timeout"),
		errors.New("context deadline exceeded"),
	}
	for _, err := range transient {
		if IsPermanent(err) {
			t.Errorf("IsPermanent(%q) = true, want false", err)
		}
	}
	if IsPermanent(nil) {
		t.Error("IsPermanent(nil) = true")
	}
}
