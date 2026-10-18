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
	// Text is the plain-text alternative. Clients that cannot or will not show
	// HTML read it, and mail without one is scored down by spam filters.
	Text string `json:"text,omitempty"`
}

func (c *Client) send(ctx context.Context, to, subject, html, text string) error {
	body, err := json.Marshal(sendRequest{From: c.from, To: []string{to}, Subject: subject, HTML: html, Text: text})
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
	data := map[string]string{"Name": firstNameOr(name, "there"), "Link": link}
	html, err := renderTemplate(verificationTemplate, data)
	if err != nil {
		return err
	}
	text := plainText(
		"Hi "+data["Name"]+",",
		"Confirm your email address to finish setting up your Breno account.",
		"Verify your email: "+link,
		"This link expires in 24 hours.",
		ignoreNote,
	)
	return c.send(ctx, to, "Verify your email for Breno", html, text)
}

// SendWelcome implements platform.WelcomeSender.
func (c *Client) SendWelcome(ctx context.Context, to, name string) error {
	data := map[string]string{"Name": firstNameOr(name, "there"), "Link": c.frontendURL + "/knowledge"}
	html, err := renderTemplate(welcomeTemplate, data)
	if err != nil {
		return err
	}
	text := plainText(
		"Welcome to Breno, "+data["Name"]+".",
		"Your email is verified and your workspace is ready. Add notes, files and connected sources, ask a question and get an answer with citations, and export everything whenever you want.",
		"Open Breno: "+data["Link"],
		"Questions? Reply to this email.",
	)
	return c.send(ctx, to, "Welcome to Breno", html, text)
}

// SendPasswordReset implements platform.PasswordResetSender.
func (c *Client) SendPasswordReset(ctx context.Context, to, rawToken string) error {
	link := fmt.Sprintf("%s/reset-password?token=%s", c.frontendURL, rawToken)
	html, err := renderTemplate(passwordResetTemplate, map[string]string{"Link": link})
	if err != nil {
		return err
	}
	text := plainText(
		"Reset your password",
		"Use the link below to choose a new password for your Breno account.",
		"Reset your password: "+link,
		"This link expires in 1 hour.",
		ignoreNote+" Your password stays as it is.",
	)
	return c.send(ctx, to, "Reset your Breno password", html, text)
}

// SendInvitation implements platform.InvitationSender.
func (c *Client) SendInvitation(ctx context.Context, to, orgName, role, rawToken string) error {
	link := fmt.Sprintf("%s/invitations/accept?token=%s", c.frontendURL, rawToken)
	html, err := renderTemplate(invitationTemplate, map[string]string{
		"OrgName": orgName,
		"Role":    withArticle(role),
		"Link":    link,
	})
	if err != nil {
		return err
	}
	text := plainText(
		"You're invited",
		fmt.Sprintf("You've been invited to join %s on Breno as %s.", orgName, withArticle(role)),
		"Accept the invitation: "+link,
		"This invitation expires in 7 days.",
		"If you weren't expecting this invitation, you can safely ignore this email.",
	)
	return c.send(ctx, to, fmt.Sprintf("You've been invited to join %s on Breno", orgName), html, text)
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
	paragraphs := []string{"Deletion complete", "Everything Breno held for this was erased. This is what went:"}
	paragraphs = append(paragraphs, bulletBlock(lines))
	paragraphs = append(paragraphs, "This receipt is the only record left. The data it describes has been erased and cannot be restored.")
	return c.send(ctx, to, subject, html, plainText(paragraphs...))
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
