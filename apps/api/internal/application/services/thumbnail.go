package services

import (
	"context"
	"fmt"
	"net/url"
	"strings"
)

// Thumbnails come from whatever the source already publishes, and are stored as
// remote URLs rather than copied bytes: these are public images served from the
// source's own CDN, so a reference costs no storage and raises no question about
// redistributing someone else's artwork.

// youTubeThumbnail returns the still for a video id. YouTube serves these at a
// stable path, so no API call is needed.
func youTubeThumbnail(videoID string) string {
	if videoID == "" {
		return ""
	}
	return fmt.Sprintf("https://i.ytimg.com/vi/%s/hqdefault.jpg", videoID)
}

// wikipediaThumbnail asks the Wikipedia API for a page's lead image.
func (s *CaptureService) wikipediaThumbnail(ctx context.Context, u *url.URL) string {
	parts := strings.Split(strings.Trim(u.Path, "/"), "/")
	if len(parts) == 0 {
		return ""
	}
	title := parts[len(parts)-1]

	apiURL := fmt.Sprintf(
		"https://en.wikipedia.org/w/api.php?action=query&prop=pageimages&piprop=thumbnail&pithumbsize=600&titles=%s&format=json&redirects=1",
		url.QueryEscape(title))

	var data struct {
		Query struct {
			Pages map[string]struct {
				Thumbnail struct {
					Source string `json:"source"`
				} `json:"thumbnail"`
			} `json:"pages"`
		} `json:"query"`
	}
	if err := s.getJSON(ctx, apiURL, &data); err != nil {
		return ""
	}
	for _, p := range data.Query.Pages {
		if p.Thumbnail.Source != "" {
			return p.Thumbnail.Source
		}
	}
	return ""
}

// podcastArtwork finds a show's artwork in the podcast directory. Episode audio
// carries no image of its own, so the show's cover stands in — which is what
// podcast players display too.
func (s *CaptureService) podcastArtwork(ctx context.Context, u *url.URL) string {
	host := strings.ToLower(u.Hostname())

	// An Apple link names its show in the path.
	if strings.Contains(host, "podcasts.apple.com") {
		if m := applePodcastIDRe.FindStringSubmatch(u.Path); len(m) == 2 {
			if out, err := s.itunesLookup(ctx, "id="+url.QueryEscape(m[1])+"&entity=podcast"); err == nil {
				for _, r := range out.Results {
					if r.ArtworkURL600 != "" {
						return r.ArtworkURL600
					}
				}
			}
		}
		return ""
	}

	// A Spotify page carries its own artwork in og:image.
	if strings.Contains(host, "open.spotify.com") {
		if tags, err := s.fetchOGTags(ctx, u.String()); err == nil {
			return tags["image"]
		}
	}
	return ""
}

// thumbnailFor picks the best image for a captured URL, by mode. It never fails
// a capture: a card without an image is worse-looking, not broken.
func (s *CaptureService) thumbnailFor(ctx context.Context, mode string, u *url.URL, targetURL string, ogImage string) string {
	switch mode {
	case "youtube":
		return youTubeThumbnail(s.extractYouTubeID(targetURL))
	case "wikipedia":
		return s.wikipediaThumbnail(ctx, u)
	case "podcast":
		return s.podcastArtwork(ctx, u)
	default:
		// Articles: readability already parsed the page, so og:image is free.
		return ogImage
	}
}
