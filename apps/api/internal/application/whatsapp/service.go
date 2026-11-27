// Package whatsapp implements PE Phase G: capturing content sent to the
// user's linked WhatsApp number — links through the universal URL capture
// pipeline, voice notes through the existing transcription provider, plain
// text as a note. A phone number must be verified (RequestLink + the user
// texting the resulting code back) before any message from it is trusted,
// so an inbound message can't be spoofed into another org's brain.
package whatsapp

import (
	"company-brain/api/internal/application/docattr"
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	"math/big"
	"os"
	"regexp"
	"strings"
	"time"

	aiProviders "company-brain/api/internal/ai/providers"
	"company-brain/api/internal/application/services"
	"company-brain/api/internal/infrastructure/database/postgres"
	"github.com/google/uuid"
)

// linkCodeTTL bounds how long a requested code can be texted in — long
// enough to switch to the phone's WhatsApp app, short enough that a code
// glimpsed later can't still be used to hijack the link.
const linkCodeTTL = 15 * time.Minute

var urlPattern = regexp.MustCompile(`https?://\S+`)

// textIngestor re-ingests text as a searchable document, mirroring the
// meetings package's use of the same ConnectorContentSink method.
type textIngestor interface {
	IngestTextWithID(ctx context.Context, orgID, provider, filename, content string) (docID string, err error)
}

// docTagger sets a document's tags — used to mark WhatsApp captures.
type docTagger interface {
	UpdateTags(ctx context.Context, id string, orgID string, tags []string) error
}

type Service struct {
	pg          *postgres.Client
	captureSvc  *services.CaptureService
	ingestor    textIngestor
	tagger      docTagger
	transcriber aiProviders.Transcriber
	waClient    *Client
}

func NewService(pg *postgres.Client, captureSvc *services.CaptureService, ingestor textIngestor, tagger docTagger) *Service {
	return &Service{pg: pg, captureSvc: captureSvc, ingestor: ingestor, tagger: tagger}
}

// SetTranscriber wires voice-note transcription (optional).
func (s *Service) SetTranscriber(t aiProviders.Transcriber) { s.transcriber = t }

// SetClient wires the Graph API client used to download media and send the
// link-confirmation reply (optional — without it, inbound audio is dropped
// and a successful link gets no reply, but text/link capture still works).
func (s *Service) SetClient(c *Client) { s.waClient = c }

// RequestLink issues (or refreshes) the short code a user must text to the
// bot number to prove they own phoneNumber before any message from it is
// trusted. Re-requesting resets verification — the number must be re-proven
// each time a new code is issued.
func (s *Service) RequestLink(ctx context.Context, orgID, userID uuid.UUID, phoneNumber string) (code string, expiresAt time.Time, err error) {
	phoneNumber = NormalizePhone(phoneNumber)
	if phoneNumber == "" {
		return "", time.Time{}, errors.New("a phone number is required")
	}
	code = generateCode()
	expiresAt = time.Now().Add(linkCodeTTL)
	_, err = s.pg.Pool.Exec(ctx, `
		INSERT INTO whatsapp_links (org_id, user_id, phone_number, link_code, link_code_expires_at, verified_at)
		VALUES ($1, $2, $3, $4, $5, NULL)
		ON CONFLICT (phone_number) DO UPDATE SET
			org_id = EXCLUDED.org_id,
			user_id = EXCLUDED.user_id,
			link_code = EXCLUDED.link_code,
			link_code_expires_at = EXCLUDED.link_code_expires_at,
			verified_at = NULL`,
		orgID, userID, phoneNumber, code, expiresAt)
	if err != nil {
		return "", time.Time{}, fmt.Errorf("could not create link request: %w", err)
	}
	return code, expiresAt, nil
}

// LinkStatus reports whether orgID currently has a verified WhatsApp number.
func (s *Service) LinkStatus(ctx context.Context, orgID uuid.UUID) (phoneNumber string, verified bool, err error) {
	err = s.pg.Pool.QueryRow(ctx, `
		SELECT phone_number, verified_at IS NOT NULL
		FROM whatsapp_links WHERE org_id = $1
		ORDER BY created_at DESC LIMIT 1`, orgID).Scan(&phoneNumber, &verified)
	if err != nil {
		return "", false, nil
	}
	return phoneNumber, verified, nil
}

// verifyLinkCode marks phoneNumber verified if text is exactly its
// outstanding, unexpired code. Matching consumes the code — repeating an
// old message can't re-verify.
func (s *Service) verifyLinkCode(ctx context.Context, phoneNumber, text string) (bool, error) {
	code := strings.TrimSpace(text)
	if code == "" {
		return false, nil
	}
	ct, err := s.pg.Pool.Exec(ctx, `
		UPDATE whatsapp_links
		SET verified_at = CURRENT_TIMESTAMP
		WHERE phone_number = $1 AND link_code = $2
		  AND link_code_expires_at > CURRENT_TIMESTAMP
		  AND verified_at IS NULL`,
		phoneNumber, code)
	if err != nil {
		return false, err
	}
	return ct.RowsAffected() > 0, nil
}

// resolveOrg returns the org a verified phone number is linked to, and the
// user who linked it (the owner of everything sent from that number).
func (s *Service) resolveOrg(ctx context.Context, phoneNumber string) (uuid.UUID, uuid.UUID, bool) {
	var orgID, userID uuid.UUID
	err := s.pg.Pool.QueryRow(ctx, `
		SELECT org_id, user_id FROM whatsapp_links
		WHERE phone_number = $1 AND verified_at IS NOT NULL`, phoneNumber).Scan(&orgID, &userID)
	if err != nil {
		return uuid.Nil, uuid.Nil, false
	}
	return orgID, userID, true
}

// InboundMessage is one message from the WhatsApp webhook, already unwrapped
// from Meta's nested entry/changes/value envelope (webhook.go's job).
type InboundMessage struct {
	From    string // sender's phone number
	Type    string // "text" | "audio"
	Text    string
	MediaID string // present when Type == "audio"
}

// HandleInbound is the entry point for every inbound message. An unlinked
// number is checked for exactly one thing — does this message match its
// outstanding link code — and nothing else is trusted from it; a linked
// number's messages route into capture.
func (s *Service) HandleInbound(ctx context.Context, msg InboundMessage) {
	phoneNumber := NormalizePhone(msg.From)

	if orgID, userID, linked := s.resolveOrg(ctx, phoneNumber); linked {
		s.ingest(docattr.WithCreator(ctx, userID.String()), orgID, msg)
		return
	}

	if msg.Type == "text" {
		if matched, err := s.verifyLinkCode(ctx, phoneNumber, msg.Text); err == nil && matched && s.waClient != nil {
			_ = s.waClient.SendText(ctx, phoneNumber,
				"You're linked! Anything you send here from now on gets saved to your Brainers Labs library.")
		}
	}
}

func (s *Service) ingest(ctx context.Context, orgID uuid.UUID, msg InboundMessage) {
	switch msg.Type {
	case "text":
		if link := urlPattern.FindString(msg.Text); link != "" {
			if s.captureSvc != nil {
				_, _, _ = s.captureSvc.QueueCapture(ctx, orgID.String(), link, "standard", []string{"whatsapp"})
			}
			return
		}
		s.ingestNote(ctx, orgID, msg.Text)
	case "audio":
		s.ingestAudio(ctx, orgID, msg.MediaID)
	}
}

func (s *Service) ingestNote(ctx context.Context, orgID uuid.UUID, text string) {
	text = strings.TrimSpace(text)
	if text == "" || s.ingestor == nil {
		return
	}
	filename := fmt.Sprintf("whatsapp-%d.md", time.Now().UnixNano())
	docID, err := s.ingestor.IngestTextWithID(ctx, orgID.String(), "whatsapp", filename, text)
	if err == nil && docID != "" && s.tagger != nil {
		_ = s.tagger.UpdateTags(ctx, docID, orgID.String(), []string{"whatsapp"})
	}
}

func (s *Service) ingestAudio(ctx context.Context, orgID uuid.UUID, mediaID string) {
	if s.waClient == nil || s.transcriber == nil || mediaID == "" {
		return
	}
	mediaURL, err := s.waClient.MediaURL(ctx, mediaID)
	if err != nil {
		return
	}
	body, err := s.waClient.DownloadMedia(ctx, mediaURL)
	if err != nil {
		return
	}
	defer body.Close()

	tmp, err := os.CreateTemp("", "whatsapp-audio-*.ogg")
	if err != nil {
		return
	}
	defer os.Remove(tmp.Name())
	if _, err := io.Copy(tmp, body); err != nil {
		tmp.Close() // #nosec G104 -- best-effort cleanup; the primary error is returned
		return
	}
	tmp.Close() // #nosec G104 -- best-effort cleanup; the primary error is returned

	resp, err := s.transcriber.Transcribe(ctx, aiProviders.TranscribeRequest{FilePath: tmp.Name()})
	if err != nil || strings.TrimSpace(resp.Text) == "" {
		return
	}
	s.ingestNote(docattr.WithSourceType(ctx, docattr.SourceVoice), orgID, resp.Text)
}

// NormalizePhone strips everything but digits, so "+1 (555) 123-4567" and
// "15551234567" from a webhook payload compare equal.
func NormalizePhone(p string) string {
	var b strings.Builder
	for _, r := range p {
		if r >= '0' && r <= '9' {
			b.WriteRune(r)
		}
	}
	return b.String()
}

func generateCode() string {
	const digits = "0123456789"
	b := make([]byte, 6)
	for i := range b {
		n, _ := rand.Int(rand.Reader, big.NewInt(int64(len(digits))))
		b[i] = digits[n.Int64()]
	}
	return string(b)
}
