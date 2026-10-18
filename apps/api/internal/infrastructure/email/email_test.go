package email

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

// brandHex is every colour an email may use: the design tokens' values (see
// layout.go). A new colour in a template fails here until it is added on
// purpose, which is the email-side equivalent of the colour ratchet.
var brandHex = map[string]bool{
	"#09090b": true, "#52525b": true, "#71717a": true, "#e4e4e7": true, "#fafaf8": true,
	"#ffffff": true, "#6d28d9": true, "#8b5cf6": true, "#e4468f": true, "#ea580c": true,
}

func renderAll(t *testing.T) map[string]string {
	t.Helper()
	const link = "https://app.breno.ng/verify-email?token=abc123"
	out := map[string]string{}
	for name, tc := range map[string]struct {
		tpl  string
		data any
	}{
		"verification": {verificationTemplate, map[string]string{"Name": "Ada", "Link": link}},
		"welcome":      {welcomeTemplate, map[string]string{"Name": "Ada", "Link": link}},
		"reset":        {passwordResetTemplate, map[string]string{"Link": link}},
		"invitation":   {invitationTemplate, map[string]string{"OrgName": "Acme Ltd", "Role": "admin", "Link": link}},
		"receipt":      {deletionReceiptTemplate, struct{ Lines []string }{Lines: []string{"12 items", "3 files", "1 workspace"}}},
	} {
		html, err := renderTemplateData(tc.tpl, tc.data)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		out[name] = html
	}
	return out
}

func TestEveryEmailCarriesTheBrand(t *testing.T) {
	for name, html := range renderAll(t) {
		for _, want := range []string{
			logoURL,                                 // the mark
			"linear-gradient(90deg,#8B5CF6,#E4468F", // the gradient bar
			`bgcolor="#E4468F"`,                     // and its flat fallback for Outlook
			`content="light only"`,                  // never inverted by a client
			"<!DOCTYPE html>", `lang="en"`,
			officeLine, supportEmail,
		} {
			if !strings.Contains(html, want) {
				t.Errorf("%s: missing %q", name, want)
			}
		}
	}
}

func TestEmailsUseOnlyBrandColours(t *testing.T) {
	re := regexp.MustCompile(`#[0-9A-Fa-f]{6}\b`)
	for name, html := range renderAll(t) {
		for _, c := range re.FindAllString(html, -1) {
			if !brandHex[strings.ToLower(c)] {
				t.Errorf("%s uses %s, which is not a design-token colour", name, c)
			}
		}
	}
}

func TestActionEmailsCarryTheLinkAsButtonAndAsText(t *testing.T) {
	const link = "https://app.breno.ng/verify-email?token=abc123"
	html := renderAll(t)
	for _, name := range []string{"verification", "welcome", "reset", "invitation"} {
		if n := strings.Count(html[name], link); n < 1 {
			t.Errorf("%s: link missing", name)
		}
	}
	// The raw link is repeated under the button on every email but the welcome,
	// whose button goes to the app rather than carrying a one-time token.
	for _, name := range []string{"verification", "reset", "invitation"} {
		if n := strings.Count(html[name], link); n < 2 {
			t.Errorf("%s: want the link on the button and as plain text, found %d", name, n)
		}
	}
}

func TestMessageFieldsAreEscaped(t *testing.T) {
	html, err := renderTemplate(invitationTemplate, map[string]string{
		"OrgName": `<script>alert(1)</script>`, "Role": `"><img src=x onerror=alert(1)>`, "Link": "https://app.breno.ng/x",
	})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(html, "<script>alert(1)") || strings.Contains(html, `"><img src=x`) {
		t.Fatal("an organization name or role reached the email unescaped")
	}
}

func TestSendPostsHTMLAndPlainText(t *testing.T) {
	var got map[string]any
	var auth string
	c := NewClient("re_test", "Breno <contact@breno.ng>", "https://app.breno.ng")
	c.httpClient = &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		auth = r.Header.Get("Authorization")
		b, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(b, &got)
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader("{}")), Header: http.Header{}}, nil
	})}

	if err := c.SendPasswordReset(context.Background(), "ada@example.com", "tok"); err != nil {
		t.Fatal(err)
	}
	if auth != "Bearer re_test" {
		t.Fatalf("auth = %q", auth)
	}
	html, _ := got["html"].(string)
	text, _ := got["text"].(string)
	if !strings.Contains(html, "reset-password?token=tok") {
		t.Fatal("html lacks the reset link")
	}
	if !strings.Contains(text, "https://app.breno.ng/reset-password?token=tok") || strings.Contains(text, "<") {
		t.Fatalf("plain text should hold the link and no markup, got %q", text)
	}
	if got["subject"] != "Reset your Breno password" {
		t.Fatalf("subject = %v", got["subject"])
	}
}

func TestDeletionReceiptListsEverythingInBothParts(t *testing.T) {
	var got map[string]any
	c := NewClient("k", "Breno <contact@breno.ng>", "https://app.breno.ng")
	c.httpClient = &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		b, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(b, &got)
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader("{}")), Header: http.Header{}}, nil
	})}
	if err := c.SendDeletionReceipt(context.Background(), "a@b.co", "Deleted", []string{"12 items", "3 files"}); err != nil {
		t.Fatal(err)
	}
	html, text := got["html"].(string), got["text"].(string)
	for _, l := range []string{"12 items", "3 files"} {
		if !strings.Contains(html, l) || !strings.Contains(text, l) {
			t.Errorf("%q must appear in both the html and the text", l)
		}
	}
	if !strings.Contains(text, "cannot be restored") {
		t.Error("the text must say plainly that nothing can be restored")
	}
}

// With EMAIL_PREVIEW_DIR set, the test also writes each email to disk so a
// person can open them in a browser: EMAIL_PREVIEW_DIR=/tmp/email go test ./...
func TestWritePreviews(t *testing.T) {
	dir := os.Getenv("EMAIL_PREVIEW_DIR")
	if dir == "" {
		t.Skip("EMAIL_PREVIEW_DIR not set")
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	for name, html := range renderAll(t) {
		if err := os.WriteFile(filepath.Join(dir, name+".html"), []byte(html), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

func TestInvitationReadsNaturallyAndStatesExpiry(t *testing.T) {
	for role, want := range map[string]string{"admin": "an admin", "member": "a member", "": "a member"} {
		if got := withArticle(role); got != want {
			t.Errorf("withArticle(%q) = %q, want %q", role, got, want)
		}
	}
	html, err := renderTemplate(invitationTemplate, map[string]string{"OrgName": "Acme", "Role": withArticle("admin"), "Link": "https://app.breno.ng/x"})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(html, "as an admin") || !strings.Contains(html, "expires in 7 days") {
		t.Fatal("invitation must say the role naturally and when it expires")
	}
}

func TestEachEmailHasItsOwnTitle(t *testing.T) {
	seen := map[string]string{}
	for name, html := range renderAll(t) {
		m := regexp.MustCompile(`<title>(.*?)</title>`).FindStringSubmatch(html)
		if m == nil || m[1] == "Breno" {
			t.Errorf("%s: needs a specific <title>", name)
			continue
		}
		if other, dup := seen[m[1]]; dup {
			t.Errorf("%s and %s share the title %q", name, other, m[1])
		}
		seen[m[1]] = name
	}
}

// With EMAIL_SEND_TO and RESEND_API_KEY set, sends all five real emails through
// the production Client: RESEND_API_KEY=... EMAIL_SEND_TO=you@example.com go test -run TestSendRealPreview -v
// The key comes from the environment only and is never printed.
func TestSendRealPreview(t *testing.T) {
	to, key := os.Getenv("EMAIL_SEND_TO"), os.Getenv("RESEND_API_KEY")
	if to == "" || key == "" {
		t.Skip("EMAIL_SEND_TO and RESEND_API_KEY not set")
	}
	from := os.Getenv("EMAIL_FROM")
	if from == "" {
		from = "Breno <contact@breno.ng>"
	}
	c := NewClient(key, from, "https://app.breno.ng")
	ctx := context.Background()
	steps := map[string]func() error{
		"verification": func() error { return c.SendVerification(ctx, to, "Ismail", "preview-token") },
		"welcome":      func() error { return c.SendWelcome(ctx, to, "Ismail") },
		"reset":        func() error { return c.SendPasswordReset(ctx, to, "preview-token") },
		"invitation":   func() error { return c.SendInvitation(ctx, to, "Acme Ltd", "admin", "preview-token") },
		"receipt": func() error {
			return c.SendDeletionReceipt(ctx, to, "Your Breno data was deleted", []string{"128 notes and documents", "12 uploaded files", "3 connected sources"})
		},
	}
	for name, fn := range steps {
		if err := fn(); err != nil {
			t.Errorf("%s: %v", name, err)
		} else {
			t.Logf("%s sent", name)
		}
	}
}
