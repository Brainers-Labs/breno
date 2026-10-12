import { NextResponse, type NextRequest } from "next/server";

import {
  backendUrl,
  setAuthCookie,
  setEditionCookie,
  setRefreshCookie,
} from "@/lib/server/backend";

/**
 * BFF for sign-in. The browser posts here; this route forwards to the Go API
 * and, on success, writes the session as httpOnly cookies so the token is
 * never reachable from JavaScript. No part of this is mocked — a failed
 * backend call fails the sign-in.
 */
export async function POST(request: NextRequest) {
  let email = "";
  let password = "";

  try {
    const body = await request.json();
    email = typeof body?.email === "string" ? body.email.trim() : "";
    password = typeof body?.password === "string" ? body.password : "";
  } catch {
    return NextResponse.json(
      { success: false, error: { code: "BAD_REQUEST", message: "Malformed request." } },
      { status: 400 }
    );
  }

  if (!email || !password) {
    return NextResponse.json(
      {
        success: false,
        error: { code: "VALIDATION", message: "Email and password are required." },
      },
      { status: 400 }
    );
  }

  try {
    const response = await fetch(backendUrl("/auth/login"), {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ email, password }),
      cache: "no-store",
    });

    const data = await response.json().catch(() => null);

    if (response.ok && data?.data?.access_token) {
      const res = NextResponse.json(data, { status: 200 });
      setAuthCookie(res, data.data.access_token);
      if (data.data.refresh_token) setRefreshCookie(res, data.data.refresh_token);
      if (data.data.account_type) setEditionCookie(res, data.data.account_type);
      return res;
    }

    // Pass the backend's own status and message through — the form shows
    // whatever the API said rather than a generic failure.
    return NextResponse.json(
      data ?? {
        success: false,
        error: { code: "AUTH_FAILED", message: "Sign-in failed. Check your details and try again." },
      },
      { status: response.status }
    );
  } catch {
    return NextResponse.json(
      {
        success: false,
        error: {
          code: "PROXY_ERROR",
          message: "Could not reach the authentication service. Please try again.",
        },
      },
      { status: 502 }
    );
  }
}
