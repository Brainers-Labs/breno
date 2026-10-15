import { NextRequest, NextResponse } from "next/server";

import { backendUrl } from "@/lib/server/backend";

/**
 * `POST /api/ask-breno`: the Ask Breno chat's endpoint on this origin. It relays the
 * conversation to the API's public Ask Breno route and forwards the visitor's address,
 * so the API's own per-address limit sees the visitor and not this server. The API
 * answers from Breno's documentation; when it cannot (no model, a limit), its refusal
 * is passed through unchanged and the chat shows it.
 */
export const runtime = "nodejs";

export async function POST(req: NextRequest) {
  const ip = req.headers.get("x-forwarded-for")?.split(",")[0]?.trim() || req.headers.get("x-real-ip") || "";
  try {
    const res = await fetch(backendUrl("/public/ask-breno"), {
      method: "POST",
      headers: { "Content-Type": "application/json", ...(ip ? { "X-Forwarded-For": ip } : {}) },
      body: await req.text(),
      cache: "no-store",
      signal: AbortSignal.timeout(45_000),
    });
    return new NextResponse(await res.text(), { status: res.status, headers: { "Content-Type": "application/json" } });
  } catch {
    return NextResponse.json(
      { success: false, error: { code: "ASK_BRENO_UNREACHABLE", message: "Ask Breno could not be reached. The documentation is at /docs, or write to contact@breno.ng." } },
      { status: 502 },
    );
  }
}
