package services

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"testing"

	"company-brain/api/internal/ai/providers"
)

// spyMeter records what the capture path charges.
type spyMeter struct {
	records []struct {
		metric string
		qty    int64
	}
	capAllowed bool
}

func (m *spyMeter) CheckCap(ctx context.Context, orgID string, action string) (bool, int, error) {
	return m.capAllowed, 100, nil
}

func (m *spyMeter) Record(ctx context.Context, orgID, metric string, quantity int64) {
	m.records = append(m.records, struct {
		metric string
		qty    int64
	}{metric, quantity})
}

func (m *spyMeter) totalFor(metric string) int64 {
	var t int64
	for _, r := range m.records {
		if r.metric == metric {
			t += r.qty
		}
	}
	return t
}

type failingTranscriber struct{ calls int }

func (f *failingTranscriber) Transcribe(ctx context.Context, req providers.TranscribeRequest) (providers.TranscribeResponse, error) {
	f.calls++
	return providers.TranscribeResponse{}, fmt.Errorf("provider rejected the request")
}
func (f *failingTranscriber) SupportsLocalFile() bool { return true }

type fixedTranscriber struct{ seconds int }

func (f *fixedTranscriber) Transcribe(ctx context.Context, req providers.TranscribeRequest) (providers.TranscribeResponse, error) {
	return providers.TranscribeResponse{Text: "hello", DurationSeconds: f.seconds}, nil
}
func (f *fixedTranscriber) SupportsLocalFile() bool { return true }

func newMeteredService(m *spyMeter, tr providers.Transcriber) *CaptureService {
	return NewCaptureService(&mockDocRepo{}, &mockEvRepo{}, &mockJobRepo{}, m, tr,
		slog.New(slog.NewTextHandler(os.Stdout, nil)))
}

// A transcription that never happened must never be charged.
//
// The meter was recorded before the provider call, so every failure billed the
// org and the worker's retries multiplied it: a single podcast that never
// transcribed once burned an entire month's free allowance (8,205s charged
// against a 7,200s cap, across five failed attempts).
func TestFailedTranscriptionIsNotCharged(t *testing.T) {
	meter := &spyMeter{capAllowed: true}
	svc := newMeteredService(meter, &failingTranscriber{})

	_, err := svc.transcribeAndMeter(context.Background(), "org1",
		providers.TranscribeRequest{AudioURL: "https://example.com/a.mp3"}, "")

	if err == nil {
		t.Fatal("expected the provider failure to surface")
	}
	if got := meter.totalFor("media_transcription_seconds"); got != 0 {
		t.Errorf("charged %d seconds for a transcription that failed, want 0", got)
	}
}

// Retries must not compound the charge for work that never succeeded.
func TestRepeatedFailuresNeverAccumulateCharges(t *testing.T) {
	meter := &spyMeter{capAllowed: true}
	svc := newMeteredService(meter, &failingTranscriber{})

	for i := 0; i < 5; i++ {
		_, _ = svc.transcribeAndMeter(context.Background(), "org1",
			providers.TranscribeRequest{AudioURL: "https://example.com/a.mp3"}, "")
	}

	if got := meter.totalFor("media_transcription_seconds"); got != 0 {
		t.Errorf("five failed attempts charged %d seconds, want 0", got)
	}
}

// A successful transcription is charged once, for the duration the provider
// reports.
func TestSuccessfulTranscriptionIsChargedOnce(t *testing.T) {
	meter := &spyMeter{capAllowed: true}
	svc := newMeteredService(meter, &fixedTranscriber{seconds: 930})

	text, err := svc.transcribeAndMeter(context.Background(), "org1",
		providers.TranscribeRequest{AudioURL: "https://example.com/a.mp3"}, "")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if text != "hello" {
		t.Errorf("text = %q", text)
	}
	if got := meter.totalFor("media_transcription_seconds"); got != 930 {
		t.Errorf("charged %d seconds, want 930 (the provider's reported duration)", got)
	}
	if len(meter.records) != 1 {
		t.Errorf("recorded %d events, want exactly 1", len(meter.records))
	}
}

// Bootstrap only warns when the transcription provider cannot be built and
// leaves the transcriber nil. Audio capture must answer for that rather than
// dereference it: the panic happened in the worker goroutine, so a pasted
// podcast link took the whole backend process down.
func TestNilTranscriberDoesNotPanic(t *testing.T) {
	meter := &spyMeter{capAllowed: true}
	svc := newMeteredService(meter, nil)

	_, err := svc.transcribeAndMeter(context.Background(), "org1",
		providers.TranscribeRequest{AudioURL: "https://example.com/a.mp3"}, "")

	if err == nil {
		t.Fatal("expected an error, got nil")
	}
	if !errors.Is(err, ErrTranscriptionUnavailable) {
		t.Errorf("err = %v, want ErrTranscriptionUnavailable", err)
	}
	if got := meter.totalFor("media_transcription_seconds"); got != 0 {
		t.Errorf("charged %d seconds with no transcriber, want 0", got)
	}
}

// An audio link is refused at queue time when transcription is unavailable, so
// the user is told immediately instead of watching a job fail.
func TestQueueCaptureRefusesAudioWithoutTranscriber(t *testing.T) {
	docRepo := &mockDocRepo{}
	svc := NewCaptureService(docRepo, &mockEvRepo{}, &mockJobRepo{}, &spyMeter{capAllowed: true}, nil,
		slog.New(slog.NewTextHandler(os.Stdout, nil)))

	for _, u := range []string{
		"https://example.com/episode.mp3",
		"https://podcasts.apple.com/us/podcast/x/id123?i=456",
	} {
		_, _, err := svc.QueueCapture(context.Background(), "org1", u, "concise", nil)
		if !errors.Is(err, ErrTranscriptionUnavailable) {
			t.Errorf("QueueCapture(%s) err = %v, want ErrTranscriptionUnavailable", u, err)
		}
	}
	if len(docRepo.docs) != 0 {
		t.Errorf("created %d documents for un-capturable links, want 0", len(docRepo.docs))
	}
}
