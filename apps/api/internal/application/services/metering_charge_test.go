package services

import (
	"context"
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

type fixedTranscriber struct{ seconds int }

func (f *fixedTranscriber) Transcribe(ctx context.Context, req providers.TranscribeRequest) (providers.TranscribeResponse, error) {
	return providers.TranscribeResponse{Text: "hello", DurationSeconds: f.seconds}, nil
}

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
