import type { NextRequest, NextResponse } from 'next/server';

import { outboundTraceHeaders } from './tracing';

// Single source of truth for the Go API origin used by every BFF route.
//
// NEXT_PUBLIC_API_URL may be given with or without a trailing "/api/v1" — both
// the browser client convention (…/api/v1) and the previous BFF convention
// (bare host) appeared in the codebase, which meant setting the variable the
// "obvious" way produced a doubled …/api/v1/api/v1 path and 404'd every call.
// We normalize to the bare origin here so `backendUrl('/documents')` is always
// correct regardless of how the env var is written.
function normalizeOrigin(raw: string): string {
  let origin = raw.trim().replace(/\/+$/, ''); // drop trailing slashes
  origin = origin.replace(/\/api\/v1$/, ''); // drop a trailing /api/v1
  return origin;
}

export const API_ORIGIN = normalizeOrigin(
  process.env.NEXT_PUBLIC_API_URL || 'http://localhost:8080'
);

// backendUrl builds a fully-qualified Go API URL. `path` must start with '/'
// and must NOT include the /api/v1 prefix (added here).
export function backendUrl(path: string): string {
  return `${API_ORIGIN}/api/v1${path}`;
}

// authHeaders forwards the session token (stored as an httpOnly `token` cookie)
// to the Go API as a Bearer credential. Also forwards X-Workspace-ID when the
// client sent it (SDK parity, Phase 7 advisory → enforced). Server still trusts
// JWT OrganizationID from Identity, but header is now observable for audit + future
// 403 WORKSPACE_BOUNDARY on mismatch.
export function authHeaders(request: NextRequest): Record<string, string> {
  const token = request.cookies.get('token')?.value;
  const workspaceId =
    request.headers.get('x-workspace-id') ||
    request.headers.get('X-Workspace-ID') ||
    request.nextUrl.searchParams.get('workspace_id') ||
    request.cookies.get('breno_active_workspace')?.value ||
    request.cookies.get('sirmx_active_org')?.value ||
    undefined;
  return {
    'Content-Type': 'application/json',
    ...(token ? { Authorization: `Bearer ${token}` } : {}),
    ...(workspaceId ? { 'X-Workspace-ID': workspaceId } : {}),
    // Ties this call to the request that caused it, so the API's span is a
    // child of the BFF's instead of the root of a second trace (10E).
    ...outboundTraceHeaders(),
  };
}

const COOKIE_DOMAIN = process.env.COOKIE_DOMAIN?.trim() || undefined;

function cookieBase() {
  return {
    httpOnly: true,
    secure: process.env.NODE_ENV === 'production',
    sameSite: 'lax' as const,
    path: '/',
    ...(COOKIE_DOMAIN ? { domain: COOKIE_DOMAIN } : {}),
  };
}

const AUTH_COOKIE = 'token';
const SESSION_MAX_AGE = 60 * 60 * 24; // 24h

// setAuthCookie writes the session token as an httpOnly, SameSite=Lax cookie
// (Secure in production). httpOnly keeps it out of reach of XSS/JS; the token
// never touches localStorage.
export function setAuthCookie(res: NextResponse, token: string): void {
  res.cookies.set(AUTH_COOKIE, token, {
    ...cookieBase(),
    maxAge: SESSION_MAX_AGE,
  });
}

// clearAuthCookie removes the session cookie on logout.
export function clearAuthCookie(res: NextResponse): void {
  res.cookies.set(AUTH_COOKIE, '', {
    ...cookieBase(),
    maxAge: 0,
  });
}

// The refresh token outlives the 15-minute access token and is scoped to the
// refresh endpoint only — it is never sent with ordinary BFF calls.
const REFRESH_COOKIE = 'refresh_token';
const REFRESH_MAX_AGE = 60 * 60 * 24 * 14; // 14d, matching backend session TTL
const REFRESH_PATH = '/api/auth';

export function setRefreshCookie(res: NextResponse, token: string): void {
  res.cookies.set(REFRESH_COOKIE, token, {
    httpOnly: true,
    secure: process.env.NODE_ENV === 'production',
    sameSite: 'lax',
    path: REFRESH_PATH,
    maxAge: REFRESH_MAX_AGE,
    ...(COOKIE_DOMAIN ? { domain: COOKIE_DOMAIN } : {}),
  });
}

export function clearRefreshCookie(res: NextResponse): void {
  res.cookies.set(REFRESH_COOKIE, '', {
    httpOnly: true,
    secure: process.env.NODE_ENV === 'production',
    sameSite: 'lax',
    path: REFRESH_PATH,
    maxAge: 0,
    ...(COOKIE_DOMAIN ? { domain: COOKIE_DOMAIN } : {}),
  });
}

export function refreshTokenFromRequest(request: NextRequest): string | undefined {
  return request.cookies.get(REFRESH_COOKIE)?.value;
}

// The pre-075 edition cookie (sirmx_edition) is no longer set — there is one
// product. Logout still clears it so browsers drop a stale value.
export function clearEditionCookie(res: NextResponse): void {
  res.cookies.set('sirmx_edition', '', {
    httpOnly: false,
    secure: process.env.NODE_ENV === 'production',
    sameSite: 'lax',
    path: '/',
    maxAge: 0,
  });
}
