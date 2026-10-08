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
	if len(sink.items) != 3 {
		t.Fatalf("items %d", len(sink.items))
	}
	d, is, dg := sink.items[0], sink.items[1], sink.items[2]
	if d.ConnectionID != "conn-1" || d.Provider != "google_drive" || d.ObjectType != "documents" || d.ExternalID != "gdrive-1" ||
		d.Title != "Plan" || d.SourceURL != "https://d/1" || d.Author != "Maya" || !d.SourceCreatedAt.Equal(created) ||
		!d.SourceUpdatedAt.Equal(updated) || !strings.Contains(d.Content, "body") {
		t.Fatalf("document item %+v", d)
	}
	if is.ObjectType != "issues" || is.Author != "Ana" || is.SourceURL != "https://acme.atlassian.net/browse/ENG-1" {
		t.Fatalf("issue item %+v", is)
	}
	if dg.ObjectType != "messages" || dg.Author != "Maya, Ben" || dg.SourceURL != "https://acme.slack.com/archives/C1/p2" ||
		!dg.SourceCreatedAt.Equal(created) || !dg.SourceUpdatedAt.Equal(updated) {
		t.Fatalf("digest item %+v", dg)
	}
	if len(sink.reconciled) != 0 {
		t.Fatal("no listing was complete: nothing may be reconciled")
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
