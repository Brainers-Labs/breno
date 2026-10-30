// Package client is the Go client for Breno's public REST API: read, search,
// ask, export and add knowledge with a personal access token from
// Settings → Connect AI.
//
//	c := client.NewClient(client.Config{BaseURL: "https://breno.example.com", Token: os.Getenv("BRENO_TOKEN")})
//	page, err := c.ListDocuments(ctx, client.ListOptions{Limit: 20})
package client

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	apierrors "github.com/Brainers-Labs/breno/packages/sdk-go/errors"
	"github.com/Brainers-Labs/breno/packages/sdk-go/models"
)

// Config configures a Client.
type Config struct {
	// BaseURL is the API origin ("https://breno.example.com") or the full
	// API root ("…/api/v1"); /api/v1 is added when missing.
	BaseURL string
	// Token is a personal access token (sirmx_mcp_…).
	Token string
	// HTTPClient overrides the transport (default: 60s timeout).
	HTTPClient *http.Client
	// UserAgent is sent with every request.
	UserAgent string
}

// Client calls the Breno public API. Safe for concurrent use.
type Client struct {
	base  string
	token string
	http  *http.Client
	ua    string
}

// NewClient builds a Client.
func NewClient(cfg Config) *Client {
	base := strings.TrimRight(cfg.BaseURL, "/")
	if !strings.HasSuffix(base, "/api/v1") {
		base += "/api/v1"
	}
	hc := cfg.HTTPClient
	if hc == nil {
		hc = &http.Client{Timeout: 60 * time.Second}
	}
	ua := cfg.UserAgent
	if ua == "" {
		ua = "breno-sdk-go/2"
	}
	return &Client{base: base, token: cfg.Token, http: hc, ua: ua}
}

// BaseURL is the API root requests go to.
func (c *Client) BaseURL() string { return c.base }

func (c *Client) newRequest(ctx context.Context, method, path string, q url.Values, body io.Reader, contentType string) (*http.Request, error) {
	u := c.base + path
	if len(q) > 0 {
		u += "?" + q.Encode()
	}
	req, err := http.NewRequestWithContext(ctx, method, u, body)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+c.token)
	req.Header.Set("User-Agent", c.ua)
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	return req, nil
}

// do sends req and returns the response, or an *APIError for non-2xx.
func (c *Client) do(req *http.Request) (*http.Response, error) {
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode >= 200 && resp.StatusCode < 300 {
		return resp, nil
	}
	defer resp.Body.Close()
	return nil, parseError(resp)
}

func parseError(resp *http.Response) error {
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	e := &apierrors.APIError{Status: resp.StatusCode}
	var env struct {
		Error *apierrors.APIError `json:"error"`
	}
	if json.Unmarshal(raw, &env) == nil && env.Error != nil {
		e.Code, e.Message, e.Details = env.Error.Code, env.Error.Message, env.Error.Details
	}
	if e.Code == "" {
		e.Code = http.StatusText(resp.StatusCode)
		e.Message = strings.TrimSpace(string(raw))
	}
	if s := resp.Header.Get("Retry-After"); s != "" {
		if n, err := strconv.Atoi(s); err == nil {
			e.RetryAfter = time.Duration(n) * time.Second
		}
	}
	return e
}

// envelope is the API's {success, data, meta} wrapper.
type envelope[T any] struct {
	Data T               `json:"data"`
	Meta models.PageMeta `json:"meta"`
}

func (c *Client) jsonCall(ctx context.Context, method, path string, q url.Values, in any, out any, meta *models.PageMeta) error {
	var body io.Reader
	ct := ""
	if in != nil {
		b, err := json.Marshal(in)
		if err != nil {
			return err
		}
		body, ct = bytes.NewReader(b), "application/json"
	}
	req, err := c.newRequest(ctx, method, path, q, body, ct)
	if err != nil {
		return err
	}
	resp, err := c.do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	env := envelope[json.RawMessage]{}
	if err := json.NewDecoder(resp.Body).Decode(&env); err != nil {
		return fmt.Errorf("breno: decode %s %s: %w", method, path, err)
	}
	if meta != nil {
		*meta = env.Meta
	}
	if out != nil && len(env.Data) > 0 {
		if err := json.Unmarshal(env.Data, out); err != nil {
			return fmt.Errorf("breno: decode %s %s: %w", method, path, err)
		}
	}
	return nil
}

// ListOptions pages and filters document listings. Zero values don't filter.
type ListOptions struct {
	Limit, Offset int
	SourceType    string // upload|note|link|meeting|voice|photo|import|connector
	Status        string // queued|processing|completed|failed
	SpaceID       string
	Tag           string
	Owner         string // a user id, or "me"
	Query         string // title contains
	UpdatedSince  time.Time
}

func (o ListOptions) values() url.Values {
	q := url.Values{}
	set := func(k, v string) {
		if v != "" {
			q.Set(k, v)
		}
	}
	if o.Limit > 0 {
		q.Set("limit", strconv.Itoa(o.Limit))
	}
	if o.Offset > 0 {
		q.Set("offset", strconv.Itoa(o.Offset))
	}
	set("source_type", o.SourceType)
	set("status", o.Status)
	set("space_id", o.SpaceID)
	set("tag", o.Tag)
	set("owner", o.Owner)
	set("q", o.Query)
	if !o.UpdatedSince.IsZero() {
		q.Set("updated_since", o.UpdatedSince.UTC().Format(time.RFC3339))
	}
	return q
}

// Page is one page of a listing. Next returns the options for the next
// page; HasMore reports whether there is one.
type Page[T any] struct {
	Items []T
	Meta  models.PageMeta
	opts  ListOptions
}

// HasMore reports whether another page follows.
func (p *Page[T]) HasMore() bool { return p.Meta.HasMore }

// Next is the options for the following page.
func (p *Page[T]) Next() ListOptions {
	n := p.opts
	n.Offset = p.Meta.Offset + p.Meta.Limit
	return n
}

// ListDocuments lists documents the token's owner may read (scope read).
func (c *Client) ListDocuments(ctx context.Context, opts ListOptions) (*Page[models.Document], error) {
	p := &Page[models.Document]{opts: opts}
	err := c.jsonCall(ctx, http.MethodGet, "/documents", opts.values(), nil, &p.Items, &p.Meta)
	if err != nil {
		return nil, err
	}
	return p, nil
}

// ListDocumentCards lists documents with summaries (scope read).
func (c *Client) ListDocumentCards(ctx context.Context, opts ListOptions) (*Page[models.DocumentCard], error) {
	p := &Page[models.DocumentCard]{opts: opts}
	err := c.jsonCall(ctx, http.MethodGet, "/documents/cards", opts.values(), nil, &p.Items, &p.Meta)
	if err != nil {
		return nil, err
	}
	return p, nil
}

// DocumentIterator walks every page of a listing.
//
//	it := c.Documents(client.ListOptions{SourceType: "note"})
//	for it.Next(ctx) { doc := it.Document() }
//	if err := it.Err(); err != nil { … }
type DocumentIterator struct {
	c    *Client
	opts ListOptions
	buf  []models.Document
	cur  models.Document
	done bool
	err  error
}

// Documents returns an iterator over every document matching opts.
func (c *Client) Documents(opts ListOptions) *DocumentIterator {
	return &DocumentIterator{c: c, opts: opts}
}

// Next advances; false at the end or on error (see Err).
func (it *DocumentIterator) Next(ctx context.Context) bool {
	for len(it.buf) == 0 {
		if it.done || it.err != nil {
			return false
		}
		p, err := it.c.ListDocuments(ctx, it.opts)
		if err != nil {
			it.err = err
			return false
		}
		it.buf = p.Items
		if p.HasMore() {
			it.opts = p.Next()
		} else {
			it.done = true
		}
	}
	it.cur, it.buf = it.buf[0], it.buf[1:]
	return true
}

// Document is the current item.
func (it *DocumentIterator) Document() models.Document { return it.cur }

// Err is the error that stopped iteration, if any.
func (it *DocumentIterator) Err() error { return it.err }

// GetDocument reads one document (scope read). Unreadable items are 404.
func (c *Client) GetDocument(ctx context.Context, id string) (*models.Document, error) {
	var d models.Document
	if err := c.jsonCall(ctx, http.MethodGet, "/documents/"+url.PathEscape(id), nil, nil, &d, nil); err != nil {
		return nil, err
	}
	return &d, nil
}

// GetText reads any document's full extracted text (scope read).
func (c *Client) GetText(ctx context.Context, id string) (*models.DocumentText, error) {
	var t models.DocumentText
	if err := c.jsonCall(ctx, http.MethodGet, "/documents/"+url.PathEscape(id)+"/text", nil, nil, &t, nil); err != nil {
		return nil, err
	}
	return &t, nil
}

// GetContent reads a note's content (scope read; notes only).
func (c *Client) GetContent(ctx context.Context, id string) (*models.DocumentContent, error) {
	var t models.DocumentContent
	if err := c.jsonCall(ctx, http.MethodGet, "/documents/"+url.PathEscape(id)+"/content", nil, nil, &t, nil); err != nil {
		return nil, err
	}
	return &t, nil
}

// UpdateNote replaces a note's text (scope write; only notes the token's
// owner created).
func (c *Client) UpdateNote(ctx context.Context, id string, in models.ContentUpdate) (*models.ContentUpdateResult, error) {
	var out models.ContentUpdateResult
	if err := c.jsonCall(ctx, http.MethodPatch, "/documents/"+url.PathEscape(id)+"/content", nil, in, &out, nil); err != nil {
		return nil, err
	}
	return &out, nil
}

// Search retrieves matching passages without generating an answer (scope
// read). mode may be empty.
func (c *Client) Search(ctx context.Context, query, mode string) ([]models.SearchResult, error) {
	out := []models.SearchResult{}
	err := c.jsonCall(ctx, http.MethodPost, "/search/query", nil, models.SearchQueryRequest{Query: query, Mode: mode}, &out, nil)
	return out, err
}

// Ask returns a grounded answer with citations (scope ask).
func (c *Client) Ask(ctx context.Context, in models.AskRequest) (*models.Answer, error) {
	var a models.Answer
	if err := c.jsonCall(ctx, http.MethodPost, "/search/ask", nil, in, &a, nil); err != nil {
		return nil, err
	}
	return &a, nil
}

// StreamEvent is one server-sent event of a streamed answer: Type "chunk"
// carries Text, "done" carries the final Answer.
type StreamEvent struct {
	Type   string
	Text   string
	Answer *models.Answer
}

// AnswerStream reads a streamed answer.
//
//	s, err := c.AskStream(ctx, models.AskRequest{Question: "…"})
//	defer s.Close()
//	for s.Next() { ev := s.Event() }
//	if err := s.Err(); err != nil { … }
type AnswerStream struct {
	body io.ReadCloser
	sc   *bufio.Scanner
	ev   StreamEvent
	err  error
	done bool
}

// AskStream streams an answer as server-sent events (scope ask; the
// workspace must have streaming answers enabled).
func (c *Client) AskStream(ctx context.Context, in models.AskRequest) (*AnswerStream, error) {
	q := url.Values{"question": {in.Question}}
	for k, v := range map[string]string{"mode": in.Mode, "sources": in.Sources, "document_id": in.DocumentID, "conversation_id": in.ConversationID} {
		if v != "" {
			q.Set(k, v)
		}
	}
	req, err := c.newRequest(ctx, http.MethodGet, "/search/ask/stream", q, nil, "")
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "text/event-stream")
	resp, err := c.do(req)
	if err != nil {
		return nil, err
	}
	sc := bufio.NewScanner(resp.Body)
	sc.Buffer(make([]byte, 0, 64<<10), 8<<20)
	return &AnswerStream{body: resp.Body, sc: sc}, nil
}

// Next reads the next event; false after "done", on error or at EOF.
func (s *AnswerStream) Next() bool {
	if s.done || s.err != nil {
		return false
	}
	var event, data string
	for s.sc.Scan() {
		line := s.sc.Text()
		switch {
		case strings.HasPrefix(line, "event:"):
			event = strings.TrimSpace(strings.TrimPrefix(line, "event:"))
		case strings.HasPrefix(line, "data:"):
			data += strings.TrimSpace(strings.TrimPrefix(line, "data:"))
		case line == "" && event != "":
			return s.dispatch(event, data)
		}
	}
	if event != "" {
		return s.dispatch(event, data)
	}
	s.err = s.sc.Err()
	if s.err == nil {
		s.err = io.ErrUnexpectedEOF
	}
	return false
}

func (s *AnswerStream) dispatch(event, data string) bool {
	switch event {
	case "chunk":
		var p struct {
			Text string `json:"text"`
		}
		_ = json.Unmarshal([]byte(data), &p)
		s.ev = StreamEvent{Type: "chunk", Text: p.Text}
		return true
	case "done":
		var a models.Answer
		if err := json.Unmarshal([]byte(data), &a); err != nil {
			s.err = err
			return false
		}
		s.ev = StreamEvent{Type: "done", Answer: &a}
		s.done = true
		return true
	case "error":
		var p struct {
			Message string `json:"message"`
		}
		_ = json.Unmarshal([]byte(data), &p)
		s.err = &apierrors.APIError{Status: http.StatusOK, Code: "STREAM_ERROR", Message: p.Message}
		return false
	}
	return s.Next()
}

// Event is the current event.
func (s *AnswerStream) Event() StreamEvent { return s.ev }

// Err is the error that ended the stream early, if any.
func (s *AnswerStream) Err() error {
	if s.done {
		return nil
	}
	return s.err
}

// Close releases the connection.
func (s *AnswerStream) Close() error { return s.body.Close() }

// Export returns a portable bundle of everything the token's owner may read,
// or just docIDs (scope export).
func (c *Client) Export(ctx context.Context, docIDs ...string) (*models.ExportBundle, error) {
	var b models.ExportBundle
	if err := c.jsonCall(ctx, http.MethodPost, "/knowledge/export", nil, models.ExportRequest{DocIDs: docIDs}, &b, nil); err != nil {
		return nil, err
	}
	return &b, nil
}

// ExportZip writes a ZIP of Markdown files to w (scope export) and returns
// the bytes written.
func (c *Client) ExportZip(ctx context.Context, w io.Writer, docIDs ...string) (int64, error) {
	b, _ := json.Marshal(models.ExportRequest{DocIDs: docIDs})
	req, err := c.newRequest(ctx, http.MethodPost, "/knowledge/export/zip", nil, bytes.NewReader(b), "application/json")
	if err != nil {
		return 0, err
	}
	resp, err := c.do(req)
	if err != nil {
		return 0, err
	}
	defer resp.Body.Close()
	return io.Copy(w, resp.Body)
}

// UploadOptions are optional upload fields.
type UploadOptions struct {
	Visibility string // workspace (default) | private
	SourceType string // upload (default) | note | voice | photo
}

// UploadFile uploads a file for ingestion (scope write).
func (c *Client) UploadFile(ctx context.Context, filename string, r io.Reader, opts UploadOptions) (*models.UploadResult, error) {
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	fw, err := mw.CreateFormFile("file", filename)
	if err != nil {
		return nil, err
	}
	if _, err := io.Copy(fw, r); err != nil {
		return nil, err
	}
	if opts.Visibility != "" {
		_ = mw.WriteField("visibility", opts.Visibility)
	}
	if opts.SourceType != "" {
		_ = mw.WriteField("source_type", opts.SourceType)
	}
	if err := mw.Close(); err != nil {
		return nil, err
	}
	req, err := c.newRequest(ctx, http.MethodPost, "/documents/upload", nil, &buf, mw.FormDataContentType())
	if err != nil {
		return nil, err
	}
	resp, err := c.do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	var env envelope[models.UploadResult]
	if err := json.NewDecoder(resp.Body).Decode(&env); err != nil {
		return nil, fmt.Errorf("breno: decode upload: %w", err)
	}
	return &env.Data, nil
}

// CaptureURL queues a link for capture (scope write).
func (c *Client) CaptureURL(ctx context.Context, in models.CaptureRequest) (*models.CaptureResult, error) {
	var out models.CaptureResult
	if err := c.jsonCall(ctx, http.MethodPost, "/documents/capture", nil, in, &out, nil); err != nil {
		return nil, err
	}
	return &out, nil
}

// CaptureNote saves a Markdown note titled title (scope write). visibility
// may be empty (workspace) or "private".
func (c *Client) CaptureNote(ctx context.Context, title, markdown, visibility string) (*models.UploadResult, error) {
	name := strings.TrimSpace(title)
	if name == "" {
		name = "Note"
	}
	if !strings.HasSuffix(strings.ToLower(name), ".md") {
		name += ".md"
	}
	return c.UploadFile(ctx, name, strings.NewReader(markdown), UploadOptions{Visibility: visibility, SourceType: "note"})
}

// ListSources lists connected sources: native connectors and hub
// connections, with their state (scope read).
func (c *Client) ListSources(ctx context.Context) (*models.Sources, error) {
	out := &models.Sources{Connectors: []models.Connector{}, Connections: []models.Connection{}}
	if err := c.jsonCall(ctx, http.MethodGet, "/connectors", nil, nil, &out.Connectors, nil); err != nil {
		return nil, err
	}
	if out.Connectors == nil {
		out.Connectors = []models.Connector{}
	}
	var conns struct {
		Connections []models.Connection `json:"connections"`
	}
	if err := c.jsonCall(ctx, http.MethodGet, "/integrations/connections", nil, nil, &conns, nil); err != nil {
		return nil, err
	}
	if conns.Connections != nil {
		out.Connections = conns.Connections
	}
	return out, nil
}
