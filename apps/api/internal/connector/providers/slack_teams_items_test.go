package providers

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"testing"

	"company-brain/api/internal/connector/domain"
)

// slackHistoryAPI serves conversations.list/auth.test plus a scripted
// conversations.history, recording the query each history call was made with.
func slackHistoryAPI(t *testing.T, history http.HandlerFunc, calls *[]string) *http.Client {
	t.Helper()
	return fakeAPI(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/conversations.list":
			w.Write([]byte(`{"ok":true,"channels":[{"id":"C1","name":"eng","is_member":true}]}`))
		case "/api/auth.test":
			w.Write([]byte(`{"ok":true,"url":"https://acme.slack.com/"}`))
		case "/api/users.info":
			w.Write([]byte(`{"ok":true,"user":{"name":"maya","profile":{"display_name":"Maya"}}}`))
		case "/api/conversations.history":
			if calls != nil {
				*calls = append(*calls, r.URL.Query().Get("oldest")+"|"+r.URL.Query().Get("cursor"))
			}
			history(w, r)
		default:
			w.WriteHeader(404)
		}
	})
}

// One item per message, each keyed by its own ts — the id a deletion event
// names — with a thread reply carrying its parent and an edit carrying the
// edit time.
func TestSlack_HistoryIsOneItemPerMessage(t *testing.T) {
	var calls []string
	c := slackHistoryAPI(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("cursor") == "" {
			w.Write([]byte(`{"ok":true,"messages":[
				{"ts":"1790000000.000200","user":"U2","text":"the parent","thread_ts":"1790000000.000200"},
				{"ts":"1790000000.000100","user":"U1","text":"an older line"}
			],"response_metadata":{"next_cursor":"page2"}}`))
			return
		}
		w.Write([]byte(`{"ok":true,"messages":[
			{"ts":"1790000000.000150","user":"U1","text":"agreed","thread_ts":"1790000000.000200",
			 "edited":{"user":"U1","ts":"1790000500.000000"}}
		],"response_metadata":{"next_cursor":""}}`))
	}, &calls)

	p := NewSlackProvider()
	_ = p.UseProxy(c, nil)
	res, err := p.SyncMessages(context.Background(), &domain.SyncCheckpoint{})
	if err != nil {
		t.Fatal(err)
	}

	// The second page is only reachable through the cursor, so a provider
	// that ignores next_cursor loses it.
	if len(calls) != 2 || calls[0] != "|" || calls[1] != "|page2" {
		t.Fatalf("history calls %v; the cursor must be followed", calls)
	}
	if len(res.Messages) != 3 {
		t.Fatalf("messages %d, want 3", len(res.Messages))
	}
	byID := map[string]*domain.CanonicalMessage{}
	for _, m := range res.Messages {
		byID[m.ExternalID] = m
	}
	reply, ok := byID["slack-C1-1790000000.000150"]
	if !ok {
		t.Fatalf("a reply must be its own item, keyed by its own ts: %v", byID)
	}
	if reply.ThreadID == nil || *reply.ThreadID != "1790000000.000200" {
		t.Fatalf("the reply does not name its parent: %+v", reply)
	}
	if reply.EditedAt.Unix() != 1790000500 {
		t.Fatalf("the edit time was dropped: %+v", reply)
	}
	// The newest message is the checkpoint, whichever page it arrived on.
	if res.NewCheckpoint != "1790000000.000200" || res.HasMore {
		t.Fatalf("checkpoint %q hasMore %v", res.NewCheckpoint, res.HasMore)
	}
}

// A window with more history than one sync may read must not advance the
// checkpoint: a ts cursor can only mean "everything up to here was read", and
// moving it would step over the pages that were never fetched.
func TestSlack_UnreadTailKeepsTheCheckpoint(t *testing.T) {
	c := slackHistoryAPI(t, func(w http.ResponseWriter, r *http.Request) {
		// Always another page: the channel is far behind.
		w.Write([]byte(`{"ok":true,"messages":[{"ts":"1790000000.000100","user":"U1","text":"x"}],
			"response_metadata":{"next_cursor":"more"}}`))
	}, nil)

	p := NewSlackProvider()
	_ = p.UseProxy(c, nil)
	res, err := p.SyncMessages(context.Background(), &domain.SyncCheckpoint{CheckpointValue: "1780000000.000000"})
	if err != nil {
		t.Fatal(err)
	}
	if res.NewCheckpoint != "1780000000.000000" {
		t.Fatalf("checkpoint advanced to %q over unread pages", res.NewCheckpoint)
	}
	if !res.HasMore {
		t.Fatal("a truncated read must report that there is more")
	}
	if len(res.Messages) != maxSlackPages {
		t.Fatalf("messages %d, want one page per allowed call (%d)", len(res.Messages), maxSlackPages)
	}
}

// A workspace with more channels than one page must not silently sync only
// the first page of them.
func TestSlack_ChannelListingFollowsTheCursor(t *testing.T) {
	c := fakeAPI(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/conversations.list":
			if r.URL.Query().Get("cursor") == "" {
				w.Write([]byte(`{"ok":true,"channels":[{"id":"C1","name":"eng","is_member":true}],
					"response_metadata":{"next_cursor":"page2"}}`))
				return
			}
			w.Write([]byte(`{"ok":true,"channels":[{"id":"C2","name":"design","is_member":true}]}`))
		case "/api/auth.test":
			w.Write([]byte(`{"ok":true,"url":"https://acme.slack.com/"}`))
		case "/api/conversations.history":
			w.Write([]byte(`{"ok":true,"messages":[{"ts":"1790000000.000100","user":"U1","text":"hi"}]}`))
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
	if len(res.Messages) != 2 {
		t.Fatalf("messages %d, want one from each channel", len(res.Messages))
	}
}

// Teams reports a deletion in its delta feed as the message itself with
// deletedDateTime set — and never mentions it again. Dropping that silently
// leaves the deleted text in knowledge forever.
func TestTeams_DeletedMessageBecomesATombstone(t *testing.T) {
	c := fakeAPI(t, func(w http.ResponseWriter, r *http.Request) {
		if !strings.Contains(r.URL.Path, "/messages/delta") {
			w.WriteHeader(404)
			return
		}
		fmt.Fprint(w, `{"value":[
			{"id":"m1","from":{"user":{"id":"u1","displayName":"Maya"}},"body":{"content":"<p>hello</p>"},
			 "lastModifiedDateTime":"2026-06-01T09:00:00Z"},
			{"id":"m2","deletedDateTime":"2026-06-02T09:00:00Z"}
		],"@odata.deltaLink":"https://graph.microsoft.com/v1.0/delta?token=y"}`)
	})

	p := NewTeamsProvider()
	p.graph, p.teamID, p.channelID = &msGraphClient{token: "t", client: c}, "T1", "C1"
	res, err := p.SyncMessages(context.Background(), &domain.SyncCheckpoint{})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Messages) != 1 || res.Messages[0].ExternalID != "teams-m1" {
		t.Fatalf("messages %+v", res.Messages)
	}
	if strings.Join(res.Deleted, ",") != "teams-m2" {
		t.Fatalf("a deleted message must leave a tombstone under the id it was created with: %v", res.Deleted)
	}
}
