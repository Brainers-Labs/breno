// Package email is the first real transactional-email sender in this
// codebase. platform.PasswordResetSender and platform.InvitationSender have
// existed as unimplemented interfaces (dev-only token logging) since before
// this package existed — Client implements both here, alongside the new
// verification/welcome sends, so wiring one provider in bootstrap.go fixes
// all four flows at once.
package email

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"html/template"
	"net/http"
	"time"
)

const resendAPIURL = "https://api.resend.com/emails"

// Client sends transactional email via the Resend HTTP API
// (https://resend.com/docs/api-reference/emails/send-email) — a single POST
// per send, no SDK dependency.
type Client struct {
	apiKey      string
	from        string
	frontendURL string
	httpClient  *http.Client
}

// NewClient returns a Resend-backed sender. from is a full "Name <addr>"
// header value; frontendURL is the base URL used to build verification/reset
// links in the email body (the existing FRONTEND_URL env var).
func NewClient(apiKey, from, frontendURL string) *Client {
	return &Client{
		apiKey:      apiKey,
		from:        from,
		frontendURL: frontendURL,
		httpClient:  &http.Client{Timeout: 10 * time.Second},
	}
}

type sendRequest struct {
	From    string   `json:"from"`
	To      []string `json:"to"`
	Subject string   `json:"subject"`
	HTML    string   `json:"html"`
}

func (c *Client) send(ctx context.Context, to, subject, html string) error {
	body, err := json.Marshal(sendRequest{From: c.from, To: []string{to}, Subject: subject, HTML: html})
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, resendAPIURL, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+c.apiKey)
	req.Header.Set("Content-Type", "application/json")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("resend: request failed: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		return fmt.Errorf("resend: send failed with status %d", resp.StatusCode)
	}
	return nil
}

// SendVerification implements platform.VerificationSender.
func (c *Client) SendVerification(ctx context.Context, to, name, rawToken string) error {
	link := fmt.Sprintf("%s/verify-email?token=%s", c.frontendURL, rawToken)
	html, err := renderTemplate(verificationTemplate, map[string]string{
		"Name": firstNameOr(name, "there"),
		"Link": link,
	})
	if err != nil {
		return err
	}
	return c.send(ctx, to, "Verify your email for Breno", html)
}

// SendWelcome implements platform.WelcomeSender.
func (c *Client) SendWelcome(ctx context.Context, to, name string) error {
	html, err := renderTemplate(welcomeTemplate, map[string]string{
		"Name": firstNameOr(name, "there"),
		"Link": c.frontendURL + "/library",
	})
	if err != nil {
		return err
	}
	return c.send(ctx, to, "Welcome to Breno", html)
}

// SendPasswordReset implements platform.PasswordResetSender.
func (c *Client) SendPasswordReset(ctx context.Context, to, rawToken string) error {
	link := fmt.Sprintf("%s/reset-password?token=%s", c.frontendURL, rawToken)
	html, err := renderTemplate(passwordResetTemplate, map[string]string{
		"Link": link,
	})
	if err != nil {
		return err
	}
	return c.send(ctx, to, "Reset your Breno password", html)
}

// SendInvitation implements platform.InvitationSender.
func (c *Client) SendInvitation(ctx context.Context, to, orgName, role, rawToken string) error {
	link := fmt.Sprintf("%s/invitations/accept?token=%s", c.frontendURL, rawToken)
	html, err := renderTemplate(invitationTemplate, map[string]string{
		"OrgName": orgName,
		"Role":    role,
		"Link":    link,
	})
	if err != nil {
		return err
	}
	return c.send(ctx, to, fmt.Sprintf("You've been invited to join %s on Breno", orgName), html)
}

// SendDeletionReceipt confirms an erasure and lists what it removed. It is the
// last email the account or workspace receives, so it is a record rather than
// a notification: the counts are the ones the purge actually measured, and the
// body says plainly that nothing was kept.
func (c *Client) SendDeletionReceipt(ctx context.Context, to, subject string, lines []string) error {
	html, err := renderTemplateData(deletionReceiptTemplate, struct {
		Lines []string
	}{Lines: lines})
	if err != nil {
		return err
	}
	return c.send(ctx, to, subject, html)
}

func firstNameOr(name, fallback string) string {
	if name == "" {
		return fallback
	}
	return name
}

func renderTemplate(tpl string, data map[string]string) (string, error) {
	return renderTemplateData(tpl, data)
}

func renderTemplateData(tpl string, data any) (string, error) {
	t, err := template.New("email").Parse(tpl)
	if err != nil {
		return "", err
	}
	var buf bytes.Buffer
	if err := t.Execute(&buf, data); err != nil {
		return "", err
	}
	return buf.String(), nil
}

// Shared inline-styled shell — email clients don't run Tailwind or external
// stylesheets, so every rule has to be inline and the palette hardcoded to
// the app's ink/violet tokens (#111111 / #8A5CF6).
const shellOpen = `<div style="background:#f4f4f5;padding:40px 16px;font-family:-apple-system,BlinkMacSystemFont,'Segoe UI',sans-serif;">
<div style="max-width:480px;margin:0 auto;background:#ffffff;border-radius:16px;padding:40px 32px;">
<div style="font-size:20px;font-weight:700;color:#111111;letter-spacing:-0.02em;margin-bottom:24px;">Breno</div>`

const shellClose = `<div style="margin-top:32px;padding-top:24px;border-top:1px solid #eeeeee;font-size:12px;color:#9ca3af;">If you didn't request this, you can safely ignore this email.</div>
</div></div>`

const buttonStyle = `display:inline-block;background:#8A5CF6;color:#ffffff;text-decoration:none;font-weight:600;font-size:14px;padding:12px 24px;border-radius:10px;margin-top:8px;`

var verificationTemplate = shellOpen + `
<p style="font-size:15px;color:#111111;margin-bottom:16px;">Hi {{.Name}},</p>
<p style="font-size:15px;color:#374151;line-height:1.6;margin-bottom:24px;">Confirm your email address to finish setting up your Breno account.</p>
<a href="{{.Link}}" style="` + buttonStyle + `">Verify email</a>
<p style="font-size:13px;color:#9ca3af;margin-top:24px;">This link expires in 24 hours.</p>
` + shellClose

var welcomeTemplate = shellOpen + `
<p style="font-size:15px;color:#111111;margin-bottom:16px;">Welcome, {{.Name}} 🎉</p>
<p style="font-size:15px;color:#374151;line-height:1.6;margin-bottom:24px;">Your email is verified and Breno is ready — save anything, ask questions, and let Breno connect the dots across everything you've captured.</p>
<a href="{{.Link}}" style="` + buttonStyle + `">Open your library</a>
` + shellClose

var passwordResetTemplate = shellOpen + `
<p style="font-size:15px;color:#111111;margin-bottom:16px;">Reset your password</p>
<p style="font-size:15px;color:#374151;line-height:1.6;margin-bottom:24px;">Click below to choose a new password for your Breno account.</p>
<a href="{{.Link}}" style="` + buttonStyle + `">Reset password</a>
<p style="font-size:13px;color:#9ca3af;margin-top:24px;">This link expires in 1 hour.</p>
` + shellClose

var invitationTemplate = shellOpen + `
<p style="font-size:15px;color:#111111;margin-bottom:16px;">You're invited</p>
<p style="font-size:15px;color:#374151;line-height:1.6;margin-bottom:24px;">You've been invited to join <strong>{{.OrgName}}</strong> on Breno as {{.Role}}.</p>
<a href="{{.Link}}" style="` + buttonStyle + `">Accept invitation</a>
` + shellClose

// The receipt closes with what happened rather than the shell's "you can
// ignore this" — an erasure is not a request someone might not have made.
const receiptShellClose = `<div style="margin-top:32px;padding-top:24px;border-top:1px solid #eeeeee;font-size:12px;color:#9ca3af;">This receipt is the only record left. The data it describes has been erased and cannot be restored.</div>
</div></div>`

var deletionReceiptTemplate = shellOpen + `
<p style="font-size:15px;color:#111111;margin-bottom:16px;">Deletion complete</p>
<p style="font-size:15px;color:#374151;line-height:1.6;margin-bottom:16px;">Everything Breno held for this was erased. This is what went:</p>
<ul style="font-size:14px;color:#374151;line-height:1.7;padding-left:18px;margin-bottom:24px;">{{range .Lines}}<li>{{.}}</li>{{end}}</ul>
` + receiptShellClose
