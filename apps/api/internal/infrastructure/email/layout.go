package email

import "strings"

// ---------------------------------------------------------------------------
// Layout
//
// Email clients run no stylesheets, no custom properties and, in Outlook, almost
// no modern CSS, so the layout is nested tables with every rule inline and the
// brand colours written out as hex. They are the design tokens'
// (packages/design-tokens/tokens.css) values, not new colours:
//
//	ink            #09090B   headings and the primary button
//	text secondary #52525B   body copy
//	text muted     #71717A   small print
//	hairline       #E4E4E7   card border and dividers
//	canvas         #FAFAF8   the page behind the card
//	accent         #6D28D9   links (6.8:1 on white)
//	ribbons        #8B5CF6 -> #E4468F -> #EA580C   the gradient bar
//
// The gradient is decoration only and never sits behind text. Outlook ignores
// background-image, so the bar also carries a flat bgcolor (the middle stop)
// and degrades to a solid pink line rather than disappearing.
//
// The mark is a PNG on the public site because Gmail does not render SVG and
// blocks data: URIs. The email is always light: `color-scheme: light only`
// stops clients inverting the card, which would turn the black mark invisible.
// ---------------------------------------------------------------------------

const (
	// logoURL is the Breno mark, served by the landing site.
	logoURL = "https://breno.ng/brand/web-logo-icon.png"
	siteURL = "https://breno.ng"
	// supportEmail is where replies and questions go.
	supportEmail = "contact@breno.ng"
	officeLine   = "No 6A, Old CBN Road, After House Of Assembly, Jos, Plateau State, Nigeria"
)

const fontStack = `Inter,-apple-system,BlinkMacSystemFont,'Segoe UI',Roboto,Helvetica,Arial,sans-serif`

const gradientBar = `<tr><td height="6" bgcolor="#E4468F" style="height:6px;line-height:6px;font-size:0;background-color:#E4468F;background-image:linear-gradient(90deg,#8B5CF6,#E4468F 55%,#EA580C);">&nbsp;</td></tr>`

// shellOpen is everything above the message: the document head, the hidden
// preview line, the gradient bar and the logo row. preheader is the grey text
// a mail list shows after the subject.
func shellOpen(title, preheader string) string {
	return `<!DOCTYPE html>
<html lang="en"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><meta name="color-scheme" content="light only"><meta name="supported-color-schemes" content="light only"><title>` + title + `</title></head>
<body style="margin:0;padding:0;background:#FAFAF8;-webkit-text-size-adjust:100%;">
<div style="display:none;max-height:0;overflow:hidden;opacity:0;color:transparent;font-size:1px;line-height:1px;">` + preheader + `</div>
<table role="presentation" width="100%" cellpadding="0" cellspacing="0" border="0" bgcolor="#FAFAF8" style="background:#FAFAF8;"><tr><td align="center" style="padding:32px 16px;">
<table role="presentation" width="560" cellpadding="0" cellspacing="0" border="0" style="width:100%;max-width:560px;background:#FFFFFF;border:1px solid #E4E4E7;border-radius:16px;overflow:hidden;">
` + gradientBar + `
<tr><td style="padding:28px 40px 0 40px;">
<table role="presentation" cellpadding="0" cellspacing="0" border="0"><tr>
<td style="vertical-align:middle;"><a href="` + siteURL + `" style="text-decoration:none;"><img src="` + logoURL + `" width="30" height="30" alt="" style="display:block;border:0;outline:none;width:30px;height:30px;"></a></td>
<td style="vertical-align:middle;padding-left:10px;font-family:'Inter Tight',` + fontStack + `;font-size:22px;font-weight:700;letter-spacing:-0.045em;color:#09090B;line-height:30px;"><a href="` + siteURL + `" style="color:#09090B;text-decoration:none;">Breno</a></td>
</tr></table>
</td></tr>
<tr><td style="padding:28px 40px 8px 40px;font-family:` + fontStack + `;">`
}

// shellClose is everything below the message: the closing note, the address
// and the line outside the card.
func shellClose(note string) string {
	return `</td></tr>
<tr><td style="padding:24px 40px 32px 40px;font-family:` + fontStack + `;">
<table role="presentation" width="100%" cellpadding="0" cellspacing="0" border="0"><tr><td style="border-top:1px solid #E4E4E7;padding-top:20px;font-size:12.5px;line-height:1.6;color:#71717A;">` + note + `</td></tr></table>
</td></tr>
` + gradientBar + `
</table>
<table role="presentation" width="560" cellpadding="0" cellspacing="0" border="0" style="width:100%;max-width:560px;"><tr><td align="center" style="padding:20px 8px 0 8px;font-family:` + fontStack + `;font-size:12px;line-height:1.6;color:#71717A;">
Breno &middot; Your knowledge stays with you.<br>` + officeLine + `<br>
<a href="mailto:` + supportEmail + `" style="color:#71717A;text-decoration:underline;">` + supportEmail + `</a> &middot; <a href="` + siteURL + `" style="color:#71717A;text-decoration:underline;">breno.ng</a>
</td></tr></table>
</td></tr></table>
</body></html>`
}

const ignoreNote = `If you didn't request this, you can safely ignore this email.`

// heading and paragraph keep every template's type identical.
func heading(text string) string {
	return `<h1 style="margin:0 0 14px 0;font-family:'Inter Tight',` + fontStack + `;font-size:24px;line-height:1.25;font-weight:700;letter-spacing:-0.02em;color:#09090B;">` + text + `</h1>`
}

func paragraph(text string) string {
	return `<p style="margin:0 0 20px 0;font-size:15px;line-height:1.65;color:#52525B;">` + text + `</p>`
}

func small(text string) string {
	return `<p style="margin:0 0 16px 0;font-size:13px;line-height:1.6;color:#71717A;">` + text + `</p>`
}

// buttonOnly is a "bulletproof" call to action: a table cell carrying the
// colour (so Outlook, which ignores padding on links, still draws a filled
// button) around a link that carries the padding for everything else.
func buttonOnly(label string) string {
	return `<table role="presentation" cellpadding="0" cellspacing="0" border="0" style="margin:4px 0 20px 0;"><tr><td bgcolor="#09090B" style="background:#09090B;border-radius:10px;"><a href="{{.Link}}" style="display:inline-block;padding:13px 26px;font-family:` + fontStack + `;font-size:14px;font-weight:600;line-height:1.2;color:#FFFFFF;text-decoration:none;border-radius:10px;">` + label + `</a></td></tr></table>`
}

// button is buttonOnly plus the raw link underneath, for the client that
// strips buttons and for anyone who wants to see where it goes.
func button(label string) string {
	return buttonOnly(label) +
		`<p style="margin:0 0 4px 0;font-size:12.5px;line-height:1.6;color:#71717A;">If the button doesn't work, paste this link into your browser:<br><a href="{{.Link}}" style="color:#6D28D9;word-break:break-all;">{{.Link}}</a></p>`
}

// bulletRow is one line of the welcome list.
func bulletRow(text string) string {
	return `<tr><td style="vertical-align:top;padding:3px 10px 3px 0;font-size:15px;line-height:1.65;color:#6D28D9;">&bull;</td><td style="padding:3px 0;font-size:15px;line-height:1.65;color:#52525B;">` + text + `</td></tr>`
}

var verificationTemplate = shellOpen("Confirm your email · Breno", "Confirm your email address to finish setting up Breno.") +
	heading("Confirm your email") +
	paragraph("Hi {{.Name}}, confirm your email address to finish setting up your Breno account.") +
	button("Verify email") +
	small("This link expires in 24 hours.") +
	shellClose(ignoreNote)

var welcomeTemplate = shellOpen("Welcome to Breno", "Your email is verified. Breno is ready.") +
	heading("Welcome to Breno, {{.Name}}") +
	paragraph("Your email is verified and your workspace is ready. Here is what you can do first:") +
	`<table role="presentation" cellpadding="0" cellspacing="0" border="0" style="margin:0 0 24px 0;">` +
	bulletRow("Add notes, files and connected sources.") +
	bulletRow("Ask a question and get an answer with citations.") +
	bulletRow("Export everything whenever you want.") +
	`</table>` +
	buttonOnly("Open Breno") +
	shellClose("You are receiving this because you created a Breno account. Questions? Reply to this email.")

var passwordResetTemplate = shellOpen("Reset your password · Breno", "Choose a new password for your Breno account.") +
	heading("Reset your password") +
	paragraph("Use the button below to choose a new password for your Breno account.") +
	button("Reset password") +
	small("This link expires in 1 hour.") +
	shellClose(ignoreNote+" Your password stays as it is.")

var invitationTemplate = shellOpen("You're invited · Breno", "You have been invited to join {{.OrgName}} on Breno.") +
	heading("You're invited") +
	paragraph(`You've been invited to join <strong style="color:#09090B;">{{.OrgName}}</strong> on Breno as {{.Role}}.`) +
	small("This invitation expires in 7 days.") +
	button("Accept invitation") +
	shellClose("If you weren't expecting this invitation, you can safely ignore this email.")

// The receipt closes with what happened rather than "you can ignore this": an
// erasure is not a request someone might not have made.
var deletionReceiptTemplate = shellOpen("Deletion complete · Breno", "Everything was erased. This is the record of what went.") +
	heading("Deletion complete") +
	paragraph("Everything Breno held for this was erased. This is what went:") +
	`<ul style="margin:0 0 24px 0;padding-left:20px;font-size:14px;line-height:1.75;color:#52525B;">{{range .Lines}}<li>{{.}}</li>{{end}}</ul>` +
	shellClose("This receipt is the only record left. The data it describes has been erased and cannot be restored.")

// plainText joins the paragraphs of the text alternative with blank lines and
// signs it.
func plainText(paragraphs ...string) string {
	return strings.Join(paragraphs, "\n\n") + "\n\n-- \nBreno - Your knowledge stays with you.\n" + supportEmail + " | " + siteURL
}

// bulletBlock is a dash list, one line per entry, kept together as one
// paragraph of the text alternative.
func bulletBlock(lines []string) string {
	out := make([]string, 0, len(lines))
	for _, l := range lines {
		out = append(out, "- "+l)
	}
	return strings.Join(out, "\n")
}

// withArticle turns a role into the phrase the sentence needs: "admin" becomes
// "an admin", "member" becomes "a member". An empty role reads as "a member".
func withArticle(role string) string {
	role = strings.TrimSpace(role)
	if role == "" {
		return "a member"
	}
	if strings.ContainsRune("aeiouAEIOU", rune(role[0])) {
		return "an " + role
	}
	return "a " + role
}
