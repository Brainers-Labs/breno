package services

import (
	"context"
	"encoding/json"
	"encoding/xml"
	"fmt"
	"html"
	"net/http"
	"net/url"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"company-brain/api/internal/shared/httpclient"
)

// ErrSpotifyUnresolved is returned when a Spotify link cannot be traced back to
// the episode's real audio.
//
// Spotify itself publishes no usable audio: its page exposes only a 30-second
// preview. But a podcast on Spotify is the same podcast on its own RSS feed, so
// the episode is resolved by name instead of through Spotify's API. This error
// means that lookup failed — a show absent from the podcast directory, or an
// episode too old to appear in its listing — not that Spotify is unsupported.
var ErrSpotifyUnresolved = fmt.Errorf(
	"this Spotify episode could not be matched to its podcast feed, so its audio cannot be captured. " +
		"Pasting the episode's Apple Podcasts link or the show's RSS feed will work")

var appleEpisodeIDRe = regexp.MustCompile(`[?&]i=(\d+)`)
var applePodcastIDRe = regexp.MustCompile(`/id(\d+)`)
var ogTagRe = regexp.MustCompile(`<meta[^>]+property="og:([a-z]+)"[^>]+content="([^"]*)"`)
var nonAlnumRe = regexp.MustCompile(`[^a-z0-9]+`)

// appleEpisodeListLimit is how far back the show listing is searched for the
// requested episode. The API caps this at 200, and an older episode simply is
// not resolvable this way — better to say so than to hand back the wrong audio.
const appleEpisodeListLimit = 200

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
		return s.resolveSpotifyAudio(ctx, u)
	case strings.Contains(host, "podcasts.apple.com"):
		return s.resolveAppleAudio(ctx, u)
	case isFeedURL(u):
		return s.firstEnclosureFromFeed(ctx, u.String())
	}

	return "", fmt.Errorf("unrecognised podcast link")
}

// resolveSpotifyAudio traces a Spotify link back to the episode's real audio.
//
// Spotify's own page carries only a 30-second preview in og:audio, which would
// be a silent trap: it downloads and transcribes cleanly while capturing almost
// none of the episode. It is never used. Instead the page's og tags name the
// episode and its show — served server-side, so no API key or JS is needed —
// and the episode is then found in the public podcast directory by name, which
// is where the full audio lives.
func (s *CaptureService) resolveSpotifyAudio(ctx context.Context, u *url.URL) (string, error) {
	tags, err := s.fetchOGTags(ctx, u.String())
	if err != nil {
		return "", fmt.Errorf("%w: %v", ErrSpotifyUnresolved, err)
	}

	episodeTitle := strings.TrimSpace(tags["title"])
	// og:description reads "The Daily · Episode" on an episode page and
	// "Podcast · The New York Times · …" on a show page.
	showName := spotifyShowFromDescription(tags["description"])
	if showName == "" || episodeTitle == "" {
		return "", ErrSpotifyUnresolved
	}

	showID, err := s.searchPodcastShow(ctx, showName)
	if err != nil {
		return "", fmt.Errorf("%w: %v", ErrSpotifyUnresolved, err)
	}

	audio, err := s.findEpisodeByTitle(ctx, showID, episodeTitle)
	if err != nil {
		return "", fmt.Errorf("%w: %v", ErrSpotifyUnresolved, err)
	}
	s.log.Info("resolved a Spotify episode through its podcast feed",
		"show", showName, "episode", episodeTitle)
	return audio, nil
}

// spotifyShowFromDescription pulls the show name out of Spotify's og:description.
func spotifyShowFromDescription(desc string) string {
	parts := strings.Split(desc, "·")
	if len(parts) == 0 {
		return ""
	}
	first := strings.TrimSpace(parts[0])
	// A show page leads with the literal word "Podcast"; the publisher follows.
	if strings.EqualFold(first, "Podcast") && len(parts) > 1 {
		return strings.TrimSpace(parts[1])
	}
	return first
}

// fetchOGTags returns a page's Open Graph tags.
func (s *CaptureService) fetchOGTags(ctx context.Context, pageURL string) (map[string]string, error) {
	client := httpclient.SSRFSafeClient(15 * time.Second)
	req, err := http.NewRequestWithContext(ctx, "GET", pageURL, nil)
	if err != nil {
		return nil, err
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("page returned HTTP %d", resp.StatusCode)
	}
	body, err := readCapped(resp.Body, maxPageBytes)
	if err != nil {
		return nil, err
	}

	tags := map[string]string{}
	for _, m := range ogTagRe.FindAllStringSubmatch(string(body), -1) {
		if _, seen := tags[m[1]]; !seen {
			tags[m[1]] = html.UnescapeString(m[2])
		}
	}
	if len(tags) == 0 {
		return nil, fmt.Errorf("no Open Graph tags on the page")
	}
	return tags, nil
}

// resolveAppleAudio resolves an Apple Podcasts link via the public iTunes
// lookup API.
//
// An Apple link carries the show in its path (/id<showID>) and, for an episode,
// the episode in a query parameter (?i=<episodeID>). The lookup API has no
// endpoint that takes an episode id — asking for one returns zero results — so
// an episode is found by listing the show's episodes and matching trackId.
//
// A show link names no episode, so it falls back to the feed's newest episode,
// which is what "save this podcast" means with nothing more specific. An
// episode link must never silently fall back to that: the user would get
// different audio than the one they saved.
func (s *CaptureService) resolveAppleAudio(ctx context.Context, u *url.URL) (string, error) {
	m := applePodcastIDRe.FindStringSubmatch(u.Path)
	if len(m) != 2 {
		return "", fmt.Errorf("could not find a podcast id in the Apple link")
	}
	showID := m[1]

	if e := appleEpisodeIDRe.FindStringSubmatch(u.String()); len(e) == 2 {
		audio, err := s.lookupAppleEpisode(ctx, showID, e[1])
		if err != nil {
			return "", fmt.Errorf("could not resolve that Apple episode: %w", err)
		}
		return audio, nil
	}

	feedURL, err := s.lookupAppleFeed(ctx, showID)
	if err != nil {
		return "", err
	}
	return s.firstEnclosureFromFeed(ctx, feedURL)
}

type itunesResult struct {
	WrapperType    string `json:"wrapperType"`
	TrackID        int64  `json:"trackId"`
	CollectionID   int64  `json:"collectionId"`
	CollectionName string `json:"collectionName"`
	TrackName      string `json:"trackName"`
	FeedURL        string `json:"feedUrl"`
	EpisodeURL     string `json:"episodeUrl"`
	ArtworkURL600  string `json:"artworkUrl600"`
}

type itunesResponse struct {
	Results []itunesResult `json:"results"`
}

func (s *CaptureService) itunesLookup(ctx context.Context, query string) (*itunesResponse, error) {
	return s.itunesCall(ctx, "https://itunes.apple.com/lookup?"+query)
}

func (s *CaptureService) itunesSearch(ctx context.Context, term string) (*itunesResponse, error) {
	return s.itunesCall(ctx, "https://itunes.apple.com/search?"+url.Values{
		"term":   {term},
		"entity": {"podcast"},
		"limit":  {"10"},
	}.Encode())
}

func (s *CaptureService) itunesCall(ctx context.Context, fullURL string) (*itunesResponse, error) {
	client := httpclient.SSRFSafeClient(15 * time.Second)
	req, err := http.NewRequestWithContext(ctx, "GET", fullURL, nil)
	if err != nil {
		return nil, err
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("itunes returned HTTP %d", resp.StatusCode)
	}

	body, err := readCapped(resp.Body, maxPageBytes)
	if err != nil {
		return nil, err
	}

	var out itunesResponse
	if err := json.Unmarshal(body, &out); err != nil {
		return nil, fmt.Errorf("itunes returned unreadable JSON: %w", err)
	}
	return &out, nil
}

// listShowEpisodes returns a show's recent episodes that have audio.
func (s *CaptureService) listShowEpisodes(ctx context.Context, showID string) ([]itunesResult, error) {
	out, err := s.itunesLookup(ctx, "id="+url.QueryEscape(showID)+"&entity=podcastEpisode&limit="+strconv.Itoa(appleEpisodeListLimit))
	if err != nil {
		return nil, err
	}
	eps := make([]itunesResult, 0, len(out.Results))
	for _, r := range out.Results {
		if r.WrapperType == "podcastEpisode" && r.EpisodeURL != "" {
			eps = append(eps, r)
		}
	}
	return eps, nil
}

// lookupAppleEpisode finds one episode's audio by listing the show's episodes
// and matching the episode id. The API exposes no direct episode lookup.
func (s *CaptureService) lookupAppleEpisode(ctx context.Context, showID, episodeID string) (string, error) {
	eps, err := s.listShowEpisodes(ctx, showID)
	if err != nil {
		return "", err
	}
	for _, r := range eps {
		if strconv.FormatInt(r.TrackID, 10) == episodeID {
			return r.EpisodeURL, nil
		}
	}
	return "", fmt.Errorf("episode %s is not among the show's %d most recent episodes", episodeID, appleEpisodeListLimit)
}

// findEpisodeByTitle matches an episode by name, for links that carry no
// directory id of their own (Spotify).
func (s *CaptureService) findEpisodeByTitle(ctx context.Context, showID, title string) (string, error) {
	eps, err := s.listShowEpisodes(ctx, showID)
	if err != nil {
		return "", err
	}
	want := normaliseTitle(title)
	for _, r := range eps {
		if normaliseTitle(r.TrackName) == want {
			return r.EpisodeURL, nil
		}
	}
	return "", fmt.Errorf("no episode named %q among the show's %d most recent", title, len(eps))
}

// searchPodcastShow finds a show in the public podcast directory by name.
func (s *CaptureService) searchPodcastShow(ctx context.Context, name string) (string, error) {
	out, err := s.itunesSearch(ctx, name)
	if err != nil {
		return "", err
	}
	want := normaliseTitle(name)
	// Prefer an exact name match; the directory ranks loosely and a near-miss
	// would resolve to a different show's audio entirely.
	for _, r := range out.Results {
		if normaliseTitle(r.CollectionName) == want && r.CollectionID != 0 {
			return strconv.FormatInt(r.CollectionID, 10), nil
		}
	}
	return "", fmt.Errorf("no podcast named %q in the directory", name)
}

// normaliseTitle makes titles comparable across directories: case, punctuation
// and spacing differ between Spotify and the podcast directory for the same
// episode.
func normaliseTitle(s string) string {
	return strings.TrimSpace(nonAlnumRe.ReplaceAllString(strings.ToLower(s), " "))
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
