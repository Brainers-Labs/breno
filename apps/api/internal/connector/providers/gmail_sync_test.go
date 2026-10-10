package providers

import (
	"context"
	"encoding/base64"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"company-brain/api/internal/connector/domain"
)

// redirect sends every request to srv (standing in for Gmail via Nango).
type redirect struct{ to *url.URL }

func (r redirect) RoundTrip(req *http.Request) (*http.Response, error) {
	out := req.Clone(req.Context())
	out.URL.Scheme, out.URL.Host = r.to.Scheme, r.to.Host
	return http.DefaultTransport.RoundTrip(out)
}

func TestGmailSyncsChosenMail(t *testing.T) {
	var queries []string
	b64 := func(s string) string { return base64.URLEncoding.EncodeToString([]byte(s)) }
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/gmail/v1/users/me/messages":
			queries = append(queries, r.URL.Query().Get("q"))
			w.Write([]byte(`{"messages":[{"id":"m1"},{"id":"m2"}]}`))
		case r.URL.Path == "/gmail/v1/users/me/messages/m1":
			w.Write([]byte(`{"id":"m1","threadId":"t1","internalDate":"1790000000000","payload":{"mimeType":"multipart/alternative",
				"headers":[{"name":"Subject","value":"Pricing decision"},{"name":"From","value":"Maya <maya@acme.com>"},{"name":"To","value":"team@acme.com"}],
				"parts":[{"mimeType":"text/plain","body":{"data":"` + b64("We move to policy B on July 1.") + `"}},{"mimeType":"text/html","body":{"data":"` + b64("<p>ignored</p>") + `"}}]}}`))
		case r.URL.Path == "/gmail/v1/users/me/messages/m2":
			w.Write([]byte(`{"id":"m2","threadId":"t2","internalDate":"1790000500000","payload":{"mimeType":"text/html",
				"headers":[{"name":"Subject","value":"Launch"}],"body":{"data":"` + b64("<html><style>p{}</style><p>Launch is &amp; stays Friday</p></html>") + `"}}}`))
		default:
			w.WriteHeader(404)
		}
	}))
	defer srv.Close()
	u, _ := url.Parse(srv.URL)

	p := NewGmailProvider()
	if _, err := p.SyncMessages(context.Background(), &domain.SyncCheckpoint{}); err == nil {
		t.Fatal("without a Nango connection Gmail can't sync")
	}
	_ = p.UseProxy(&http.Client{Transport: redirect{u}}, nil)
	if _, err := p.SyncMessages(context.Background(), &domain.SyncCheckpoint{}); err == nil || !strings.Contains(err.Error(), "search filter") {
		t.Fatalf("a filter is required: %v", err)
	}
	_ = p.Initialize(context.Background(), &domain.ConnectorConfiguration{Config: map[string]interface{}{"query": "label:team"}})
	res, err := p.SyncMessages(context.Background(), &domain.SyncCheckpoint{})
	if err != nil {
		t.Fatal(err)
	}
	if queries[0] != "label:team newer_than:30d" || len(res.Documents) != 2 || res.NewCheckpoint != "1790000500" {
		t.Fatalf("query %q docs %d checkpoint %q", queries[0], len(res.Documents), res.NewCheckpoint)
	}
	// Provenance: link to the thread, sender, sent time.
	if d := res.Documents[0]; d.ExternalID != "gmail-m1" || d.SourceURL != "https://mail.google.com/mail/u/0/#all/t1" ||
		d.Author != "Maya <maya@acme.com>" || d.UpdatedAt.Unix() != 1790000000 {
		t.Fatalf("provenance %+v", d)
	}
	// Deletions: every message the filter matches is listed (all time).
	if queries[1] != "label:team" || !res.ListingComplete || strings.Join(res.ListedIDs, ",") != "gmail-m1,gmail-m2" {
		t.Fatalf("listing query %q complete=%v ids=%v", queries[1], res.ListingComplete, res.ListedIDs)
	}
	d := res.Documents[0]
	if d.Title != "Pricing decision" || !strings.Contains(d.Content, "From: Maya <maya@acme.com>") || !strings.Contains(d.Content, "policy B on July 1") || strings.Contains(d.Content, "ignored") {
		t.Fatalf("doc %+v", d)
	}
	if c := res.Documents[1].Content; !strings.Contains(c, "Launch is & stays Friday") || strings.Contains(c, "<p>") || strings.Contains(c, "p{}") {
		t.Fatalf("html body %q", c)
	}
	// Incremental: only mail after the checkpoint.
	if _, err := p.SyncMessages(context.Background(), &domain.SyncCheckpoint{CheckpointValue: res.NewCheckpoint}); err != nil {
		t.Fatal(err)
	}
	if queries[2] != "label:team after:1790000500" {
		t.Fatalf("incremental query %q", queries[2])
	}
}
