package httpclient

import (
	"net/http"
	"os"
	"testing"
	"time"
)

// Live check against a real podcast CDN chain. Skipped without egress.
func TestSSRFSafeClientFollowsPodcastRedirectChain(t *testing.T) {
	if os.Getenv("LIVE_NET") == "" {
		t.Skip("set LIVE_NET=1 to exercise the network")
	}
	const ep = "https://dts.podtrac.com/redirect.mp3/pdst.fm/e/pfx.vpixl.com/6qj4J/pscrb.fm/rss/p/nyt.simplecastaudio.com/03d8b493-87fc-4bd1-931f-8a8e9b945d8a/episodes/7159e166-3e05-4f54-b763-b49a6f2629c6/audio/128/default.mp3?aid=rss_feed"

	client := SSRFSafeClient(60 * time.Second)
	req, _ := http.NewRequest("GET", ep, nil)
	req.Header.Set("Range", "bytes=0-1024")

	resp, err := client.Do(req)
	if err != nil {
		t.Fatalf("real podcast chain was rejected: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 400 {
		t.Fatalf("HTTP %d", resp.StatusCode)
	}
	t.Logf("followed the chain to HTTP %d", resp.StatusCode)
}
