package application

import (
	"context"
	"io"
	"log/slog"
	"testing"

	"company-brain/api/internal/application/docattr"
	"company-brain/api/internal/connector/domain"
	"company-brain/api/internal/shared/types"
	"github.com/google/uuid"
)

type attrSink struct{ got []docattr.Attribution }

func (s *attrSink) IngestItem(ctx context.Context, _ string, _ domain.SourceItem) (domain.ItemOutcome, error) {
	s.got = append(s.got, docattr.From(ctx))
	return domain.ItemCreated, nil
}

func (s *attrSink) ReconcileListing(context.Context, string, string, string, []string) (int, error) {
	return 0, nil
}

// Synced items belong to whoever connected the source — never to the user
// whose request happened to trigger the sync — and are typed "connector".
func TestIngestResult_AttributesItemsToTheConnectionCreator(t *testing.T) {
	creator := uuid.NewString()
	trigger := uuid.New()
	// A request identity is present (a "Sync now" click by someone else).
	ctx := types.ToContext(context.Background(), &types.RequestContext{Identity: &types.Identity{UserID: trigger}})
	res := &domain.SyncResult{Documents: []*domain.CanonicalDocument{{ExternalID: "a", Title: "A", Content: "body"}}}

	for _, c := range []struct {
		name string
		by   *string
		want string
	}{
		{"known creator", &creator, creator},
		{"unknown creator", nil, ""},
	} {
		sink := &attrSink{}
		e := NewSyncEngine(NewConnectorRegistry(), nil, nil, slog.New(slog.NewTextHandler(io.Discard, nil)))
		e.SetContentSink(sink)
		e.ingestResult(ctx, &domain.Connector{ID: "c1", OrgID: uuid.NewString(), ProviderName: "github", CreatedBy: c.by}, res)
		if len(sink.got) != 1 {
			t.Fatalf("%s: %d ingestions, want 1", c.name, len(sink.got))
		}
		a := sink.got[0]
		if a.CreatedBy != c.want {
			t.Errorf("%s: created_by = %q, want %q (never the triggering user %s)", c.name, a.CreatedBy, c.want, trigger)
		}
		if a.SourceType != docattr.SourceConnector || a.Visibility != docattr.VisibilityWorkspace {
			t.Errorf("%s: source_type=%q visibility=%q", c.name, a.SourceType, a.Visibility)
		}
	}
}
