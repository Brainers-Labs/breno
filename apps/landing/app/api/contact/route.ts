import { randomBytes } from "node:crypto";
import { NextResponse } from "next/server";

import { TOPICS, type Topic } from "@/lib/contact-topics";
import { backendUrl } from "@/lib/server/backend";
import { CONTACT_EMAIL } from "@/lib/site";

/**
 * `POST /api/contact` — the contact form's endpoint.
 *
 * It sends the message to a real inbox through the Resend HTTP API (the same
 * provider the Go API already uses for its transactional mail, one POST and no
 * SDK) and tells the caller what actually happened:
 *
 *   200 { ok: true, ref }         Resend accepted it; ref is the reference quoted in the email.
 *   400 { error: "invalid", fields }   something did not validate.
 *   429 { error: "rate_limited" }      too many from one address.
 *   503 { error: "not_configured" }    RESEND_API_KEY is not set on this deployment.
 *   502 { error: "send_failed" }       the provider refused or was unreachable.
 *
 * Every message is also saved to the API's inbox (the admin portal reads it), so one
 * is not lost if the mail provider is down or not set up. A 200 means the message
 * reached the team by at least one of those two routes; with neither, it refuses.
 * With no key and no inbox it refuses; it never answers 200 for a message it did not deliver
 * (AGENTS.md §3: a missing credential is an honest refusal, never a plausible
 * fake success). The form turns a 503 into "write to the address instead".
 *
 * Configuration, all server-side environment variables on the landing project:
 *   RESEND_API_KEY   required to send.
 *   CONTACT_FROM     the From header, a verified sending domain, e.g.
 *                    "Breno <contact@breno.ng>". Falls back to EMAIL_FROM.
 *   CONTACT_TO       where messages land. Defaults to CONTACT_EMAIL (contact@breno.ng);
 *                    every message goes to that one inbox unless this is set.
 *
 * Abuse: a honeypot field that real visitors never see (a filled one gets a
 * silent 200, so a bot learns nothing), length limits, and a small per-address
 * rate limit. The limit is in memory, so on a serverless host it is per warm
 * instance, which is a speed bump and not a guarantee; the provider's own limits
 * are the backstop. The message body is never logged.
 */

export const runtime = "nodejs";


const WINDOW_MS = 10 * 60 * 1000;
const MAX_PER_WINDOW = 5;
const hits = new Map<string, number[]>();

function limited(ip: string): boolean {
  const now = Date.now();
  const recent = (hits.get(ip) ?? []).filter((t) => now - t < WINDOW_MS);
  if (recent.length >= MAX_PER_WINDOW) {
    hits.set(ip, recent);
    return true;
  }
  recent.push(now);
  hits.set(ip, recent);
  if (hits.size > 5000) for (const [k, v] of hits) if (v.every((t) => now - t >= WINDOW_MS)) hits.delete(k);
  return false;
}

/** A short reference the sender is shown and the inbox sees, so a follow-up can quote it. */
const reference = () => "BRN-" + randomBytes(4).toString("hex").slice(0, 6).toUpperCase();

const esc = (s: string) =>
  s.replace(/&/g, "&amp;").replace(/</g, "&lt;").replace(/>/g, "&gt;").replace(/"/g, "&quot;");
const oneLine = (s: string) => s.replace(/[\r\n]+/g, " ").trim();

/** Save to the API's inbox. True only when the API accepted it. */
async function saveToInbox(m: { name: string; email: string; topic: string; message: string; ip: string }): Promise<boolean> {
  try {
    const res = await fetch(backendUrl("/contact"), {
      method: "POST",
      headers: { "Content-Type": "application/json", ...(m.ip !== "unknown" ? { "X-Forwarded-For": m.ip } : {}) },
      body: JSON.stringify(m),
      signal: AbortSignal.timeout(5_000),
    });
    return res.ok;
  } catch {
    return false;
  }
}

export async function POST(request: Request) {
  let body: Record<string, unknown>;
  try {
    body = await request.json();
  } catch {
    return NextResponse.json({ error: "invalid", fields: { message: "Could not read the request." } }, { status: 400 });
  }
  const str = (k: string) => (typeof body[k] === "string" ? (body[k] as string) : "");

  // honeypot: real visitors never see this field
  if (str("website").trim() !== "") return NextResponse.json({ ok: true });

  const name = oneLine(str("name"));
  const email = oneLine(str("email"));
  const org = oneLine(str("org"));
  const topic = str("topic") as Topic;
  const message = str("message").trim();

  const fields: Record<string, string> = {};
  if (name.length < 1 || name.length > 120) fields.name = "Tell us your name.";
  if (email.length > 254 || !/^[^\s@]+@[^\s@]+\.[^\s@]{2,}$/.test(email)) fields.email = "Enter an email address we can reply to.";
  if (!(topic in TOPICS)) fields.topic = "Choose what this is about.";
  if (org.length > 160) fields.org = "That is too long.";
  if (message.length < 10) fields.message = "Write a little more, so the first reply can be a useful one.";
  if (message.length > 5000) fields.message = "That is over 5,000 characters; shorten it or email us.";
  if (Object.keys(fields).length) return NextResponse.json({ error: "invalid", fields }, { status: 400 });

  const ip = request.headers.get("x-forwarded-for")?.split(",")[0]?.trim() || "unknown";
  if (limited(ip)) return NextResponse.json({ error: "rate_limited" }, { status: 429 });

  const label = TOPICS[topic];
  const ref = reference();
  const saved = await saveToInbox({ name, email, topic: label, message: org ? `${message}\n\n(Organization: ${org})` : message, ip });

  const key = process.env.RESEND_API_KEY;
  if (!key) return saved ? NextResponse.json({ ok: true, ref }) : NextResponse.json({ error: "not_configured" }, { status: 503 });

  const from = process.env.CONTACT_FROM || process.env.EMAIL_FROM || `Breno <${CONTACT_EMAIL}>`;
  const to = process.env.CONTACT_TO || CONTACT_EMAIL;
  const page = oneLine(str("page")).slice(0, 200);

  const text = [`Reference: ${ref}`, `From: ${name} <${email}>`, org ? `Organization: ${org}` : null, `About: ${label}`, page ? `Sent from: ${page}` : null, "", message].filter((l) => l !== null).join("\n");
  const font = "Inter,-apple-system,BlinkMacSystemFont,'Segoe UI',Roboto,Helvetica,Arial,sans-serif";
  const bar = '<tr><td height="6" bgcolor="#E4468F" style="height:6px;line-height:6px;font-size:0;background-color:#E4468F;background-image:linear-gradient(90deg,#8B5CF6,#E4468F 55%,#EA580C);">&nbsp;</td></tr>';
  const row = (k: string, v: string) =>
    `<tr><td style="padding:4px 16px 4px 0;font-size:13px;color:#71717A;vertical-align:top;white-space:nowrap;">${k}</td><td style="padding:4px 0;font-size:14px;color:#09090B;">${v}</td></tr>`;
  const html =
    `<!DOCTYPE html><html lang="en"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><meta name="color-scheme" content="light only"><title>New message · Breno</title></head>` +
    `<body style="margin:0;padding:0;background:#FAFAF8;"><table role="presentation" width="100%" cellpadding="0" cellspacing="0" border="0" bgcolor="#FAFAF8"><tr><td align="center" style="padding:32px 16px;">` +
    `<table role="presentation" width="560" cellpadding="0" cellspacing="0" border="0" style="width:100%;max-width:560px;background:#FFFFFF;border:1px solid #E4E4E7;border-radius:16px;overflow:hidden;font-family:${font};">${bar}` +
    `<tr><td style="padding:28px 40px 0 40px;"><img src="https://breno.ng/brand/web-logo-icon.png" width="30" height="30" alt="" style="vertical-align:middle;border:0;"> <span style="vertical-align:middle;font-size:22px;font-weight:700;letter-spacing:-0.045em;color:#09090B;">Breno</span></td></tr>` +
    `<tr><td style="padding:24px 40px 8px 40px;"><h1 style="margin:0 0 16px 0;font-size:22px;line-height:1.25;color:#09090B;">New message: ${esc(label)}</h1>` +
    `<table role="presentation" cellpadding="0" cellspacing="0" border="0" style="margin:0 0 20px 0;">` +
    row("From", `<strong>${esc(name)}</strong> &lt;<a href="mailto:${esc(email)}" style="color:#6D28D9;">${esc(email)}</a>&gt;`) +
    (org ? row("Organization", esc(org)) : "") +
    row("Reference", `<code>${ref}</code>`) +
    (page ? row("Sent from", esc(page)) : "") +
    `</table><div style="border-top:1px solid #E4E4E7;padding-top:16px;font-size:15px;line-height:1.65;color:#52525B;white-space:pre-wrap;">${esc(message)}</div></td></tr>` +
    `<tr><td style="padding:20px 40px 28px 40px;font-size:12.5px;line-height:1.6;color:#71717A;">Reply to this email to answer ${esc(name)} directly.</td></tr>${bar}</table></td></tr></table></body></html>`;

  try {
    const res = await fetch("https://api.resend.com/emails", {
      method: "POST",
      headers: { Authorization: `Bearer ${key}`, "Content-Type": "application/json" },
      body: JSON.stringify({ from, to: [to], reply_to: email, subject: `[Breno ${ref}] ${label} · ${name}`, text, html }),
      signal: AbortSignal.timeout(10_000),
    });
    if (!res.ok) {
      console.error("contact: provider refused", res.status);
      return saved ? NextResponse.json({ ok: true, ref }) : NextResponse.json({ error: "send_failed" }, { status: 502 });
    }
    return NextResponse.json({ ok: true, ref });
  } catch (err) {
    console.error("contact: send failed", err instanceof Error ? err.name : "unknown");
    return saved ? NextResponse.json({ ok: true, ref }) : NextResponse.json({ error: "send_failed" }, { status: 502 });
  }
}
