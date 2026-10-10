package integration

import (
	"context"
	"os"
	"testing"

	"company-brain/api/internal/application/whatsapp"
	"company-brain/api/internal/infrastructure/database/postgres"
	"github.com/google/uuid"
)

// fakeWhatsAppIngestor records what it was asked to ingest, standing in for
// ConnectorContentSink — this test exercises whatsapp.Service's own routing
// and account-linking logic, not the shared ingestion pipeline (which has
// its own tests).
type fakeWhatsAppIngestor struct {
	filename string
	content  string
	docID    string
}

func (f *fakeWhatsAppIngestor) IngestTextWithID(_ context.Context, _, _, filename, content string) (string, error) {
	f.filename = filename
	f.content = content
	return f.docID, nil
}

type fakeWhatsAppTagger struct {
	docID string
	orgID string
	tags  []string
}

func (f *fakeWhatsAppTagger) UpdateTags(_ context.Context, id string, orgID string, tags []string) error {
	f.docID, f.orgID, f.tags = id, orgID, tags
	return nil
}

// TestWhatsApp_LinkAndCapture exercises PE Phase G's account-linking and
// message-routing logic against a live DB: a requested code only verifies
// the number that received it, an unlinked number's off-topic text does
// nothing, and once linked a plain-text message is ingested and tagged.
// This does not require live Meta credentials — that gap (webhook signature
// verification, Graph API calls) is covered separately by unit tests in the
// whatsapp and interfaces/http packages, disclosed as unverified live in the
// commit message.
func TestWhatsApp_LinkAndCapture(t *testing.T) {
	if os.Getenv("TEST_PG_DSN") == "" {
		t.Skip("TEST_PG_DSN not set; skipping integration test")
	}
	pool := testPool(t)
	client := &postgres.Client{Pool: pool}
	ctx := context.Background()

	orgID := uuid.New()
	userID := uuid.New()
	t.Cleanup(func() {
		_, _ = pool.Exec(ctx, `DELETE FROM whatsapp_links WHERE org_id = $1`, orgID)
		_, _ = pool.Exec(ctx, `DELETE FROM organizations WHERE id = $1`, orgID)
	})
	mustExec(t, context.Background(), pool, `INSERT INTO organizations (id, name) VALUES ($1,'WA Org')`, orgID)

	ingestor := &fakeWhatsAppIngestor{docID: "doc-123"}
	tagger := &fakeWhatsAppTagger{}
	svc := whatsapp.NewService(client, nil, ingestor, tagger)

	code, _, err := svc.RequestLink(ctx, orgID, userID, "+1 555 000 1111")
	if err != nil {
		t.Fatalf("RequestLink: %v", err)
	}

	// A different, unrelated number sending arbitrary text does nothing —
	// no link exists for it, and it isn't the outstanding code either.
	svc.HandleInbound(ctx, whatsapp.InboundMessage{From: "19998887777", Type: "text", Text: "hello there"})
	if _, verified, _ := svc.LinkStatus(ctx, orgID); verified {
		t.Fatal("an unrelated number's message must not verify the link")
	}

	// The right number, wrong text: still not verified.
	svc.HandleInbound(ctx, whatsapp.InboundMessage{From: "15550001111", Type: "text", Text: "not the code"})
	if _, verified, _ := svc.LinkStatus(ctx, orgID); verified {
		t.Fatal("the wrong code text must not verify the link")
	}

	// The right number texting back the exact code verifies it.
	svc.HandleInbound(ctx, whatsapp.InboundMessage{From: "15550001111", Type: "text", Text: code})
	phoneNumber, verified, err := svc.LinkStatus(ctx, orgID)
	if err != nil || !verified {
		t.Fatalf("expected the link to verify, got verified=%v err=%v", verified, err)
	}
	if phoneNumber != "15550001111" {
		t.Fatalf("unexpected linked number: %q", phoneNumber)
	}

	// Now that it's linked, a plain-text message (no URL) is ingested as a
	// note and tagged `whatsapp`.
	svc.HandleInbound(ctx, whatsapp.InboundMessage{From: "15550001111", Type: "text", Text: "remember to call the vet tomorrow"})
	if ingestor.content != "remember to call the vet tomorrow" {
		t.Fatalf("expected the note text to be ingested, got %q", ingestor.content)
	}
	if tagger.docID != "doc-123" || len(tagger.tags) != 1 || tagger.tags[0] != "whatsapp" {
		t.Fatalf("expected the new document tagged [whatsapp], got id=%q tags=%v", tagger.docID, tagger.tags)
	}
}
