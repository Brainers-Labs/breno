package services

import (
	"context"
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

// Spotify links are captured, not refused: the episode is resolved through the
// podcast's own feed rather than Spotify's API.
func TestQueueCaptureAcceptsSpotify(t *testing.T) {
	docRepo := &mockDocRepo{}
	svc := NewCaptureService(docRepo, &mockEvRepo{}, &mockJobRepo{}, metering.NewService(nil), &mockTranscriber{},
		slog.New(slog.NewTextHandler(os.Stdout, nil)))

	_, _, err := svc.QueueCapture(context.Background(), "test-org", "https://open.spotify.com/episode/abc123", "detailed", nil)
	if err != nil {
		t.Fatalf("a Spotify link should queue for resolution, got: %v", err)
	}
	if len(docRepo.docs) != 1 {
		t.Errorf("stored %d documents, want 1", len(docRepo.docs))
	}
}

// When resolution genuinely fails, the message must name a route that works.
func TestSpotifyUnresolvedNamesTheWayRound(t *testing.T) {
	msg := ErrSpotifyUnresolved.Error()
	for _, want := range []string{"Apple Podcasts", "RSS"} {
		if !strings.Contains(msg, want) {
			t.Errorf("the message should point at %q; got: %s", want, msg)
		}
	}
}

// Spotify's og:description names the show differently on episode and show
// pages; both must yield the show, since it is what the directory is searched by.
func TestSpotifyShowFromDescription(t *testing.T) {
	tests := []struct{ desc, want string }{
		{"The Daily · Episode", "The Daily"}, // episode page
		{"Podcast · The New York Times · This is what the news should sound like", "The New York Times"}, // show page
		{"Huberman Lab · Episode", "Huberman Lab"},
		{"", ""},
	}
	for _, tc := range tests {
		if got := spotifyShowFromDescription(tc.desc); got != tc.want {
			t.Errorf("spotifyShowFromDescription(%q) = %q, want %q", tc.desc, got, tc.want)
		}
	}
}

// Titles differ in case and punctuation between Spotify and the directory for
// the same episode, so matching normalises before comparing.
func TestNormaliseTitle(t *testing.T) {
	a := normaliseTitle("ICE Ramps Back Up, With Deadly Results")
	b := normaliseTitle("ice ramps back up  with deadly results")
	if a != b {
		t.Errorf("titles should normalise equal: %q vs %q", a, b)
	}
	if normaliseTitle("What’s Epic About the ‘Odyssey’?") == "" {
		t.Error("normalising must not empty a title of ordinary punctuation")
	}
}

// An Apple link carries the show in the path and the episode in ?i=. Both must
// be picked out correctly: the show id is what the lookup queries, and the
// episode id is what the results are matched against.
func TestAppleLinkIDExtraction(t *testing.T) {
	tests := []struct {
		url             string
		wantShow        string
		wantEpisode     string
		hasEpisodeParam bool
	}{
		{"https://podcasts.apple.com/us/podcast/the-daily/id1200361736?i=1000777040232", "1200361736", "1000777040232", true},
		{"https://podcasts.apple.com/gb/podcast/show-name/id999?i=111&uo=4", "999", "111", true},
		{"https://podcasts.apple.com/us/podcast/the-daily/id1200361736", "1200361736", "", false},
	}
	for _, tc := range tests {
		u := mustURL(t, tc.url)
		show := applePodcastIDRe.FindStringSubmatch(u.Path)
		if len(show) != 2 || show[1] != tc.wantShow {
			t.Errorf("show id for %s = %v, want %s", tc.url, show, tc.wantShow)
		}
		ep := appleEpisodeIDRe.FindStringSubmatch(u.String())
		if tc.hasEpisodeParam {
			if len(ep) != 2 || ep[1] != tc.wantEpisode {
				t.Errorf("episode id for %s = %v, want %s", tc.url, ep, tc.wantEpisode)
			}
		} else if len(ep) == 2 {
			t.Errorf("a show link must not yield an episode id, got %s", ep[1])
		}
	}
}
