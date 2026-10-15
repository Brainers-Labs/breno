import { NextRequest, NextResponse } from "next/server";
import { CHALLENGE_COOKIE, SESSION_COOKIE, apiUrl, clientHeaders } from "@/lib/server/api";

// The sign-in steps, relayed to the API. The session token and the short-lived
// challenge live only in httpOnly cookies; the page's script never sees them.
const secure = process.env.NODE_ENV === "production";
const base = { httpOnly: true, secure, sameSite: "strict" as const, path: "/" };

async function relay(path: string, body: unknown, bearer?: string) {
  const res = await fetch(apiUrl(path), {
    method: "POST",
    headers: { ...(await clientHeaders()), ...(bearer ? { Authorization: `Bearer ${bearer}` } : {}) },
    body: JSON.stringify(body ?? {}),
    cache: "no-store",
  }).catch(() => null);
  if (!res) return { status: 502, json: { success: false, error: { code: "UNREACHABLE", message: "The API is not reachable from the portal." } } };
  return { status: res.status, json: await res.json().catch(() => ({ success: false, error: { code: "ERROR", message: "Unexpected response" } })) };
}

function fail(r: { status: number; json: any }) {
  return NextResponse.json({ ok: false, code: r.json?.error?.code ?? "ERROR", message: r.json?.error?.message ?? "Something went wrong" }, { status: r.status });
}

export async function POST(req: NextRequest, { params }: { params: Promise<{ step: string }> }) {
  const { step } = await params;
  const body = await req.json().catch(() => ({}));
  const challenge = req.cookies.get(CHALLENGE_COOKIE)?.value ?? "";
  const session = req.cookies.get(SESSION_COOKIE)?.value ?? "";

  if (step === "login") {
    const r = await relay("/login", { email: body.email, password: body.password });
    if (r.status !== 200) return fail(r);
    const out = NextResponse.json({ ok: true, purpose: r.json.data.purpose });
    out.cookies.set(CHALLENGE_COOKIE, r.json.data.challenge, { ...base, maxAge: 600 });
    return out;
  }
  if (step === "enroll-start") {
    const r = await relay("/mfa/enroll/start", { challenge });
    if (r.status !== 200) return fail(r);
    return NextResponse.json({ ok: true, secret: r.json.data.secret, otpauth_url: r.json.data.otpauth_url });
  }
  if (step === "enroll-confirm" || step === "verify") {
    const r = await relay(step === "verify" ? "/mfa/verify" : "/mfa/enroll/confirm", { challenge, code: body.code });
    if (r.status !== 200) return fail(r);
    const out = NextResponse.json({ ok: true, admin: r.json.data.admin, recovery_codes: r.json.data.recovery_codes ?? null });
    out.cookies.set(SESSION_COOKIE, r.json.data.token, { ...base, maxAge: 8 * 3600 });
    out.cookies.delete(CHALLENGE_COOKIE);
    return out;
  }
  if (step === "password") {
    const r = await relay("/change-password", { current_password: body.current, new_password: body.next }, session);
    return r.status === 200 ? NextResponse.json({ ok: true }) : fail(r);
  }
  if (step === "logout") {
    if (session) await relay("/logout", {}, session);
    const out = NextResponse.redirect(new URL("/login", req.url), 303);
    out.cookies.delete(SESSION_COOKIE);
    out.cookies.delete(CHALLENGE_COOKIE);
    return out;
  }
  return NextResponse.json({ ok: false, code: "NOT_FOUND", message: "Unknown step" }, { status: 404 });
}
