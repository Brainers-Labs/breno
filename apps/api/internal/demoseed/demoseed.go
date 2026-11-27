// Package demoseed fills a demo sandbox workspace with sample notes.
//
// It has one entry point, Seed, which uploads each embedded note through the
// API's ordinary upload endpoint using the sandbox owner's own access token.
// That is the whole mechanism, and it is why seeding cannot reach any other
// workspace: the token names exactly one, and the API refuses to write
// anywhere else with it. The notes are real documents that go through real
// ingestion (extraction, embedding, graph), not rows written behind its back.
package demoseed

import (
	"bytes"
	"context"
	"embed"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"mime/multipart"
	"net/http"
	"net/textproto"
	"sort"
	"strings"
	"time"
)

//go:embed notes/*.md
var notesFS embed.FS

// Note is one sample document.
type Note struct {
	Filename string
	Body     []byte
}

// Notes returns the embedded sample notes in a stable order.
func Notes() ([]Note, error) {
	entries, err := fs.ReadDir(notesFS, "notes")
	if err != nil {
		return nil, err
	}
	names := make([]string, 0, len(entries))
	for _, e := range entries {
		names = append(names, e.Name())
	}
	sort.Strings(names)
	out := make([]Note, 0, len(names))
	for _, n := range names {
		b, err := notesFS.ReadFile("notes/" + n)
		if err != nil {
			return nil, err
		}
		out = append(out, Note{Filename: n, Body: b})
	}
	return out, nil
}

// Seed uploads every sample note to the API at apiBase as the holder of
// accessToken. It stops at the first note that cannot be uploaded, so a
// half-seeded workspace is reported, not hidden.
func Seed(ctx context.Context, client *http.Client, apiBase, accessToken string) (int, error) {
	if strings.TrimSpace(accessToken) == "" {
		return 0, errors.New("demoseed: an access token is required")
	}
	if client == nil {
		client = &http.Client{Timeout: 2 * time.Minute}
	}
	notes, err := Notes()
	if err != nil {
		return 0, err
	}
	uploaded := 0
	for _, n := range notes {
		if err := upload(ctx, client, strings.TrimRight(apiBase, "/"), accessToken, n); err != nil {
			return uploaded, fmt.Errorf("demoseed: %s: %w", n.Filename, err)
		}
		uploaded++
	}
	return uploaded, nil
}

func upload(ctx context.Context, client *http.Client, apiBase, token string, n Note) error {
	var lastErr error
	for attempt := 0; attempt < 4; attempt++ {
		if attempt > 0 {
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(time.Duration(attempt) * 2 * time.Second):
			}
		}
		var buf bytes.Buffer
		w := multipart.NewWriter(&buf)
		h := make(textproto.MIMEHeader)
		h.Set("Content-Disposition", fmt.Sprintf(`form-data; name="file"; filename=%q`, n.Filename))
		h.Set("Content-Type", "text/markdown")
		part, err := w.CreatePart(h)
		if err != nil {
			return err
		}
		if _, err := part.Write(n.Body); err != nil {
			return err
		}
		if err := w.Close(); err != nil {
			return err
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, apiBase+"/api/v1/documents/upload", &buf)
		if err != nil {
			return err
		}
		req.Header.Set("Content-Type", w.FormDataContentType())
		req.Header.Set("Authorization", "Bearer "+token)
		resp, err := client.Do(req)
		if err != nil {
			lastErr = err
			continue
		}
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		resp.Body.Close() // #nosec G104 -- best-effort cleanup; the primary error is returned
		if resp.StatusCode/100 == 2 {
			return nil
		}
		lastErr = fmt.Errorf("upload returned %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
		if resp.StatusCode/100 == 4 && resp.StatusCode != http.StatusTooManyRequests {
			return lastErr // a refusal will not change on retry
		}
	}
	return lastErr
}
