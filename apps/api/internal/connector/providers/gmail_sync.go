package providers

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"html"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"company-brain/api/internal/connector/domain"
)

const gmailAPIBase = "https://gmail.googleapis.com/gmail/v1"

// Gmail sync reads only the mail a person chose with a search filter
// (config "query", e.g. "label:team-decisions"): an inbox is personal, and
// what syncs becomes workspace knowledge. It runs over a Nango connection
// (needs the gmail.readonly scope) and turns each email into a document.
const (
	gmailPageSize     = 50
	gmailMaxBody      = 20000
	gmailFirstSyncAge = "newer_than:30d"
)

func (p *GmailProvider) UseProxy(c *http.Client, _ map[string]string) error {
	p.client, p.token = c, proxyCredential
	return nil
}

func (p *GmailProvider) SyncMessages(ctx context.Context, cp *domain.SyncCheckpoint) (*domain.SyncResult, error) {
	if p.client == nil {
		return nil, NotImplementedError("gmail")
	}
	if lc, ok := parseListCursor(cp.CheckpointValue); ok {
		return p.continueListing(ctx, lc)
	}
	if strings.TrimSpace(p.query) == "" {
		return nil, fmt.Errorf(`gmail: set a search filter first (e.g. "label:team"), so only mail meant for the workspace syncs`)
	}
	// Checkpoint: the newest message time seen (Unix seconds). Gmail's
	// after: takes seconds; a message at exactly that second may repeat,
	// and ingestion dedups identical content.
	q := p.query
	if cp.CheckpointValue != "" {
		q += " after:" + cp.CheckpointValue
	} else {
		q += " " + gmailFirstSyncAge
	}
	var list struct {
		Messages []struct {
			ID string `json:"id"`
		} `json:"messages"`
	}
	listURL := gmailAPIBase + "/users/me/messages?" + url.Values{"q": {q}, "maxResults": {strconv.Itoa(gmailPageSize)}}.Encode()
	if err := p.getJSON(ctx, listURL, &list); err != nil {
		return nil, err
	}
	res := &domain.SyncResult{ObjectType: "messages", NewCheckpoint: cp.CheckpointValue}
	newest, _ := strconv.ParseInt(cp.CheckpointValue, 10, 64)
	for _, m := range list.Messages {
		var msg gmailMessage
		if err := p.getJSON(ctx, gmailAPIBase+"/users/me/messages/"+url.PathEscape(m.ID)+"?format=full", &msg); err != nil {
			return nil, err
		}
		doc := msg.document()
		res.Documents = append(res.Documents, doc)
		if sec := msg.InternalDate / 1000; sec > newest {
			newest = sec
		}
	}
	res.ItemsTotal = len(res.Documents)
	if newest > 0 {
		res.NewCheckpoint = strconv.FormatInt(newest, 10)
	}
	// Deleted mail (or mail that no longer matches the filter) silently
	// drops out of the search above, so list every message the filter
	// matches; a complete listing lets the knowledge layer trash the rest. A
	// mailbox with more matches than one batch can enumerate carries the
	// listing into the next batch instead of dropping every id it gathered.
	base := res.NewCheckpoint
	ids, next, err := p.listMatchingIDs(ctx, "", nil)
	if err != nil {
		// Never reconcile on a partial listing; make the gap visible.
		res.ListingTruncated = true
		return res, nil
	}
	if next == "" {
		res.ListingComplete, res.ListedIDs = true, ids
		return res, nil
	}
	res.HasMore = true
	res.NewCheckpoint = encodeListCursor(listCursor{Base: base, Next: next, IDs: ids})
	return res, nil
}

const (
	gmailListPageSize = 500
	gmailMaxListPages = 20
)

// continueListing resumes a message matching-id listing whose pages outran a
// single batch. Content is skipped while it runs; Base restores the content
// checkpoint when the listing finishes.
func (p *GmailProvider) continueListing(ctx context.Context, lc *listCursor) (*domain.SyncResult, error) {
	ids, next, err := p.listMatchingIDs(ctx, lc.Next, lc.IDs)
	if err != nil {
		return nil, fmt.Errorf("gmail: list messages: %w", err)
	}
	return listingBatch("messages", lc.Base, next, ids), nil
}

// listMatchingIDs appends up to gmailMaxListPages pages of message ids the
// filter matches (Trash and Spam excluded, as Gmail does by default) to ids,
// starting from the page token start ("" = first page). An empty next return
// means the listing is complete; otherwise it is the page token the next
// batch resumes from.
func (p *GmailProvider) listMatchingIDs(ctx context.Context, start string, ids []string) ([]string, string, error) {
	token := start
	for page := 0; page < gmailMaxListPages; page++ {
		params := url.Values{"q": {p.query}, "maxResults": {strconv.Itoa(gmailListPageSize)}}
		if token != "" {
			params.Set("pageToken", token)
		}
		var list struct {
			Messages []struct {
				ID string `json:"id"`
			} `json:"messages"`
			NextPageToken string `json:"nextPageToken"`
		}
		if err := p.getJSON(ctx, gmailAPIBase+"/users/me/messages?"+params.Encode(), &list); err != nil {
			return nil, "", err
		}
		for _, m := range list.Messages {
			ids = append(ids, "gmail-"+m.ID)
		}
		if list.NextPageToken == "" {
			return ids, "", nil
		}
		token = list.NextPageToken
	}
	return ids, token, nil
}

func (p *GmailProvider) getJSON(ctx context.Context, u string, out any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+p.token)
	req.Header.Set("Accept", "application/json")
	resp, err := p.client.Do(req)
	if err != nil {
		return fmt.Errorf("gmail: %w", err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	switch {
	case resp.StatusCode == http.StatusUnauthorized:
		return fmt.Errorf("gmail: %w", domain.ErrCredentialExpired)
	case resp.StatusCode == http.StatusForbidden:
		return fmt.Errorf("gmail: access denied — the connection needs the gmail.readonly scope (403): %w", domain.ErrPermanentFailure)
	case resp.StatusCode < 200 || resp.StatusCode > 299:
		return fmt.Errorf("gmail: %w", domain.NewHTTPError("API", resp, body))
	}
	return json.Unmarshal(body, out)
}

type gmailPart struct {
	MimeType string `json:"mimeType"`
	Body     struct {
		Data string `json:"data"`
	} `json:"body"`
	Parts []gmailPart `json:"parts"`
}

type gmailMessage struct {
	ID           string `json:"id"`
	ThreadID     string `json:"threadId"`
	Snippet      string `json:"snippet"`
	InternalDate int64  `json:"internalDate,string"`
	Payload      struct {
		gmailPart
		Headers []struct {
			Name  string `json:"name"`
			Value string `json:"value"`
		} `json:"headers"`
	} `json:"payload"`
}

func (m *gmailMessage) header(name string) string {
	for _, h := range m.Payload.Headers {
		if strings.EqualFold(h.Name, name) {
			return h.Value
		}
	}
	return ""
}

// text returns the first text/plain body, else text/html stripped of tags.
func (pt *gmailPart) text(mime string) string {
	if pt.MimeType == mime && pt.Body.Data != "" {
		if b, err := base64.URLEncoding.DecodeString(pt.Body.Data); err == nil {
			return string(b)
		}
		if b, err := base64.RawURLEncoding.DecodeString(pt.Body.Data); err == nil {
			return string(b)
		}
	}
	for i := range pt.Parts {
		if t := pt.Parts[i].text(mime); t != "" {
			return t
		}
	}
	return ""
}

var (
	htmlTags   = regexp.MustCompile(`(?s)<(script|style)[^>]*>.*?</(script|style)>|<[^>]+>`)
	blankLines = regexp.MustCompile(`\n{3,}`)
)

func (m *gmailMessage) document() *domain.CanonicalDocument {
	body := m.Payload.text("text/plain")
	if body == "" {
		body = html.UnescapeString(htmlTags.ReplaceAllString(m.Payload.text("text/html"), "\n"))
	}
	if strings.TrimSpace(body) == "" {
		body = m.Snippet
	}
	body = blankLines.ReplaceAllString(strings.TrimSpace(body), "\n\n")
	if len(body) > gmailMaxBody {
		body = body[:gmailMaxBody] + "\n\n[truncated]"
	}
	subject := m.header("Subject")
	if subject == "" {
		subject = "(no subject)"
	}
	sent := time.UnixMilli(m.InternalDate).UTC()
	content := fmt.Sprintf("From: %s\nTo: %s\nDate: %s\n\n%s", m.header("From"), m.header("To"), sent.Format(time.RFC1123Z), body)
	return &domain.CanonicalDocument{
		ExternalID: "gmail-" + m.ID, Title: subject, Content: content, ContentType: "text/plain",
		SourceURL: "https://mail.google.com/mail/u/0/#all/" + m.ThreadID, Author: m.header("From"),
		Metadata:  map[string]string{"thread_id": m.ThreadID},
		CreatedAt: sent, UpdatedAt: sent,
	}
}
