import type { NextRequest, NextResponse } from "next/server";

/**
 * Server-side bridge to the Breno Go API.
 *
 * This deliberately mirrors apps/web/lib/server/backend.ts: the landing site
 * authenticates against the same backend with the same request/response shape,
 * so a change to the auth contract only has to be understood once. It is a
 * separate file rather than a shared import because the two apps are separate
 * Next.js builds.
 */

/**
 * NEXT_PUBLIC_API_URL is accepted with or without a trailing "/api/v1" — both
 * conventions exist in the wider repo, and setting it the "obvious" way used to
 * produce a doubled …/api/v1/api/v1 path. Normalising to a bare origin here
 * means backendUrl('/auth/login') is correct however the variable is written.
 */
function normalizeOrigin(raw: string): string {
  return raw.trim().replace(/\/+$/, "").replace(/\/api\/v1$/, "");
}

export const API_ORIGIN = normalizeOrigin(
  process.env.NEXT_PUBLIC_API_URL || "http://localhost:8080"
);

/** `path` must start with "/" and must NOT include the /api/v1 prefix. */
export function backendUrl(path: string): string {
  return `${API_ORIGIN}/api/v1${path}`;
}

/**
 * Optional parent domain for the session cookies.
 *
 * The landing site and the app are separate origins. Host-only cookies are
 * therefore NOT shared between them, so signing in on the landing site does
 * not by itself sign you in on the app. Deploying both under one parent domain
 * and setting COOKIE_DOMAIN=.example.com closes that gap; when it is unset the
 * cookies stay host-only, which is the safe default for local development.
 */
const COOKIE_DOMAIN = process.env.COOKIE_DOMAIN?.trim() || undefined;

function cookieBase() {
  return {
    httpOnly: true,
    secure: process.env.NODE_ENV === "production",
    sameSite: "lax" as const,
    path: "/",
    ...(COOKIE_DOMAIN ? { domain: COOKIE_DOMAIN } : {}),
  };
}

const AUTH_COOKIE = "token";
const SESSION_MAX_AGE = 60 * 60 * 24; // 24h

export function setAuthCookie(res: NextResponse, token: string): void {
  res.cookies.set(AUTH_COOKIE, token, {
    ...cookieBase(),
    maxAge: SESSION_MAX_AGE,
  });
}

export function clearAuthCookie(res: NextResponse): void {
  res.cookies.set(AUTH_COOKIE, "", { ...cookieBase(), maxAge: 0 });
}

// The refresh token outlives the 15-minute access token and is scoped to the
// refresh endpoint only — never sent with ordinary calls.
const REFRESH_COOKIE = "refresh_token";
const REFRESH_MAX_AGE = 60 * 60 * 24 * 14; // 14d, matching the backend session TTL
const REFRESH_PATH = "/api/auth";

export function setRefreshCookie(res: NextResponse, token: string): void {
  res.cookies.set(REFRESH_COOKIE, token, {
    httpOnly: true,
    secure: process.env.NODE_ENV === "production",
    sameSite: "lax",
    path: REFRESH_PATH,
    maxAge: REFRESH_MAX_AGE,
    ...(COOKIE_DOMAIN ? { domain: COOKIE_DOMAIN } : {}),
  });
}

export function clearRefreshCookie(res: NextResponse): void {
  res.cookies.set(REFRESH_COOKIE, "", {
    httpOnly: true,
    secure: process.env.NODE_ENV === "production",
    sameSite: "lax",
    path: REFRESH_PATH,
    maxAge: 0,
    ...(COOKIE_DOMAIN ? { domain: COOKIE_DOMAIN } : {}),
  });
}

export function refreshTokenFromRequest(request: NextRequest): string | undefined {
  return request.cookies.get(REFRESH_COOKIE)?.value;
}

/**
 * Readable (non-httpOnly) marker for which product edition the session is for.
 * Middleware uses it to send a personal account to /library and an
 * organisation account to /dashboard on the app origin.
 */
export function setEditionCookie(res: NextResponse, edition: string): void {
  res.cookies.set("sirmx_edition", edition, {
    httpOnly: false,
    secure: process.env.NODE_ENV === "production",
    sameSite: "lax",
    path: "/",
    maxAge: SESSION_MAX_AGE,
    ...(COOKIE_DOMAIN ? { domain: COOKIE_DOMAIN } : {}),
  });
}

export function clearEditionCookie(res: NextResponse): void {
  res.cookies.set("sirmx_edition", "", {
    httpOnly: false,
    secure: process.env.NODE_ENV === "production",
    sameSite: "lax",
    path: "/",
    maxAge: 0,
    ...(COOKIE_DOMAIN ? { domain: COOKIE_DOMAIN } : {}),
  });
}

export function authHeaders(request: NextRequest): Record<string, string> {
  const token = request.cookies.get(AUTH_COOKIE)?.value;
  return {
    "Content-Type": "application/json",
    ...(token ? { Authorization: `Bearer ${token}` } : {}),
  };
}

/** The app path a session should land on, given its edition. */
export function homePathForEdition(edition?: string | null): string {
  return edition === "personal" ? "/library" : "/dashboard";
}
