package services

import (
	"context"
	"errors"
	"net/url"
	"strings"
)

// Links to a document in a sharing service open a viewer page, not the
// document. Each of these services offers a direct export of a publicly shared
// file, so the link is rewritten to it before it is fetched.

var errNotPublic = errors.New("this link needs a sign-in, so it can't be read: share it with \"anyone with the link\" and try again")

// rewriteShareLink returns the direct-download address for a shared Google
// Docs, Sheets, Slides or Drive file, or a Dropbox link; "" when u is not one.
// firstLineTitle says the export has no title of its own, so its first line is
// the best title.
func rewriteShareLink(u *url.URL) (target string, firstLineTitle bool) {
	host := strings.ToLower(u.Hostname())
	parts := strings.FieldsFunc(u.Path, func(r rune) bool { return r == '/' })

	switch host {
	case "docs.google.com":
		// /document/d/{id}/..., /spreadsheets/d/{id}/..., /presentation/d/{id}/...
		if len(parts) >= 3 && parts[1] == "d" && parts[2] != "" && parts[2] != "e" {
			id := parts[2]
			base := "https://docs.google.com/" + parts[0] + "/d/" + id + "/export"
			switch parts[0] {
			case "document":
				return base + "?format=txt", true
			case "presentation":
				return base + "?format=txt", true
			case "spreadsheets":
				q := "?format=csv"
				if gid := gidFrom(u); gid != "" {
					q += "&gid=" + url.QueryEscape(gid)
				}
				return base + q, false
			}
		}
	case "drive.google.com":
		// /file/d/{id}/view, /open?id={id}
		id := ""
		if len(parts) >= 3 && parts[0] == "file" && parts[1] == "d" {
			id = parts[2]
		} else if q := u.Query().Get("id"); q != "" {
			id = q
		}
		if id != "" {
			return "https://drive.google.com/uc?export=download&id=" + url.QueryEscape(id), false
		}
	case "www.dropbox.com", "dropbox.com":
		// A shared link shows a preview page; dl=1 serves the file.
		if len(parts) >= 1 && (parts[0] == "s" || parts[0] == "scl") {
			q := u.Query()
			q.Del("dl")
			q.Del("raw")
			q.Set("dl", "1")
			c := *u
			c.RawQuery = q.Encode()
			return c.String(), false
		}
	}
	return "", false
}

func gidFrom(u *url.URL) string {
	if g := u.Query().Get("gid"); g != "" {
		return g
	}
	// Sheets keeps it in the fragment: #gid=123
	if strings.HasPrefix(u.Fragment, "gid=") {
		return strings.TrimPrefix(u.Fragment, "gid=")
	}
	return ""
}

// firstLine is the first non-empty line of s, shortened to a title.
func firstLine(s string) string {
	for _, l := range strings.Split(s, "\n") {
		l = strings.TrimSpace(strings.TrimLeft(strings.TrimSpace(l), "#"))
		if l != "" {
			if r := []rune(l); len(r) > 120 {
				return string(r[:120]) + "…"
			}
			return l
		}
	}
	return ""
}

// ErrShareNotPublic: the sharing service answered a share link with a web page
// (its sign-in, "invalid link" or "not found" page) instead of the file, so the
// link is private, expired or wrong. Recording that page as the document would
// be a success that is not one.
var ErrShareNotPublic = errors.New("this sharing link is not public, or the file no longer exists - make the link accessible to anyone and try again")

// checkShareResult rejects a share link that returned a page, and strips the
// byte-order mark some exports start with.
func checkShareResult(l fetchedLink) (fetchedLink, error) {
	if l.mode == "article" {
		return fetchedLink{}, ErrShareNotPublic
	}
	l.text = strings.TrimPrefix(l.text, "\ufeff")
	l.title = strings.TrimPrefix(l.title, "\ufeff")
	return l, nil
}

// fetchLink reads a generic link, going through the sharing service's direct
// export when the link is one of those.
func (s *CaptureService) fetchLink(ctx context.Context, target, orgID string) (fetchedLink, error) {
	if u, err := url.Parse(target); err == nil {
		if rewritten, firstLineTitle := rewriteShareLink(u); rewritten != "" {
			l, err := s.fetchLinkAt(ctx, rewritten, orgID)
			if err != nil {
				return l, err
			}
			l, err = checkShareResult(l)
			if err == nil && l.title == "" && firstLineTitle {
				l.title = firstLine(l.text)
			}
			return l, err
		}
	}
	return s.fetchLinkAt(ctx, target, orgID)
}
