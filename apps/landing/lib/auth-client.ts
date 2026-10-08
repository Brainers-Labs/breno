import { APP_URL } from "@/lib/site";

/**
 * Client-side wrapper around the auth BFF routes.
 *
 * It never sees a token: the BFF writes those as httpOnly cookies. All this
 * layer does is shape the request, turn the backend's error envelope into a
 * sentence a person can act on, and work out where to hand the visitor over
 * to once the session exists.
 */

export interface AuthOutcome {
  ok: boolean;
  /** Present when ok is false — already human-readable. */
  message?: string;
  /** The edition the new session belongs to, when the backend reported one. */
  accountType?: string;
}

interface ErrorEnvelope {
  error?: { message?: string } | string;
  message?: string;
}

/** Pull the most specific message the API gave us, or fall back. */
function messageFrom(payload: unknown, fallback: string): string {
  if (payload && typeof payload === "object") {
    const envelope = payload as ErrorEnvelope;
    const nested =
      envelope.error && typeof envelope.error === "object"
        ? envelope.error.message
        : typeof envelope.error === "string"
          ? envelope.error
          : undefined;
    const candidate = nested || envelope.message;
    if (typeof candidate === "string" && candidate.trim()) return candidate;
  }
  return fallback;
}

async function postJson(path: string, body: unknown): Promise<AuthOutcome> {
  let response: Response;
  try {
    response = await fetch(path, {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify(body),
    });
  } catch {
    return {
      ok: false,
      message: "Could not reach Breno. Check your connection and try again.",
    };
  }

  const payload = await response.json().catch(() => null);

  if (response.ok && (payload as { data?: { access_token?: string } })?.data?.access_token) {
    return {
      ok: true,
      accountType: (payload as { data?: { account_type?: string } }).data?.account_type,
    };
  }

  return {
    ok: false,
    message: messageFrom(
      payload,
      response.status === 401
        ? "That email and password combination was not recognised."
        : "Something went wrong. Please try again."
    ),
  };
}

export function login(email: string, password: string): Promise<AuthOutcome> {
  return postJson("/api/auth/login", { email, password });
}

export interface RegisterInput {
  name: string;
  email: string;
  password: string;
  accountType: string;
  organizationName?: string;
}

export function register(input: RegisterInput): Promise<AuthOutcome> {
  return postJson("/api/auth/register", {
    name: input.name,
    email: input.email,
    password: input.password,
    account_type: input.accountType,
    ...(input.organizationName ? { organization_name: input.organizationName } : {}),
  });
}

/**
 * Only same-origin absolute paths are allowed through — a value like
 * "//evil.example" or "https://evil.example" would otherwise turn the
 * ?redirect= parameter into an open redirect.
 */
function isSafeAppPath(value: string): boolean {
  return value.startsWith("/") && !value.startsWith("//") && !value.includes("\\");
}

/** Where to send the visitor once the session exists: the app, not the landing. */
export function destinationFor(
  accountType: string | undefined,
  requestedRedirect: string | null
): string {
  const home = accountType === "personal" ? "/library" : "/dashboard";
  const path =
    requestedRedirect && isSafeAppPath(requestedRedirect) ? requestedRedirect : home;
  return `${APP_URL}${path}`;
}
