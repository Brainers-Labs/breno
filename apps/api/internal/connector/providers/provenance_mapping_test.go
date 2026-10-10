package providers

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"testing"
	"time"

	"company-brain/api/internal/connector/domain"
)

// Every provider maps its source's provenance (link, author, timestamps)
// onto the canonical items and reports deletions only where the source
// really says so (tombstones) or the listing was complete. Each test runs
// the provider against an httptest stand-in for its API.

func fakeAPI(t *testing.T, h http.HandlerFunc) *http.Client {
	t.Helper()
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	u, _ := url.Parse(srv.URL)
	return &http.Client{Transport: redirect{u}}
}

func mustTime(s string) time.Time {
	t, err := time.Parse(time.RFC3339, s)
	if err != nil {
		panic(err)
	}
	return t
}

func sortedIDs(ids []string) string {
	c := append([]string(nil), ids...)
	sort.Strings(c)
	return strings.Join(c, ",")
}

func TestProvenance_GoogleDrive(t *testing.T) {
	listingFails := false
	c := fakeAPI(t, func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/drive/v3/changes/startPageToken":
			w.Write([]byte(`{"startPageToken":"start-1"}`))
		case r.URL.Path == "/drive/v3/files" && strings.Contains(r.URL.Query().Get("fields"), "files(id)"):
			// The first-sync safety net: every live id, for delete reconciliation.
			if listingFails {
				w.WriteHeader(500)
				return
			}
			if r.URL.Query().Get("pageToken") == "" {
				w.Write([]byte(`{"nextPageToken":"p2","files":[{"id":"f1"},{"id":"f2"}]}`))
				return
			}
			w.Write([]byte(`{"files":[{"id":"f3"}]}`))
		case r.URL.Path == "/drive/v3/files":
			// The first-sync content walk: page-token paginated, no time filter.
			if !strings.Contains(r.URL.Query().Get("q"), "trashed = false") {
				t.Errorf("query %q", r.URL.Query().Get("q"))
			}
			w.Write([]byte(`{"files":[{"id":"f1","name":"Pricing","mimeType":"application/vnd.google-apps.document",
				"createdTime":"2026-01-02T03:04:05Z","modifiedTime":"2026-02-03T04:05:06Z","webViewLink":"https://docs.google.com/document/d/f1",
				"owners":[{"emailAddress":"maya@acme.com","displayName":"Maya"}]}]}`))
		case r.URL.Path == "/drive/v3/files/f1/export":
			w.Write([]byte("Policy B from July."))
		default:
			w.WriteHeader(404)
		}
	})
	p := NewGoogleDriveProvider()
	_ = p.UseProxy(c, nil)
	res, err := p.SyncDocuments(context.Background(), &domain.SyncCheckpoint{})
	if err != nil {
		t.Fatal(err)
	}
	d := res.Documents[0]
	if d.ExternalID != "gdrive-f1" || d.SourceURL != "https://docs.google.com/document/d/f1" || d.Author != "Maya" ||
		!d.CreatedAt.Equal(mustTime("2026-01-02T03:04:05Z")) || !d.UpdatedAt.Equal(mustTime("2026-02-03T04:05:06Z")) {
		t.Fatalf("doc %+v", d)
	}
	// The first sync ends by handing over to the changes feed.
	if res.HasMore || res.NewCheckpoint != "gp:start-1" {
		t.Fatalf("first sync checkpoint %q more=%v", res.NewCheckpoint, res.HasMore)
	}
	if !res.ListingComplete || sortedIDs(res.ListedIDs) != "gdrive-f1,gdrive-f2,gdrive-f3" {
		t.Fatalf("listing complete=%v ids=%v", res.ListingComplete, res.ListedIDs)
	}
	// A legacy timestamp checkpoint degrades to a fresh backfill, not an error
	// and not a time comparison.
	res, err = p.SyncDocuments(context.Background(), &domain.SyncCheckpoint{CheckpointValue: "2026-02-03T04:05:06Z"})
	if err != nil || res.NewCheckpoint != "gp:start-1" || len(res.Documents) != 1 {
		t.Fatalf("legacy checkpoint: err=%v checkpoint=%q docs=%d", err, res.NewCheckpoint, len(res.Documents))
	}
	// A failed listing never claims completeness (nothing gets trashed).
	listingFails = true
	res, err = p.SyncDocuments(context.Background(), &domain.SyncCheckpoint{})
	if err != nil || res.ListingComplete || len(res.ListedIDs) != 0 {
		t.Fatalf("failed listing: err=%v complete=%v", err, res.ListingComplete)
	}
}

// The old timestamp checkpoint lost every file whose modifiedTime fell in the
// checkpoint's second. The changes feed's page token is the total order, so two
// files sharing a modifiedTime survive a page boundary, a removal arrives as a
// tombstone, and the checkpoint advances to the token the feed ended on.
func TestProvenance_GoogleDriveChanges(t *testing.T) {
	var pages []string
	c := fakeAPI(t, func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/drive/v3/changes":
			pages = append(pages, r.URL.Query().Get("pageToken"))
			if r.URL.Query().Get("includeRemoved") != "true" {
				t.Errorf("includeRemoved %q", r.URL.Query().Get("includeRemoved"))
			}
			if r.URL.Query().Get("pageToken") == "start-1" {
				w.Write([]byte(`{"nextPageToken":"page-2","changes":[
					{"fileId":"f1","file":{"id":"f1","name":"A","mimeType":"application/vnd.google-apps.document",
					 "createdTime":"2026-01-01T00:00:00Z","modifiedTime":"2026-05-01T10:00:00Z","webViewLink":"https://docs.google.com/document/d/f1",
					 "owners":[{"emailAddress":"ana@acme.com","displayName":"Ana"}]}}
				]}`))
				return
			}
			w.Write([]byte(`{"newStartPageToken":"start-2","changes":[
				{"fileId":"f2","file":{"id":"f2","name":"B","mimeType":"application/vnd.google-apps.document",
				 "createdTime":"2026-01-01T00:00:00Z","modifiedTime":"2026-05-01T10:00:00Z","webViewLink":"https://docs.google.com/document/d/f2"}},
				{"fileId":"f0","removed":true}
			]}`))
		case r.URL.Path == "/drive/v3/files/f1/export":
			w.Write([]byte("Body A"))
		case r.URL.Path == "/drive/v3/files/f2/export":
			w.Write([]byte("Body B"))
		default:
			w.WriteHeader(404)
		}
	})
	p := NewGoogleDriveProvider()
	_ = p.UseProxy(c, nil)
	res, err := p.SyncDocuments(context.Background(), &domain.SyncCheckpoint{CheckpointValue: "gp:start-1"})
	if err != nil {
		t.Fatal(err)
	}
	// f1 and f2 share a modifiedTime and sit on different pages: both survive.
	if len(res.Documents) != 2 ||
		sortedIDs([]string{res.Documents[0].ExternalID, res.Documents[1].ExternalID}) != "gdrive-f1,gdrive-f2" {
		t.Fatalf("same-second files across a page boundary must both be returned: %+v", res.Documents)
	}
	if res.Documents[0].Author != "Ana" || !res.Documents[0].UpdatedAt.Equal(mustTime("2026-05-01T10:00:00Z")) {
		t.Fatalf("doc provenance %+v", res.Documents[0])
	}
	// A removal in the feed is a tombstone; a change feed is not a listing.
	if strings.Join(res.Deleted, ",") != "gdrive-f0" {
		t.Fatalf("removal must be a tombstone: %v", res.Deleted)
	}
	if res.ListingComplete {
		t.Fatalf("a change feed is not a complete listing")
	}
	// The checkpoint advances to the token the feed ended on.
	if res.NewCheckpoint != "gp:start-2" || res.HasMore {
		t.Fatalf("checkpoint %q more=%v", res.NewCheckpoint, res.HasMore)
	}
	if strings.Join(pages, ",") != "start-1,page-2" {
		t.Fatalf("pages %v", pages)
	}
}

// A first sync that spans more than one files.list page hands back a resumable
// cursor; the changes start token captured on the first page is carried through
// unchanged, and the walk ends by switching to the changes feed.
func TestProvenance_GoogleDriveBackfillResume(t *testing.T) {
	var listPages []string
	startTokenCalls := 0
	c := fakeAPI(t, func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/drive/v3/changes/startPageToken":
			startTokenCalls++
			w.Write([]byte(`{"startPageToken":"start-X"}`))
		case r.URL.Path == "/drive/v3/files" && strings.Contains(r.URL.Query().Get("fields"), "files(id)"):
			w.Write([]byte(`{"files":[{"id":"f1"}]}`))
		case r.URL.Path == "/drive/v3/files":
			listPages = append(listPages, r.URL.Query().Get("pageToken"))
			if r.URL.Query().Get("pageToken") == "" {
				w.Write([]byte(`{"nextPageToken":"fp2","files":[]}`))
				return
			}
			w.Write([]byte(`{"files":[{"id":"f1","name":"A","mimeType":"text/plain","webViewLink":"https://drive/a"}]}`))
		case r.URL.Path == "/drive/v3/files/f1":
			w.Write([]byte("hello"))
		default:
			w.WriteHeader(404)
		}
	})
	p := NewGoogleDriveProvider()
	_ = p.UseProxy(c, nil)
	first, err := p.SyncDocuments(context.Background(), &domain.SyncCheckpoint{})
	if err != nil {
		t.Fatal(err)
	}
	if !first.HasMore || !strings.HasPrefix(first.NewCheckpoint, "bk:") {
		t.Fatalf("the first page must leave a resumable cursor: %+v", first)
	}
	second, err := p.SyncDocuments(context.Background(), &domain.SyncCheckpoint{CheckpointValue: first.NewCheckpoint})
	if err != nil {
		t.Fatal(err)
	}
	if second.HasMore || second.NewCheckpoint != "gp:start-X" {
		t.Fatalf("the last page must finish and hand over to the changes feed: %+v", second)
	}
	if len(second.Documents) != 1 || second.Documents[0].Content != "hello" || !second.ListingComplete {
		t.Fatalf("resumed page %+v", second)
	}
	if strings.Join(listPages, ",") != ",fp2" {
		t.Fatalf("resumed at the wrong page: %v", listPages)
	}
	if startTokenCalls != 1 {
		t.Fatalf("the start token must be captured once, not re-minted: %d", startTokenCalls)
	}
}

func TestProvenance_Notion(t *testing.T) {
	c := fakeAPI(t, func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/v1/search":
			body, _ := io.ReadAll(r.Body)
			if !strings.Contains(string(body), "start_cursor") {
				w.Write([]byte(`{"results":[
					{"object":"page","id":"p1","url":"https://www.notion.so/p1","created_time":"2026-01-01T00:00:00Z","last_edited_time":"2026-03-01T00:00:00Z",
					 "last_edited_by":{"id":"u1"},"properties":{"Name":{"type":"title","title":[{"plain_text":"Roadmap"}]}}},
					{"object":"page","id":"p2","archived":true,"last_edited_time":"2026-02-01T00:00:00Z","properties":{}}
				],"has_more":true,"next_cursor":"c2"}`))
				return
			}
			w.Write([]byte(`{"results":[{"object":"page","id":"p3","last_edited_time":"2025-01-01T00:00:00Z","properties":{}}],"has_more":false}`))
		case r.URL.Path == "/v1/blocks/p1/children":
			w.Write([]byte(`{"results":[{"type":"paragraph","paragraph":{"rich_text":[{"plain_text":"Ship in Q3"}]}}]}`))
		case r.URL.Path == "/v1/users/u1":
			w.Write([]byte(`{"name":"Ben Ortiz"}`))
		default:
			w.WriteHeader(404)
		}
	})
	p := NewNotionProvider()
	_ = p.UseProxy(c, nil)
	res, err := p.SyncDocuments(context.Background(), &domain.SyncCheckpoint{CheckpointValue: "2026-02-15T00:00:00Z"})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Documents) != 1 {
		t.Fatalf("docs %d", len(res.Documents))
	}
	d := res.Documents[0]
	if d.ExternalID != "notion-p1" || d.SourceURL != "https://www.notion.so/p1" || d.Author != "Ben Ortiz" ||
		!d.UpdatedAt.Equal(mustTime("2026-03-01T00:00:00Z")) || !strings.Contains(d.Content, "Ship in Q3") {
		t.Fatalf("doc %+v", d)
	}
	// Archived = deleted; older pages are listed (ids only) to the end.
	if strings.Join(res.Deleted, ",") != "notion-p2" || !res.ListingComplete || sortedIDs(res.ListedIDs) != "notion-p1,notion-p3" {
		t.Fatalf("deleted=%v complete=%v listed=%v", res.Deleted, res.ListingComplete, res.ListedIDs)
	}
}

func TestProvenance_GitHub(t *testing.T) {
	readmeGone := false
	c := fakeAPI(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/repos/acme/core":
			w.Write([]byte(`{"full_name":"acme/core","html_url":"https://github.com/acme/core","pushed_at":"` + time.Now().UTC().Format(time.RFC3339Nano) + `"}`))
		case "/repos/acme/core/readme":
			if readmeGone {
				w.WriteHeader(404)
				w.Write([]byte(`{"message":"Not Found"}`))
				return
			}
			w.Write([]byte("# Core"))
		case "/repos/acme/core/commits":
			w.Write([]byte(`[]`))
		case "/repos/acme/core/issues":
			if r.URL.Query().Get("page") != "" { // the deletion listing
				w.Write([]byte(`[{"number":7},{"number":8,"pull_request":{}}]`))
				return
			}
			w.Write([]byte(`[{"number":7,"title":"Checkout fails","body":"Steps","state":"closed","html_url":"https://github.com/acme/core/issues/7",
				"created_at":"2026-01-01T00:00:00Z","updated_at":"2026-01-05T00:00:00Z","user":{"login":"ben"}}]`))
		default:
			w.WriteHeader(404)
		}
	})
	p := NewGitHubProvider()
	_ = p.Initialize(context.Background(), &domain.ConnectorConfiguration{Config: map[string]interface{}{"repository": "acme/core"}})
	_ = p.UseProxy(c, nil)
	res, err := p.SyncIssues(context.Background(), &domain.SyncCheckpoint{})
	if err != nil {
		t.Fatal(err)
	}
	is := res.Issues[0]
	if is.ExternalID != "github-issue-acme-core-7" || is.SourceURL != "https://github.com/acme/core/issues/7" || is.ReporterName != "ben" ||
		!is.UpdatedAt.Equal(mustTime("2026-01-05T00:00:00Z")) || is.Status != "closed" {
		t.Fatalf("issue %+v", is)
	}
	// Closed is not deleted: the closed issue is listed (PRs are not).
	if !res.ListingComplete || strings.Join(res.ListedIDs, ",") != "github-issue-acme-core-7" || len(res.Deleted) != 0 {
		t.Fatalf("complete=%v listed=%v deleted=%v", res.ListingComplete, res.ListedIDs, res.Deleted)
	}
	docs, err := p.SyncDocuments(context.Background(), &domain.SyncCheckpoint{})
	if err != nil || docs.Documents[0].SourceURL != "https://github.com/acme/core" || len(docs.Deleted) != 0 {
		t.Fatalf("readme %+v %v", docs, err)
	}
	readmeGone = true
	docs, err = p.SyncDocuments(context.Background(), &domain.SyncCheckpoint{CheckpointValue: "old"})
	if err != nil || strings.Join(docs.Deleted, ",") != "github-readme-acme-core" {
		t.Fatalf("removed README must be a tombstone: %+v %v", docs, err)
	}
}

func TestProvenance_Slack(t *testing.T) {
	c := fakeAPI(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/conversations.list":
			w.Write([]byte(`{"ok":true,"channels":[{"id":"C1","name":"eng","is_member":true}]}`))
		case "/api/auth.test":
			w.Write([]byte(`{"ok":true,"url":"https://acme.slack.com/"}`))
		case "/api/conversations.history":
			w.Write([]byte(`{"ok":true,"messages":[{"ts":"1790000000.000100","user":"U1","text":"We ship Friday"}]}`))
		case "/api/users.info":
			w.Write([]byte(`{"ok":true,"user":{"name":"maya","profile":{"display_name":"Maya"}}}`))
		default:
			w.WriteHeader(404)
		}
	})
	p := NewSlackProvider()
	_ = p.UseProxy(c, nil)
	res, err := p.SyncMessages(context.Background(), &domain.SyncCheckpoint{})
	if err != nil {
		t.Fatal(err)
	}
	m := res.Messages[0]
	if m.AuthorName != "Maya" || m.Metadata["permalink"] != "https://acme.slack.com/archives/C1/p1790000000000100" || m.Timestamp.Unix() != 1790000000 {
		t.Fatalf("message %+v", m)
	}
	// Slack's history API never reports deletions: no tombstones, no
	// listing (deletions need the Events API).
	if len(res.Deleted) != 0 || res.ListingComplete {
		t.Fatalf("slack must not claim deletions: %+v", res)
	}
}

func TestProvenance_Jira(t *testing.T) {
	var jqls []string
	c := fakeAPI(t, func(w http.ResponseWriter, r *http.Request) {
		jqls = append(jqls, r.URL.Query().Get("jql"))
		switch r.URL.Path {
		case "/ex/jira/cloud-1/rest/api/3/serverInfo":
			w.Write([]byte(`{"baseUrl":"https://acme.atlassian.net"}`))
		case "/ex/jira/cloud-1/rest/api/3/search":
			if r.URL.Query().Get("fields") == "updated" { // deletion listing
				w.Write([]byte(`{"issues":[{"key":"ENG-1"},{"key":"ENG-2"}],"total":2}`))
				return
			}
			w.Write([]byte(`{"issues":[{"key":"ENG-1","self":"https://api.atlassian.com/ex/jira/cloud-1/rest/api/3/issue/10001","fields":{
				"summary":"Fix login","status":{"name":"Done"},"reporter":{"accountId":"acc-1","displayName":"Ana"},
				"created":"2026-01-01T00:00:00.000+0000","updated":"2026-01-03T00:00:00.000+0000"}}],"total":1}`))
		default:
			w.WriteHeader(404)
		}
	})
	p := NewJiraProvider()
	if err := p.UseProxy(c, map[string]string{"cloudId": "cloud-1"}); err != nil {
		t.Fatal(err)
	}
	res, err := p.SyncIssues(context.Background(), &domain.SyncCheckpoint{})
	if err != nil {
		t.Fatalf("sync: %v", err)
	}
	is := res.Issues[0]
	if is.SourceURL != "https://acme.atlassian.net/browse/ENG-1" || is.ReporterName != "Ana" || is.Status != "Done" {
		t.Fatalf("issue %+v", is)
	}
	if !res.ListingComplete || sortedIDs(res.ListedIDs) != "jira-ENG-1,jira-ENG-2" {
		t.Fatalf("listing %v %v", res.ListingComplete, res.ListedIDs)
	}
	// Incremental: JQL takes "yyyy/MM/dd HH:mm", not RFC3339.
	if res.NewCheckpoint != "2026-01-03T00:00:00Z" {
		t.Fatalf("checkpoint %q", res.NewCheckpoint)
	}
	jqls = nil
	if _, err := p.SyncIssues(context.Background(), &domain.SyncCheckpoint{CheckpointValue: res.NewCheckpoint}); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(strings.Join(jqls, "|"), `updated >= "2026/01/03 00:00"`) {
		t.Fatalf("incremental jql %q", jqls)
	}
}

func TestProvenance_Confluence(t *testing.T) {
	c := fakeAPI(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/wiki/api/v2/pages":
			if r.URL.Query().Get("status") == "current" { // deletion listing
				w.Write([]byte(`{"results":[{"id":"1"},{"id":"2"}],"_links":{}}`))
				return
			}
			w.Write([]byte(`{"results":[{"id":"1","title":"Onboarding","body":{"storage":{"value":"<p>Day one</p>"}},
				"version":{"number":3,"createdAt":"2026-04-01T00:00:00Z","authorId":"acc-9"},"createdAt":"2026-01-01T00:00:00Z",
				"_links":{"webui":"/spaces/ENG/pages/1/Onboarding"}}],"_links":{"base":"https://acme.atlassian.net/wiki"}}`))
		case "/wiki/rest/api/user":
			w.Write([]byte(`{"displayName":"Kofi"}`))
		default:
			w.WriteHeader(404)
		}
	})
	p := NewConfluenceProvider()
	p.client, p.baseURL, p.email, p.token = c, "https://acme.atlassian.net", "a@b.c", "t"
	res, err := p.SyncDocuments(context.Background(), &domain.SyncCheckpoint{})
	if err != nil {
		t.Fatal(err)
	}
	d := res.Documents[0]
	if d.SourceURL != "https://acme.atlassian.net/wiki/spaces/ENG/pages/1/Onboarding" || d.Author != "Kofi" ||
		!d.UpdatedAt.Equal(mustTime("2026-04-01T00:00:00Z")) {
		t.Fatalf("doc %+v", d)
	}
	if !res.ListingComplete || sortedIDs(res.ListedIDs) != "confluence-1,confluence-2" {
		t.Fatalf("listing %v %v", res.ListingComplete, res.ListedIDs)
	}
}

// A space with more pages than one batch enumerates hands its half-finished
// listing to the next batch instead of dropping it — a deleted page is only
// ever noticed by a listing that reaches the end.
func TestProvenance_ConfluenceListingResumesAcrossBatches(t *testing.T) {
	var srvURL string
	deltas := 0
	c := fakeAPI(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/wiki/api/v2/pages" {
			w.WriteHeader(404)
			return
		}
		if r.URL.Query().Get("status") == "current" { // deletion listing
			page, _ := strconv.Atoi(r.URL.Query().Get("cursor"))
			if page == maxConfluenceListPages { // one page more than one batch reads
				w.Write([]byte(`{"results":[{"id":"a81"},{"id":"a82"}],"_links":{}}`))
				return
			}
			fmt.Fprintf(w, `{"results":[{"id":"a%d"},{"id":"a%d"}],"_links":{"next":%q}}`,
				page*2+1, page*2+2, srvURL+"/wiki/api/v2/pages?limit=250&status=current&cursor="+strconv.Itoa(page+1))
			return
		}
		deltas++
		w.Write([]byte(`{"results":[{"id":"1","title":"Onboarding","body":{"storage":{"value":"<p>Day one</p>"}},
			"version":{"number":1,"createdAt":"2026-04-01T00:00:00Z"},"createdAt":"2026-01-01T00:00:00Z"}],
			"_links":{"base":"https://acme.atlassian.net/wiki"}}`))
	})
	srvURL = "https://acme.atlassian.net"

	p := NewConfluenceProvider()
	p.client, p.baseURL, p.email, p.token = c, srvURL, "a@b.c", "t"
	first, err := p.SyncDocuments(context.Background(), &domain.SyncCheckpoint{})
	if err != nil {
		t.Fatal(err)
	}
	if !first.HasMore || first.ListingComplete || len(first.ListedIDs) != 0 {
		t.Fatalf("a half-finished listing must never be offered for reconciliation: hasMore=%v complete=%v ids=%d",
			first.HasMore, first.ListingComplete, len(first.ListedIDs))
	}
	lc, ok := parseListCursor(first.NewCheckpoint)
	if !ok || len(lc.IDs) != maxConfluenceListPages*2 {
		t.Fatalf("a batch that stopped mid-listing must checkpoint where to resume: %q", first.NewCheckpoint)
	}

	second, err := p.SyncDocuments(context.Background(), &domain.SyncCheckpoint{CheckpointValue: first.NewCheckpoint})
	if err != nil {
		t.Fatal(err)
	}
	if !second.ListingComplete || second.HasMore || len(second.ListedIDs) != maxConfluenceListPages*2+2 {
		t.Fatalf("second batch: complete=%v hasMore=%v ids=%d", second.ListingComplete, second.HasMore, len(second.ListedIDs))
	}
	if second.NewCheckpoint != lc.Base {
		t.Fatalf("checkpoint %q, want the content checkpoint %q restored", second.NewCheckpoint, lc.Base)
	}
	if len(second.Documents) != 0 || deltas != 1 {
		t.Fatalf("a listing pass must not re-read content (delta calls %d, docs %d)", deltas, len(second.Documents))
	}
}

func TestProvenance_OneDriveAndSharePointDelta(t *testing.T) {
	var srvURL string
	c := fakeAPI(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v1.0/me/drive/root/delta", "/v1.0/sites/s1/drive/root/delta":
			w.Write([]byte(`{"value":[
				{"id":"a","name":"notes.md","file":{"mimeType":"text/markdown"},"webUrl":"https://contoso-my.sharepoint.com/notes.md",
				 "createdDateTime":"2026-01-01T00:00:00Z","lastModifiedDateTime":"2026-05-01T00:00:00Z",
				 "lastModifiedBy":{"user":{"displayName":"Lee"}},"@microsoft.graph.downloadUrl":"` + srvURL + `/dl/a"},
				{"id":"b","deleted":{"state":"deleted"}}
			],"@odata.deltaLink":"https://graph.microsoft.com/v1.0/delta?token=x"}`))
		case "/dl/a":
			w.Write([]byte("Release notes"))
		default:
			w.WriteHeader(404)
		}
	})
	srvURL = "https://download.example"
	od := NewOneDriveProvider()
	od.graph = &msGraphClient{token: "t", client: c}
	res, err := od.SyncDocuments(context.Background(), &domain.SyncCheckpoint{})
	if err != nil {
		t.Fatal(err)
	}
	d := res.Documents[0]
	if d.ExternalID != "onedrive-a" || d.Author != "Lee" || d.SourceURL != "https://contoso-my.sharepoint.com/notes.md" ||
		!d.UpdatedAt.Equal(mustTime("2026-05-01T00:00:00Z")) || !d.CreatedAt.Equal(mustTime("2026-01-01T00:00:00Z")) {
		t.Fatalf("doc %+v", d)
	}
	if strings.Join(res.Deleted, ",") != "onedrive-b" || res.ListingComplete {
		t.Fatalf("delta deletions %v (a delta feed is never a complete listing)", res.Deleted)
	}

	sp := NewSharePointProvider()
	sp.graph, sp.siteID = &msGraphClient{token: "t", client: c}, "s1"
	res, err = sp.SyncDocuments(context.Background(), &domain.SyncCheckpoint{})
	if err != nil || res.Documents[0].ExternalID != "sharepoint-a" || strings.Join(res.Deleted, ",") != "sharepoint-b" {
		t.Fatalf("sharepoint %+v %v", res, err)
	}
}

func TestProvenance_OutlookPerEmailAndRemoved(t *testing.T) {
	c := fakeAPI(t, func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"value":[
			{"id":"m1","subject":"Budget","from":{"emailAddress":{"address":"cfo@acme.com","name":"Rae"}},
			 "body":{"content":"<p>Approved</p>"},"receivedDateTime":"2026-06-01T09:00:00Z","webLink":"https://outlook.office365.com/owa/?ItemID=m1"},
			{"id":"m2","@removed":{"reason":"deleted"}}
		],"@odata.deltaLink":"https://graph.microsoft.com/v1.0/delta?token=y"}`))
	})
	p := NewOutlookProvider()
	p.graph = &msGraphClient{token: "t", client: c}
	res, err := p.SyncMessages(context.Background(), &domain.SyncCheckpoint{})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Documents) != 1 || len(res.Messages) != 0 {
		t.Fatalf("each email is its own item: %+v", res)
	}
	d := res.Documents[0]
	if d.ExternalID != "outlook-m1" || d.Title != "Budget" || d.Author != "Rae <cfo@acme.com>" ||
		d.SourceURL != "https://outlook.office365.com/owa/?ItemID=m1" || !strings.Contains(d.Content, "Approved") {
		t.Fatalf("doc %+v", d)
	}
	if strings.Join(res.Deleted, ",") != "outlook-m2" {
		t.Fatalf("removed %v", res.Deleted)
	}
}

func TestProvenance_DropboxCompleteListing(t *testing.T) {
	c := fakeAPI(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/2/files/list_folder":
			w.Write([]byte(`{"entries":[
				{".tag":"file","id":"id:1","name":"a.md","path_lower":"/a.md","server_modified":"2026-01-02T00:00:00Z"},
				{".tag":"folder","id":"id:f","name":"docs","path_lower":"/docs"}
			],"cursor":"c","has_more":true}`))
		case "/2/files/list_folder/continue":
			w.Write([]byte(`{"entries":[{".tag":"file","id":"id:2","name":"b.pdf","path_lower":"/b.pdf","server_modified":"2026-01-03T00:00:00Z"}],"has_more":false}`))
		case "/2/files/download":
			w.Write([]byte("Alpha"))
		default:
			w.WriteHeader(404)
		}
	})
	p := NewDropboxProvider()
	p.client, p.token = c, "t"
	res, err := p.SyncDocuments(context.Background(), &domain.SyncCheckpoint{})
	if err != nil {
		t.Fatal(err)
	}
	if res.Documents[0].SourceURL != "https://www.dropbox.com/home/a.md" || !res.ListingComplete ||
		sortedIDs(res.ListedIDs) != "dropbox-id:1,dropbox-id:2" {
		t.Fatalf("dropbox %+v", res)
	}
}

func TestProvenance_ZendeskDeletedTickets(t *testing.T) {
	c := fakeAPI(t, func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"tickets":[
			{"id":1,"subject":"Refund","description":"Please refund","status":"solved","requester_id":5,
			 "created_at":"2026-01-01T00:00:00Z","updated_at":"2026-01-02T00:00:00Z"},
			{"id":2,"status":"deleted"}
		],"end_of_stream":true}`))
	})
	p := NewZendeskProvider()
	p.client, p.subdomain, p.email, p.token = c, "acme", "a@b.c", "t"
	res, err := p.SyncIssues(context.Background(), &domain.SyncCheckpoint{})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Issues) != 1 || res.Issues[0].SourceURL != "https://acme.zendesk.com/agent/tickets/1" || res.Issues[0].Status != "solved" {
		t.Fatalf("issues %+v", res.Issues)
	}
	if strings.Join(res.Deleted, ",") != "zendesk-2" {
		t.Fatalf("solved is not deleted; deleted is: %v", res.Deleted)
	}
}

// A first sync whose delete-reconciliation listing is larger than one batch
// must carry the listing into the next batch. Abandoning it dropped every id
// gathered so far and silently disabled deletion propagation for exactly the
// largest drives; and a partial listing must never be read as complete, or
// the files past the cap would be tombstoned as if deleted.
func TestProvenance_GoogleDriveListingResumes(t *testing.T) {
	const listingPages = 26 // one more than maxDriveListPages
	c := fakeAPI(t, func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/drive/v3/changes/startPageToken":
			w.Write([]byte(`{"startPageToken":"start-1"}`))
		case r.URL.Path == "/drive/v3/files" && r.URL.Query().Get("fields") == "nextPageToken,files(id)":
			// The reconciliation listing, one page per token.
			tok := r.URL.Query().Get("pageToken")
			n := 1
			if tok != "" {
				n, _ = strconv.Atoi(strings.TrimPrefix(tok, "tok-"))
			}
			body := fmt.Sprintf(`{"files":[{"id":"f%d"}]`, n)
			if n < listingPages {
				body += fmt.Sprintf(`,"nextPageToken":"tok-%d"`, n+1)
			}
			w.Write([]byte(body + `}`))
		case r.URL.Path == "/drive/v3/files":
			// The content walk: one page, so the listing starts right after.
			w.Write([]byte(`{"files":[{"id":"f1","name":"A","mimeType":"text/plain","webViewLink":"https://drive/f1"}]}`))
		case r.URL.Path == "/drive/v3/files/f1":
			w.Write([]byte("hello"))
		default:
			w.WriteHeader(404)
		}
	})
	p := NewGoogleDriveProvider()
	_ = p.UseProxy(c, nil)

	first, err := p.SyncDocuments(context.Background(), &domain.SyncCheckpoint{})
	if err != nil {
		t.Fatal(err)
	}
	if !first.HasMore || !strings.HasPrefix(first.NewCheckpoint, "lc1:") {
		t.Fatalf("a listing over the batch cap must resume: %+v", first)
	}
	if first.ListingComplete || len(first.ListedIDs) != 0 || len(first.Deleted) != 0 {
		t.Fatalf("a partial listing must not be read as complete: %+v", first)
	}

	second, err := p.SyncDocuments(context.Background(), &domain.SyncCheckpoint{CheckpointValue: first.NewCheckpoint})
	if err != nil {
		t.Fatal(err)
	}
	if !second.ListingComplete || second.HasMore {
		t.Fatalf("the resumed batch must finish the listing: %+v", second)
	}
	// The resumed batch carries the union of every page — it resumed rather
	// than restarted, so the ids from before the cap are still there.
	if len(second.ListedIDs) != listingPages {
		t.Fatalf("listing ids = %d, want %d", len(second.ListedIDs), listingPages)
	}
	// Finishing restores the changes checkpoint the listing was started from.
	if second.NewCheckpoint != "gp:start-1" {
		t.Fatalf("the completed listing must restore the changes checkpoint: %q", second.NewCheckpoint)
	}
}

// A repository with more issues than one batch can enumerate must carry the
// issue listing into the next batch, resuming at the next page.
func TestProvenance_GitHubListingResumes(t *testing.T) {
	const pages = 31 // one more than maxGitHubIssueListPages
	var listed []int
	c := fakeAPI(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/repos/acme/core/issues":
			pq := r.URL.Query().Get("page")
			if pq == "" { // the content sync
				w.Write([]byte(`[]`))
				return
			}
			page, _ := strconv.Atoi(pq) // 1-based
			listed = append(listed, page)
			if page > pages {
				w.Write([]byte(`[]`))
				return
			}
			items := make([]string, 100)
			for i := range items {
				items[i] = fmt.Sprintf(`{"number":%d}`, (page-1)*100+i+1)
			}
			w.Write([]byte("[" + strings.Join(items, ",") + "]"))
		default:
			w.WriteHeader(404)
		}
	})
	p := NewGitHubProvider()
	_ = p.Initialize(context.Background(), &domain.ConnectorConfiguration{Config: map[string]interface{}{"repository": "acme/core"}})
	_ = p.UseProxy(c, nil)

	first, err := p.SyncIssues(context.Background(), &domain.SyncCheckpoint{})
	if err != nil {
		t.Fatal(err)
	}
	if !first.HasMore || !strings.HasPrefix(first.NewCheckpoint, "lc1:") || first.ListingComplete {
		t.Fatalf("an issue listing over the batch cap must resume: %+v", first)
	}
	if len(first.ListedIDs) != 0 || len(first.Deleted) != 0 {
		t.Fatalf("a partial listing must not be read as complete: %+v", first)
	}
	if len(listed) != maxGitHubIssueListPages || listed[0] != 1 {
		t.Fatalf("first batch listed pages %v", listed)
	}

	second, err := p.SyncIssues(context.Background(), &domain.SyncCheckpoint{CheckpointValue: first.NewCheckpoint})
	if err != nil {
		t.Fatal(err)
	}
	if !second.ListingComplete || second.HasMore || len(second.ListedIDs) != pages*100 {
		t.Fatalf("the resumed batch must finish with every id: complete=%v more=%v ids=%d",
			second.ListingComplete, second.HasMore, len(second.ListedIDs))
	}
	// The second batch continued at the page after the cap; it did not restart.
	if listed[len(listed)-1] != pages+1 {
		t.Fatalf("listing pages requested: %v", listed)
	}
}

// A mailbox with more filter matches than one batch can enumerate must carry
// the matching-id listing into the next batch.
func TestProvenance_GmailListingResumes(t *testing.T) {
	const pages = 21 // one more than gmailMaxListPages
	var listingTokens []string
	c := fakeAPI(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/gmail/v1/users/me/messages" {
			w.WriteHeader(404)
			return
		}
		if r.URL.Query().Get("maxResults") != "500" { // the content pass
			w.Write([]byte(`{"messages":[]}`))
			return
		}
		tok := r.URL.Query().Get("pageToken")
		listingTokens = append(listingTokens, tok)
		n := 1
		if tok != "" {
			n, _ = strconv.Atoi(strings.TrimPrefix(tok, "p"))
		}
		body := fmt.Sprintf(`{"messages":[{"id":"m%d"}]`, n)
		if n < pages {
			body += fmt.Sprintf(`,"nextPageToken":"p%d"`, n+1)
		}
		w.Write([]byte(body + `}`))
	})
	p := NewGmailProvider()
	_ = p.UseProxy(c, nil)
	_ = p.Initialize(context.Background(), &domain.ConnectorConfiguration{Config: map[string]interface{}{"query": "label:team"}})

	first, err := p.SyncMessages(context.Background(), &domain.SyncCheckpoint{})
	if err != nil {
		t.Fatal(err)
	}
	if !first.HasMore || !strings.HasPrefix(first.NewCheckpoint, "lc1:") || first.ListingComplete || len(first.ListedIDs) != 0 {
		t.Fatalf("a matching-id listing over the batch cap must resume, not claim completeness: %+v", first)
	}
	second, err := p.SyncMessages(context.Background(), &domain.SyncCheckpoint{CheckpointValue: first.NewCheckpoint})
	if err != nil {
		t.Fatal(err)
	}
	if !second.ListingComplete || second.HasMore || len(second.ListedIDs) != pages {
		t.Fatalf("the resumed batch must finish with every id: complete=%v more=%v ids=%d",
			second.ListingComplete, second.HasMore, len(second.ListedIDs))
	}
	// The second batch asked for the page after the cap, not page one.
	if listingTokens[len(listingTokens)-1] != fmt.Sprintf("p%d", pages) {
		t.Fatalf("listing tokens: %v", listingTokens)
	}
}

// A project with more issues than one batch can enumerate must carry the key
// listing into the next batch, resuming at the next offset.
func TestProvenance_JiraListingResumes(t *testing.T) {
	const pages = 51 // one more than maxJiraListPages
	var offsets []string
	c := fakeAPI(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/ex/jira/cloud-1/rest/api/3/serverInfo":
			w.Write([]byte(`{"baseUrl":"https://acme.atlassian.net"}`))
		case "/ex/jira/cloud-1/rest/api/3/search":
			if r.URL.Query().Get("fields") != "updated" { // the content search
				w.Write([]byte(`{"issues":[],"total":0}`))
				return
			}
			off := r.URL.Query().Get("startAt")
			offsets = append(offsets, off)
			start, _ := strconv.Atoi(off)
			total := pages * 100
			var items []string
			for i := start; i < start+100 && i < total; i++ {
				items = append(items, fmt.Sprintf(`{"key":"K%d"}`, i))
			}
			w.Write([]byte(fmt.Sprintf(`{"issues":[%s],"total":%d}`, strings.Join(items, ","), total)))
		default:
			w.WriteHeader(404)
		}
	})
	p := NewJiraProvider()
	if err := p.UseProxy(c, map[string]string{"cloudId": "cloud-1"}); err != nil {
		t.Fatal(err)
	}

	first, err := p.SyncIssues(context.Background(), &domain.SyncCheckpoint{})
	if err != nil {
		t.Fatal(err)
	}
	if !first.HasMore || !strings.HasPrefix(first.NewCheckpoint, "lc1:") || first.ListingComplete || len(first.ListedIDs) != 0 {
		t.Fatalf("a key listing over the batch cap must resume, not claim completeness: %+v", first)
	}
	if len(offsets) != maxJiraListPages || offsets[0] != "0" {
		t.Fatalf("first batch offsets %v", offsets)
	}
	second, err := p.SyncIssues(context.Background(), &domain.SyncCheckpoint{CheckpointValue: first.NewCheckpoint})
	if err != nil {
		t.Fatal(err)
	}
	if !second.ListingComplete || second.HasMore || len(second.ListedIDs) != pages*100 {
		t.Fatalf("the resumed batch must finish with every key: complete=%v more=%v ids=%d",
			second.ListingComplete, second.HasMore, len(second.ListedIDs))
	}
	// The second batch resumed at the offset after the cap.
	if offsets[len(offsets)-1] != strconv.Itoa(maxJiraListPages*100) {
		t.Fatalf("listing offsets requested: %v", offsets)
	}
}
