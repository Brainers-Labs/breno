package services

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"net/url"
	"path"
	"strings"
	"time"

	"company-brain/api/internal/application/validators"
	"company-brain/api/internal/infrastructure/extractor"
)

// ErrUnsupportedContent is returned before anything is queued when a link
// serves a content type Breno can't turn into text (a ZIP, a video, JSON…).
type ErrUnsupportedContent struct {
	ContentType string
}

func (e *ErrUnsupportedContent) Error() string {
	ct := e.ContentType
	if ct == "" {
		ct = "an unknown file type"
	}
	return fmt.Sprintf("this link serves %s, which Breno can't read — supported links are web pages, PDF, Word, PowerPoint, Excel, CSV, text, images and audio", ct)
}

// IsUnsupportedContent reports whether err is an ErrUnsupportedContent.
func IsUnsupportedContent(err error) bool {
	var u *ErrUnsupportedContent
	return errors.As(err, &u)
}

// linkKind is how a fetched link is turned into text.
type linkKind int

const (
	linkUnsupported linkKind = iota
	linkHTML                 // readability
	linkFile                 // the upload extractor registry
	linkAudio                // the transcription provider
)

// classifyLink decides how to read a link from its Content-Type, falling
// back to the URL path's extension when the server sends a generic type.
// mimeType is the canonical supported MIME for file and audio links.
func classifyLink(contentType string, u *url.URL) (kind linkKind, mimeType string) {
	mt, _, err := mime.ParseMediaType(contentType)
	if err != nil {
		mt = strings.ToLower(strings.TrimSpace(contentType))
	}
	mt = strings.ToLower(mt)
	switch mt {
	case "text/html", "application/xhtml+xml":
		return linkHTML, ""
	case "", "application/octet-stream", "binary/octet-stream", "application/force-download", "application/download":
		byExt := ""
		if u != nil {
			byExt = validators.MIMEForExtension(path.Base(u.Path))
		}
		switch {
		case byExt == "":
			if mt == "" {
				// No type and no extension: most likely a page from a
				// server that omits the header — let readability try.
				return linkHTML, ""
			}
			return linkUnsupported, ""
		case byExt == validators.MIMEHTML:
			return linkHTML, ""
		case validators.IsAudioMIME(byExt):
			return linkAudio, byExt
		default:
			return linkFile, byExt
		}
	}
	canon := validators.CanonicalMIME(mt)
	switch {
	case canon == "":
		return linkUnsupported, ""
	case canon == validators.MIMEHTML:
		return linkHTML, ""
	case validators.IsAudioMIME(canon):
		return linkAudio, canon
	default:
		return linkFile, canon
	}
}

// trackingParams are dropped when normalising a URL for dedupe.
var trackingParams = map[string]bool{
	"fbclid": true, "gclid": true, "dclid": true, "gbraid": true, "wbraid": true,
	"msclkid": true, "yclid": true, "igshid": true, "mc_cid": true, "mc_eid": true,
	"_hsenc": true, "_hsmi": true, "mkt_tok": true,
}

// NormalizeCaptureURL canonicalises a URL so the same page captured twice
// dedupes to one item: lower-case scheme and host, default port dropped,
// fragment removed, utm_* and click-id tracking parameters removed, the
// remaining query sorted, and an empty path written as "/". The path's case
// and the meaningful query are kept — they can change what the page is.
func NormalizeCaptureURL(raw string) (string, error) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil {
		return "", fmt.Errorf("invalid URL: %w", err)
	}
	if u.Scheme == "" || u.Host == "" {
		return "", fmt.Errorf("invalid URL: %q must be an absolute http(s) link", raw)
	}
	u.Scheme = strings.ToLower(u.Scheme)
	host := strings.ToLower(u.Hostname())
	port := u.Port()
	if (u.Scheme == "http" && port == "80") || (u.Scheme == "https" && port == "443") {
		port = ""
	}
	if strings.Contains(host, ":") { // IPv6 literal
		host = "[" + host + "]"
	}
	if port != "" {
		host += ":" + port
	}
	u.Host = host
	u.Fragment, u.RawFragment = "", ""
	if u.Path == "" {
		u.Path = "/"
	}
	if u.RawQuery != "" {
		q := u.Query()
		for k := range q {
			lk := strings.ToLower(k)
			if strings.HasPrefix(lk, "utm_") || trackingParams[lk] {
				q.Del(k)
			}
		}
		u.RawQuery = q.Encode()
	}
	u.ForceQuery = false
	return u.String(), nil
}

// probeTimeout bounds the pre-queue content-type check: a slow site must
// not hold the capture request — on timeout the link is queued as before.
const probeTimeout = 6 * time.Second

// probeContentType asks the server what a link serves, without
// downloading it: HEAD first, then a 1-byte ranged GET for servers that
// reject HEAD. ok is false when the server couldn't be asked; the caller
// then queues as before and lets processing report any failure.
func (s *CaptureService) probeContentType(ctx context.Context, target string) (contentType string, ok bool) {
	ctx, cancel := context.WithTimeout(ctx, probeTimeout)
	defer cancel()
	client := s.client(probeTimeout)
	for _, method := range []string{http.MethodHead, http.MethodGet} {
		req, err := http.NewRequestWithContext(ctx, method, target, nil)
		if err != nil {
			return "", false
		}
		if method == http.MethodGet {
			req.Header.Set("Range", "bytes=0-0")
		}
		resp, err := client.Do(req)
		if err != nil {
			return "", false
		}
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
		resp.Body.Close() // #nosec G104 -- best-effort cleanup; the primary error is returned
		if resp.StatusCode >= 200 && resp.StatusCode < 300 {
			return resp.Header.Get("Content-Type"), true
		}
		if method == http.MethodHead && (resp.StatusCode == http.StatusMethodNotAllowed || resp.StatusCode == http.StatusNotImplemented || resp.StatusCode == http.StatusForbidden || resp.StatusCode == http.StatusNotFound) {
			continue
		}
		return "", false
	}
	return "", false
}

// hasDedicatedPath: links ProcessCapture reads by host or media type rather
// than by fetching the page (Wikipedia API, YouTube captions, podcasts).
func (s *CaptureService) hasDedicatedPath(u *url.URL) bool {
	host := strings.ToLower(u.Hostname())
	if isGitHubLink(u) {
		return true
	}
	if rewritten, _ := rewriteShareLink(u); rewritten != "" {
		return true
	}
	return strings.Contains(host, "wikipedia.org") || strings.Contains(host, "youtube.com") ||
		strings.Contains(host, "youtu.be") || s.isAudioLink(u) || isPodcastLink(u)
}

func mediaTypeOnly(ct string) string {
	if mt, _, err := mime.ParseMediaType(ct); err == nil {
		return mt
	}
	return strings.TrimSpace(ct)
}

// fetchedLink is what one generic link fetch produced.
type fetchedLink struct {
	mode, text, title, image string
}

// fetchLinkAt fetches a generic link and reads it according to what the
// server serves: HTML through readability, supported files through the
// upload extractors, audio through the transcription provider.
func (s *CaptureService) fetchLinkAt(ctx context.Context, target, orgID string) (fetchedLink, error) {
	u, err := url.Parse(target)
	if err != nil {
		return fetchedLink{}, fmt.Errorf("invalid URL: %w", err)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
	if err != nil {
		return fetchedLink{}, err
	}
	resp, err := s.client(60 * time.Second).Do(req)
	if err != nil {
		return fetchedLink{}, err
	}
	defer resp.Body.Close()
	// A link that was redirected to a sign-in page is not public.
	if resp.Request != nil && resp.Request.URL != nil && strings.EqualFold(resp.Request.URL.Hostname(), "accounts.google.com") {
		return fetchedLink{}, errNotPublic
	}
	if resp.StatusCode == http.StatusUnauthorized {
		return fetchedLink{}, errNotPublic
	}
	if resp.StatusCode != http.StatusOK {
		return fetchedLink{}, fmt.Errorf("fetch returned HTTP %d", resp.StatusCode)
	}

	ct := resp.Header.Get("Content-Type")
	kind, mimeType := classifyLink(ct, u)
	switch kind {
	case linkHTML:
		body, err := readCapped(resp.Body, maxPageBytes)
		if err != nil {
			return fetchedLink{}, err
		}
		a := s.extractArticle(body, u)
		if !a.viaReadability {
			s.log.Info("readability found no article body, falling back to tag-strip", "url", target)
		}
		return fetchedLink{mode: "article", text: a.text, title: a.title, image: a.image}, nil

	case linkAudio:
		resp.Body.Close() // #nosec G104 -- best-effort cleanup; the primary error is returned
		text, err := s.transcribeAudioLink(ctx, target, orgID)
		return fetchedLink{mode: "audio", text: text}, err

	case linkFile:
		if s.extractors == nil {
			return fetchedLink{}, &ErrUnsupportedContent{ContentType: mediaTypeOnly(ct)}
		}
		body, err := readCapped(resp.Body, validators.MaxFileSizeBytes)
		if err != nil {
			return fetchedLink{}, fmt.Errorf("the linked file is larger than the %d MB limit", validators.MaxFileSizeBytes>>20)
		}
		name, _ := url.PathUnescape(path.Base(u.Path))
		if validators.MIMEForExtension(name) != mimeType {
			// The URL has no (or a misleading) extension; name it by what
			// the server declared so OOXML/CSV detection works.
			name = "linked-file" + validators.ExtensionForMIME(mimeType)
		}
		head := body
		if len(head) > 512 {
			head = head[:512]
		}
		detected, err := validators.DetectMIME(head, name)
		if err != nil {
			return fetchedLink{}, fmt.Errorf("the linked file could not be read: %w", err)
		}
		ext, err := s.extractors.Resolve(detected)
		if err != nil {
			return fetchedLink{}, &ErrUnsupportedContent{ContentType: detected}
		}
		doc, err := ext.Extract(ctx, bytes.NewReader(body))
		if err != nil {
			return fetchedLink{}, err
		}
		title := strings.TrimSpace(doc.Metadata["title"])
		if title == "" && !strings.HasPrefix(name, "linked-file") {
			title = name
		}
		return fetchedLink{mode: "file", text: extractor.SanitizeText(doc.RawText), title: extractor.SanitizeText(title)}, nil
	}
	return fetchedLink{}, &ErrUnsupportedContent{ContentType: mediaTypeOnly(ct)}
}
