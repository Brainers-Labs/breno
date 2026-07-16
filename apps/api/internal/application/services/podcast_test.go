package services

import (
	"context"
	"errors"
	"log/slog"
	"net/url"
	"os"
	"strings"
	"testing"

	"company-brain/api/internal/metering"
)

func mustURL(t *testing.T, s string) *url.URL {
	t.Helper()
	u, err := url.Parse(s)
	if err != nil {
		t.Fatalf("could not parse %s: %v", s, err)
	}
	return u
}

func TestIsPodcastLink(t *testing.T) {
	tests := []struct {
		url  string
		want bool
	}{
		{"https://podcasts.apple.com/us/podcast/the-show/id123456?i=1000987", true},
		{"https://open.spotify.com/episode/abc123", true},
		{"https://example.com/feed.xml", true},
		{"https://example.com/podcast.rss", true},
		{"https://example.com/feed/", true},
		{"https://example.com/rss/episodes", true},
		{"https://example.com/article/how-go-works", false},
		{"https://en.wikipedia.org/wiki/Go", false},
	}
	for _, tc := range tests {
		if got := isPodcastLink(mustURL(t, tc.url)); got != tc.want {
			t.Errorf("isPodcastLink(%s) = %v, want %v", tc.url, got, tc.want)
		}
	}
}

// A Spotify link must be refused at queue time with the honest explanation, not
// accepted and failed asynchronously.
func TestQueueCaptureRefusesSpotifyUpFront(t *testing.T) {
	docRepo := &mockDocRepo{}
	svc := NewCaptureService(docRepo, &mockEvRepo{}, &mockJobRepo{}, metering.NewService(nil), &mockTranscriber{},
		slog.New(slog.NewTextHandler(os.Stdout, nil)))

	_, _, err := svc.QueueCapture(context.Background(), "test-org", "https://open.spotify.com/episode/abc123", "detailed")
	if err == nil {
		t.Fatal("expected a Spotify link to be refused, got nil")
	}
	if !errors.Is(err, ErrSpotifyUnsupported) {
		t.Errorf("error = %v, want ErrSpotifyUnsupported", err)
	}
	if len(docRepo.docs) != 0 {
		t.Errorf("a refused link created %d documents, want 0", len(docRepo.docs))
	}
}

func TestSpotifyErrorNamesTheWayRound(t *testing.T) {
	msg := ErrSpotifyUnsupported.Error()
	for _, want := range []string{"Apple Podcasts", "RSS"} {
		if !strings.Contains(msg, want) {
			t.Errorf("the Spotify message should point at %q; got: %s", want, msg)
		}
	}
}
