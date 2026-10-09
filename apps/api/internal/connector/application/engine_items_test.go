package application

import (
	"context"
	"io"
	"log/slog"
	"sort"
	"strings"
	"testing"
	"time"

	"company-brain/api/internal/connector/domain"
)

type itemSink struct {
	items      []domain.SourceItem
	reconciled [][]string
	objTypes   []string
}

func (s *itemSink) IngestItem(_ context.Context, _ string, it domain.SourceItem) (domain.ItemOutcome, error) {
	s.items = append(s.items, it)
	return domain.ItemCreated, nil
}

func (s *itemSink) ReconcileListing(_ context.Context, _, _, objectType string, seen []string) (int, error) {
	c := append([]string(nil), seen...)
	sort.Strings(c)
	s.reconciled = append(s.reconciled, c)
	s.objTypes = append(s.objTypes, objectType)
	return 0, nil
}

func newItemEngine(s ContentSink) *SyncEngine {
	e := NewSyncEngine(NewConnectorRegistry(), nil, nil, slog.New(slog.NewTextHandler(io.Discard, nil)))
	e.SetContentSink(s)
	return e
}

// Every synced item reaches the knowledge layer with its connection,
// provider, object type, external id, link, author and source times.
func TestIngestResult_CarriesProvenance(t *testing.T) {
	sink := &itemSink{}
	e := newItemEngine(sink)
	conn := &domain.Connector{ID: "conn-1", OrgID: "org", ProviderName: "google_drive"}
	created, updated := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC), time.Date(2026, 2, 1, 0, 0, 0, 0, time.UTC)
	e.ingestResult(context.Background(), conn, &domain.SyncResult{ObjectType: "documents",
		Documents: []*domain.CanonicalDocument{{ExternalID: "gdrive-1", Title: "Plan", Content: "body", SourceURL: "https://d/1",
			Author: "Maya", CreatedAt: created, UpdatedAt: updated}}})
	e.ingestResult(context.Background(), conn, &domain.SyncResult{ObjectType: "issues",
		Issues: []*domain.CanonicalIssue{{ExternalID: "jira-ENG-1", Title: "Bug", Description: "d", ReporterID: "acc", ReporterName: "Ana",
			SourceURL: "https://acme.atlassian.net/browse/ENG-1", UpdatedAt: updated}}})
	e.ingestResult(context.Background(), conn, &domain.SyncResult{ObjectType: "messages",
		Messages: []*domain.CanonicalMessage{
			{ExternalID: "m1", ChannelID: "C1", AuthorName: "Maya", Content: "hi", Timestamp: created, Metadata: map[string]string{"channel_name": "eng"}},
			{ExternalID: "m2", ChannelID: "C1", AuthorName: "Ben", Content: "yo", Timestamp: updated, Metadata: map[string]string{"channel_name": "eng", "permalink": "https://acme.slack.com/archives/C1/p2"}},
		}})
	if len(sink.items) != 4 {
		t.Fatalf("items %d", len(sink.items))
	}
	d, is, m1, m2 := sink.items[0], sink.items[1], sink.items[2], sink.items[3]
	if d.ConnectionID != "conn-1" || d.Provider != "google_drive" || d.ObjectType != "documents" || d.ExternalID != "gdrive-1" ||
		d.Title != "Plan" || d.SourceURL != "https://d/1" || d.Author != "Maya" || !d.SourceCreatedAt.Equal(created) ||
		!d.SourceUpdatedAt.Equal(updated) || !strings.Contains(d.Content, "body") {
		t.Fatalf("document item %+v", d)
	}
	if is.ObjectType != "issues" || is.Author != "Ana" || is.SourceURL != "https://acme.atlassian.net/browse/ENG-1" {
		t.Fatalf("issue item %+v", is)
	}
	// Each message is its own item, keyed by its own id, carrying the context
	// a bare chat line would lose.
	if m1.ObjectType != "messages" || m1.ExternalID != "m1" || m1.Author != "Maya" || m1.Title != "eng — Maya" ||
		!m1.SourceCreatedAt.Equal(created) || !m1.SourceUpdatedAt.Equal(created) ||
		!strings.Contains(m1.Content, "hi") || !strings.Contains(m1.Content, "Channel: eng") {
		t.Fatalf("message item %+v", m1)
	}
	if m2.ExternalID != "m2" || m2.Author != "Ben" || m2.SourceURL != "https://acme.slack.com/archives/C1/p2" ||
		!m2.SourceUpdatedAt.Equal(updated) {
		t.Fatalf("message item %+v", m2)
	}
	if len(sink.reconciled) != 0 {
		t.Fatal("no listing was complete: nothing may be reconciled")
	}
}

// The identity of a message item is the message, not the batch it arrived
// in. Under the per-channel digest this failed: the digest was keyed by its
// newest message, so the second sync below would have created a second
// document and left the first — with m1's text still in it — behind.
func TestIngestResult_MessageIdentityDoesNotMoveWithTheBatch(t *testing.T) {
	sink := &itemSink{}
	e := newItemEngine(sink)
	conn := &domain.Connector{ID: "conn-1", OrgID: "org", ProviderName: "slack"}
	at := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	msg := func(id, text string) *domain.CanonicalMessage {
		return &domain.CanonicalMessage{ExternalID: id, ChannelID: "C1", AuthorName: "Maya", Content: text,
			Timestamp: at, Metadata: map[string]string{"channel_name": "eng"}}
	}

	e.ingestResult(context.Background(), conn, &domain.SyncResult{ObjectType: "messages",
		Messages: []*domain.CanonicalMessage{msg("slack-C1-1", "first"), msg("slack-C1-2", "second")}})
	e.ingestResult(context.Background(), conn, &domain.SyncResult{ObjectType: "messages",
		Messages: []*domain.CanonicalMessage{msg("slack-C1-1", "first, edited"), msg("slack-C1-3", "third")}})

	ids := map[string]string{}
	for _, it := range sink.items {
		ids[it.ExternalID] = it.Content
	}
	if len(ids) != 3 {
		t.Fatalf("distinct items %v; a message that did not change must keep its identity", ids)
	}
	if !strings.Contains(ids["slack-C1-1"], "first, edited") {
		t.Fatalf("the edit did not land on the message's own item: %q", ids["slack-C1-1"])
	}
}

// A reply is not a new topic: it is an item of its own — so its own deletion
// can be mapped — that names the message it answers.
func TestIngestResult_ThreadReplyNamesItsParent(t *testing.T) {
	sink := &itemSink{}
	e := newItemEngine(sink)
	conn := &domain.Connector{ID: "conn-1", OrgID: "org", ProviderName: "slack"}
	parent := "1759000000.000100"
	at := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)

	e.ingestResult(context.Background(), conn, &domain.SyncResult{ObjectType: "messages",
		Messages: []*domain.CanonicalMessage{{ExternalID: "slack-C1-ts2", ChannelID: "C1", AuthorName: "Maya",
			Content: "agreed", ThreadID: &parent, Timestamp: at, Metadata: map[string]string{"channel_name": "eng"}}}})

	if len(sink.items) != 1 {
		t.Fatalf("items %d", len(sink.items))
	}
	it := sink.items[0]
	if it.ExternalID != "slack-C1-ts2" {
		t.Fatalf("a reply keeps its own id: %+v", it)
	}
	if it.Title != "eng thread reply — Maya" || !strings.Contains(it.Content, "In reply to message: "+parent) {
		t.Fatalf("the reply does not name its parent: %+v", it)
	}
}

// An edit carries its own source time, so provenance says when the text last
// changed rather than implying it always read that way.
func TestIngestResult_EditUsesTheEditTime(t *testing.T) {
	sink := &itemSink{}
	e := newItemEngine(sink)
	conn := &domain.Connector{ID: "conn-1", OrgID: "org", ProviderName: "slack"}
	posted := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	edited := time.Date(2026, 3, 4, 5, 6, 7, 0, time.UTC)

	e.ingestResult(context.Background(), conn, &domain.SyncResult{ObjectType: "messages",
		Messages: []*domain.CanonicalMessage{{ExternalID: "slack-C1-1", ChannelID: "C1", Content: "fixed",
			Timestamp: posted, EditedAt: edited}}})

	it := sink.items[0]
	if !it.SourceCreatedAt.Equal(posted) || !it.SourceUpdatedAt.Equal(edited) {
		t.Fatalf("created %v updated %v, want %v / %v", it.SourceCreatedAt, it.SourceUpdatedAt, posted, edited)
	}
}

// Deleting one message trashes exactly that message's item — the external id
// the tombstone carries is the same one the live item was created under.
func TestIngestResult_MessageDeletionMapsToOneItem(t *testing.T) {
	sink := &itemSink{}
	e := newItemEngine(sink)
	conn := &domain.Connector{ID: "conn-1", OrgID: "org", ProviderName: "slack"}

	e.ingestResult(context.Background(), conn, &domain.SyncResult{ObjectType: "messages",
		Deleted: []string{"slack-C1-ts2"}})

	if len(sink.items) != 1 {
		t.Fatalf("items %d", len(sink.items))
	}
	if it := sink.items[0]; !it.Deleted || it.ExternalID != "slack-C1-ts2" || it.ObjectType != "messages" {
		t.Fatalf("tombstone %+v", it)
	}
}

// Tombstones are applied; a COMPLETE listing reconciles against every live
// id (listed + returned, minus tombstones); a partial one never does.
func TestIngestResult_DeletionsAndListingGuard(t *testing.T) {
	sink := &itemSink{}
	e := newItemEngine(sink)
	conn := &domain.Connector{ID: "conn-1", OrgID: "org", ProviderName: "notion"}

	e.ingestResult(context.Background(), conn, &domain.SyncResult{ObjectType: "documents",
		Documents: []*domain.CanonicalDocument{{ExternalID: "n-1", Title: "A", Content: "a"}},
		Deleted:   []string{"n-9"},
		ListedIDs: []string{"n-2", "n-3"}, // ListingComplete false: a partial listing
	})
	if len(sink.reconciled) != 0 {
		t.Fatal("a partial listing must never reconcile (it would trash live items)")
	}
	var tomb *domain.SourceItem
	for i := range sink.items {
		if sink.items[i].Deleted {
			tomb = &sink.items[i]
		}
	}
	if tomb == nil || tomb.ExternalID != "n-9" || tomb.ConnectionID != "conn-1" || tomb.ObjectType != "documents" {
		t.Fatalf("tombstone %+v", tomb)
	}

	e.ingestResult(context.Background(), conn, &domain.SyncResult{ObjectType: "documents",
		Documents:       []*domain.CanonicalDocument{{ExternalID: "n-1", Title: "A", Content: "a"}},
		Deleted:         []string{"n-3"},
		ListingComplete: true, ListedIDs: []string{"n-2", "n-3"},
	})
	if len(sink.reconciled) != 1 || strings.Join(sink.reconciled[0], ",") != "n-1,n-2" || sink.objTypes[0] != "documents" {
		t.Fatalf("reconciled %v %v", sink.reconciled, sink.objTypes)
	}
}
