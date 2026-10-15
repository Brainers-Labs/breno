import "server-only";
import { cookies, headers } from "next/headers";
import { redirect } from "next/navigation";

export const SESSION_COOKIE = "breno_admin";
export const CHALLENGE_COOKIE = "breno_admin_ch";

// The Go API's origin: server-side only, so it never reaches a browser.
const ORIGIN = (process.env.ADMIN_API_URL || process.env.NEXT_PUBLIC_API_URL || "http://localhost:8080")
  .trim()
  .replace(/\/+$/, "")
  .replace(/\/api\/v1$/, "");

export function apiUrl(path: string): string {
  return `${ORIGIN}/api/v1/platform-admin${path}`;
}

export type ApiResult<T> = { ok: true; data: T } | { ok: false; status: number; code: string; message: string };

export async function clientHeaders(): Promise<Record<string, string>> {
  const h = await headers();
  const ip = h.get("x-forwarded-for") || h.get("x-real-ip") || "";
  return { "Content-Type": "application/json", ...(ip ? { "X-Forwarded-For": ip } : {}) };
}

/** Call the API as the signed-in administrator. */
export async function api<T>(path: string, init: { method?: string; body?: unknown } = {}): Promise<ApiResult<T>> {
  const token = (await cookies()).get(SESSION_COOKIE)?.value;
  try {
    const res = await fetch(apiUrl(path), {
      method: init.method ?? "GET",
      headers: { ...(await clientHeaders()), ...(token ? { Authorization: `Bearer ${token}` } : {}) },
      body: init.body === undefined ? undefined : JSON.stringify(init.body),
      cache: "no-store",
    });
    const json = await res.json().catch(() => null);
    if (res.ok && json && json.success !== false) return { ok: true, data: (json.data ?? json) as T };
    return { ok: false, status: res.status, code: json?.error?.code ?? "ERROR", message: json?.error?.message ?? `Request failed (${res.status})` };
  } catch {
    return { ok: false, status: 502, code: "UNREACHABLE", message: "The API is not reachable from the portal." };
  }
}

/** Like api(), for pages: signed-out and must-change-password send the visitor where they belong. */
export async function page<T>(path: string): Promise<ApiResult<T>> {
  const r = await api<T>(path);
  if (!r.ok) {
    if (r.status === 401) redirect("/login");
    if (r.code === "PASSWORD_CHANGE_REQUIRED") redirect("/account?must=1");
  }
  return r;
}
