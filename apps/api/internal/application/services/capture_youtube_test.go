package services

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"company-brain/api/internal/ai/providers"
	"company-brain/api/internal/metering"
)

// videoReader is a transcription provider that can read a video from its address.
type videoReader struct {
	mockTranscriber
	gotURL string
	resp   providers.TranscribeResponse
	err    error
}

func (v *videoReader) TranscribeVideoURL(_ context.Context, u string) (providers.TranscribeResponse, error) {
	v.gotURL = u
	return v.resp, v.err
}

func youtubeService(t *testing.T, tr providers.Transcriber, meter *spyMeter) *CaptureService {
	t.Helper()
	srv := httptest.NewServer(http.NotFoundHandler())
	t.Cleanup(srv.Close)
	svc, _, _, _ := linkTestService(t, srv)
	svc.transcriber = tr
	svc.meterSvc = meter
	svc.log = slog.New(slog.NewTextHandler(io.Discard, nil))
	return svc
}

func withoutYtDlp(t *testing.T) {
	t.Helper()
	old := ytDlpAvailable
	ytDlpAvailable = func() bool { return false }
	t.Cleanup(func() { ytDlpAvailable = old })
}

// The production image has no yt-dlp, and YouTube blocks datacenter addresses
// anyway: the video is read from its address and the length is recorded.
func TestFetchYouTube_WithoutYtDlpTheProviderReadsTheVideoByAddress(t *testing.T) {
	withoutYtDlp(t)
	meter := &spyMeter{capAllowed: true}
	vr := &videoReader{resp: providers.TranscribeResponse{Text: "We discuss the Q3 roadmap.", DurationSeconds: 95}}
	svc := youtubeService(t, vr, meter)

	text, err := svc.fetchYouTube(t.Context(), "https://www.youtube.com/watch?v=dQw4w9WgXcQ", "org-1")
	if err != nil || text != "We discuss the Q3 roadmap." {
		t.Fatalf("err=%v text=%q", err, text)
	}
	if vr.gotURL != "https://www.youtube.com/watch?v=dQw4w9WgXcQ" {
		t.Errorf("provider was given %q", vr.gotURL)
	}
	if got := meter.totalFor(metering.MetricMediaTranscription); got != 95 {
		t.Errorf("recorded %d transcription seconds, want 95", got)
	}
}

func TestFetchYouTube_PlanCapStopsAVideoRead(t *testing.T) {
	withoutYtDlp(t)
	vr := &videoReader{resp: providers.TranscribeResponse{Text: "x", DurationSeconds: 10}}
	svc := youtubeService(t, vr, &spyMeter{capAllowed: false})
	_, err := svc.fetchYouTube(t.Context(), "https://youtu.be/dQw4w9WgXcQ", "org-1")
	if err == nil || !strings.Contains(err.Error(), "PLAN_LIMIT") {
		t.Fatalf("err = %v, want a plan-limit error", err)
	}
	if vr.gotURL != "" {
		t.Error("the provider was called after the cap was reached")
	}
}

// With neither yt-dlp nor a video-reading provider the error says so, rather
// than a confusing "executable not found".
func TestFetchYouTube_NothingCanReadItSaysSo(t *testing.T) {
	withoutYtDlp(t)
	svc := youtubeService(t, &mockTranscriber{}, &spyMeter{capAllowed: true})
	_, err := svc.fetchYouTube(t.Context(), "https://youtu.be/dQw4w9WgXcQ", "org-1")
	if err == nil || !strings.Contains(err.Error(), "can't read YouTube videos") {
		t.Fatalf("err = %v", err)
	}
}

func TestFetchYouTube_ProviderFailureIsReportedNotSwallowed(t *testing.T) {
	withoutYtDlp(t)
	svc := youtubeService(t, &videoReader{err: errors.New("video is private")}, &spyMeter{capAllowed: true})
	_, err := svc.fetchYouTube(t.Context(), "https://youtu.be/dQw4w9WgXcQ", "org-1")
	if err == nil || !strings.Contains(err.Error(), "video is private") {
		t.Fatalf("err = %v, want the provider's reason", err)
	}
}

func TestYouTubeTitle_FromOEmbed(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.Contains(r.URL.Query().Get("url"), "dQw4w9WgXcQ") {
			http.NotFound(w, r)
			return
		}
		w.Write([]byte(`{"title":"Q3 planning review","author_name":"Acme Talks"}`))
	}))
	defer srv.Close()
	svc := youtubeService(t, &mockTranscriber{}, &spyMeter{capAllowed: true})
	svc.oembedURL = srv.URL
	svc.newClient = func(d time.Duration) *http.Client { c := srv.Client(); c.Timeout = d; return c }

	if got := svc.youtubeTitle(t.Context(), "https://www.youtube.com/watch?v=dQw4w9WgXcQ"); got != "Q3 planning review — Acme Talks" {
		t.Errorf("title = %q", got)
	}
	if got := svc.youtubeTitle(t.Context(), "https://www.youtube.com/watch?v=missing"); got != "" {
		t.Errorf("a failed lookup must give an empty title, got %q", got)
	}
}
