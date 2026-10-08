package providers

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"sort"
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
		case r.URL.Path == "/drive/v3/files" && strings.Contains(r.URL.Query().Get("fields"), "nextPageToken"):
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
	if !res.ListingComplete || sortedIDs(res.ListedIDs) != "gdrive-f1,gdrive-f2,gdrive-f3" {
		t.Fatalf("listing complete=%v ids=%v", res.ListingComplete, res.ListedIDs)
	}
	// A failed listing never claims completeness (nothing gets trashed).
	listingFails = true
	res, err = p.SyncDocuments(context.Background(), &domain.SyncCheckpoint{})
	if err != nil || res.ListingComplete || len(res.ListedIDs) != 0 {
		t.Fatalf("failed listing: err=%v complete=%v", err, res.ListingComplete)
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
