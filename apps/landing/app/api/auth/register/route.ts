import { NextResponse, type NextRequest } from "next/server";

import {
  backendUrl,
  setAuthCookie,
  setEditionCookie,
  setRefreshCookie,
} from "@/lib/server/backend";

const ACCOUNT_TYPES = ["personal", "organization"] as const;
const MIN_PASSWORD_LENGTH = 8;

/**
 * BFF for registration, matching apps/web's contract: the Go API returns a
 * session on success, so the visitor is signed in immediately rather than
 * being bounced to a login screen they have just satisfied.
 */
export async function POST(request: NextRequest) {
  let name = "";
  let email = "";
  let password = "";
  let accountType = "personal";
  let organizationName: string | undefined;

  try {
    const body = await request.json();
    name = typeof body?.name === "string" ? body.name.trim() : "";
    email = typeof body?.email === "string" ? body.email.trim() : "";
    password = typeof body?.password === "string" ? body.password : "";
    accountType = typeof body?.account_type === "string" ? body.account_type : "personal";
    organizationName =
      typeof body?.organization_name === "string" && body.organization_name.trim()
        ? body.organization_name.trim()
        : undefined;
  } catch {
    return NextResponse.json(
      { success: false, error: { code: "BAD_REQUEST", message: "Malformed request." } },
      { status: 400 }
    );
  }

  // Server-side mirror of the form's rules. The client validates for feedback;
  // this validates because a client check is not a boundary.
  if (!name || !email || !password) {
    return NextResponse.json(
      {
        success: false,
        error: { code: "VALIDATION", message: "Name, email and password are required." },
      },
      { status: 400 }
    );
  }

  if (!/^[^\s@]+@[^\s@]+\.[^\s@]+$/.test(email)) {
    return NextResponse.json(
      { success: false, error: { code: "VALIDATION", message: "Enter a valid email address." } },
      { status: 400 }
    );
  }

  if (password.length < MIN_PASSWORD_LENGTH) {
    return NextResponse.json(
      {
        success: false,
        error: {
          code: "VALIDATION",
          message: `Password must be at least ${MIN_PASSWORD_LENGTH} characters.`,
        },
      },
      { status: 400 }
    );
  }

  if (!ACCOUNT_TYPES.includes(accountType as (typeof ACCOUNT_TYPES)[number])) {
    accountType = "personal";
  }

  try {
    const response = await fetch(backendUrl("/auth/register"), {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({
        name,
        email,
        password,
        account_type: accountType,
        ...(organizationName ? { organization_name: organizationName } : {}),
      }),
      cache: "no-store",
    });

    const data = await response.json().catch(() => null);

    if (response.ok && data?.data?.access_token) {
      const res = NextResponse.json(data, { status: response.status });
      setAuthCookie(res, data.data.access_token);
      if (data.data.refresh_token) setRefreshCookie(res, data.data.refresh_token);
      setEditionCookie(res, data.data.account_type || accountType);
      return res;
    }

    return NextResponse.json(
      data ?? {
        success: false,
        error: { code: "REGISTER_FAILED", message: "Could not create your account." },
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
