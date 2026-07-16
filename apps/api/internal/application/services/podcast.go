package services

import (
	"context"
	"encoding/json"
	"encoding/xml"
	"fmt"
	"net/http"
	"net/url"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"company-brain/api/internal/shared/httpclient"
)

// ErrSpotifyUnsupported is returned for Spotify episode links. Spotify exposes
// neither a transcript API nor an addressable audio URL, so there is nothing to
// capture. We say so plainly rather than failing with a generic error and
// letting the user assume it is a bug.
var ErrSpotifyUnsupported = fmt.Errorf(
	"Spotify does not publish episode audio or transcripts through its API, so this link cannot be captured. " +
		"Paste the episode's Apple Podcasts link or its RSS feed URL instead")

var appleEpisodeIDRe = regexp.MustCompile(`[?&]i=(\d+)`)
var applePodcastIDRe = regexp.MustCompile(`/id(\d+)`)

// isPodcastLink reports whether a URL is a podcast reference that needs
// resolving to an audio source, as opposed to a direct audio file.
func isPodcastLink(u *url.URL) bool {
	host := strings.ToLower(u.Hostname())
	switch {
	case strings.Contains(host, "podcasts.apple.com"),
		strings.Contains(host, "open.spotify.com"):
		return true
	}
	return isFeedURL(u)
}

// isFeedURL reports whether a URL looks like an RSS/Atom feed.
func isFeedURL(u *url.URL) bool {
	ext := strings.ToLower(filepath.Ext(u.Path))
	if ext == ".xml" || ext == ".rss" {
		return true
	}
	path := strings.ToLower(u.Path)
	return strings.Contains(path, "/feed") || strings.Contains(path, "/rss")
}

// resolvePodcastAudio turns a podcast link into a direct audio URL.
func (s *CaptureService) resolvePodcastAudio(ctx context.Context, u *url.URL) (string, error) {
	host := strings.ToLower(u.Hostname())

	switch {
	case strings.Contains(host, "open.spotify.com"):
		return "", ErrSpotifyUnsupported
	case strings.Contains(host, "podcasts.apple.com"):
		return s.resolveAppleAudio(ctx, u)
	case isFeedURL(u):
		return s.firstEnclosureFromFeed(ctx, u.String())
	}

	return "", fmt.Errorf("unrecognised podcast link")
}

// resolveAppleAudio resolves an Apple Podcasts link via the public iTunes
// lookup API.
//
// An episode link (…?i=<episodeID>) resolves directly to that episode's audio.
// A show link has no episode to pick, so it falls back to the show's RSS feed
// and takes the latest episode — which is what "save this podcast" means when
// no episode is named.
func (s *CaptureService) resolveAppleAudio(ctx context.Context, u *url.URL) (string, error) {
	if m := appleEpisodeIDRe.FindStringSubmatch(u.String()); len(m) == 2 {
		if audio, err := s.lookupAppleEpisode(ctx, m[1]); err == nil && audio != "" {
			return audio, nil
		} else if err != nil {
			s.log.Info("apple episode lookup failed, trying the show feed", "reason", err)
		}
	}

	m := applePodcastIDRe.FindStringSubmatch(u.Path)
	if len(m) != 2 {
		return "", fmt.Errorf("could not find a podcast id in the Apple link")
	}

	feedURL, err := s.lookupAppleFeed(ctx, m[1])
	if err != nil {
		return "", err
	}
	return s.firstEnclosureFromFeed(ctx, feedURL)
}

type itunesResponse struct {
	Results []struct {
		FeedURL    string `json:"feedUrl"`
		EpisodeURL string `json:"episodeUrl"`
	} `json:"results"`
}

func (s *CaptureService) itunesLookup(ctx context.Context, query string) (*itunesResponse, error) {
	client := httpclient.SSRFSafeClient(15 * time.Second)
	req, err := http.NewRequestWithContext(ctx, "GET", "https://itunes.apple.com/lookup?"+query, nil)
	if err != nil {
		return nil, err
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("itunes lookup returned HTTP %d", resp.StatusCode)
	}

	body, err := readCapped(resp.Body, maxPageBytes)
	if err != nil {
		return nil, err
	}

	var out itunesResponse
	if err := json.Unmarshal(body, &out); err != nil {
		return nil, fmt.Errorf("itunes lookup returned unreadable JSON: %w", err)
	}
	return &out, nil
}

func (s *CaptureService) lookupAppleEpisode(ctx context.Context, episodeID string) (string, error) {
	out, err := s.itunesLookup(ctx, "id="+url.QueryEscape(episodeID)+"&entity=podcastEpisode")
	if err != nil {
		return "", err
	}
	for _, r := range out.Results {
		if r.EpisodeURL != "" {
			return r.EpisodeURL, nil
		}
	}
	return "", fmt.Errorf("no episode audio in the itunes lookup")
}

func (s *CaptureService) lookupAppleFeed(ctx context.Context, podcastID string) (string, error) {
	out, err := s.itunesLookup(ctx, "id="+url.QueryEscape(podcastID)+"&entity=podcast")
	if err != nil {
		return "", err
	}
	for _, r := range out.Results {
		if r.FeedURL != "" {
			return r.FeedURL, nil
		}
	}
	return "", fmt.Errorf("no RSS feed in the itunes lookup")
}

// rssFeed is the minimal slice of RSS needed to find episode audio.
type rssFeed struct {
	Channel struct {
		Items []struct {
			Title     string `xml:"title"`
			Enclosure struct {
				URL string `xml:"url,attr"`
			} `xml:"enclosure"`
		} `xml:"item"`
	} `xml:"channel"`
}

// firstEnclosureFromFeed fetches an RSS feed and returns the newest episode's
// audio URL. RSS orders items newest-first by convention.
func (s *CaptureService) firstEnclosureFromFeed(ctx context.Context, feedURL string) (string, error) {
	parsed, err := url.Parse(feedURL)
	if err != nil {
		return "", fmt.Errorf("invalid feed URL: %w", err)
	}
	if err := httpclient.IsURLSafe(parsed); err != nil {
		return "", fmt.Errorf("feed URL rejected: %w", err)
	}

	client := httpclient.SSRFSafeClient(20 * time.Second)
	req, err := http.NewRequestWithContext(ctx, "GET", feedURL, nil)
	if err != nil {
		return "", err
	}
	resp, err := client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("feed returned HTTP %d", resp.StatusCode)
	}

	body, err := readCapped(resp.Body, maxFeedBytes)
	if err != nil {
		return "", err
	}

	var feed rssFeed
	if err := xml.Unmarshal(body, &feed); err != nil {
		return "", fmt.Errorf("could not parse the podcast feed: %w", err)
	}

	for _, item := range feed.Channel.Items {
		if item.Enclosure.URL != "" {
			return item.Enclosure.URL, nil
		}
	}
	return "", fmt.Errorf("no episode audio found in the feed")
}
