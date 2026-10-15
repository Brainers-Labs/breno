import { NextRequest, NextResponse } from "next/server";
import { SESSION_COOKIE, apiUrl, clientHeaders } from "@/lib/server/api";

// A thin relay for the portal's own client components (live refresh, actions).
// Only the portal's origin can call it, and every call carries the administrator's
// session as a bearer token that the API checks again.
async function handle(req: NextRequest, { params }: { params: Promise<{ path: string[] }> }) {
  const { path } = await params;
  const token = req.cookies.get(SESSION_COOKIE)?.value;
  if (!token) return NextResponse.json({ success: false, error: { code: "UNAUTHORIZED", message: "sign in required" } }, { status: 401 });
  const hasBody = req.method !== "GET" && req.method !== "HEAD";
  const res = await fetch(apiUrl(`/${path.join("/")}${req.nextUrl.search}`), {
    method: req.method,
    headers: { ...(await clientHeaders()), Authorization: `Bearer ${token}` },
    body: hasBody ? await req.text() : undefined,
    cache: "no-store",
  }).catch(() => null);
  if (!res) return NextResponse.json({ success: false, error: { code: "UNREACHABLE", message: "The API is not reachable from the portal." } }, { status: 502 });
  const out = new NextResponse(await res.text(), { status: res.status, headers: { "Content-Type": "application/json" } });
  if (res.status === 401) out.cookies.delete(SESSION_COOKIE);
  return out;
}

export { handle as GET, handle as POST };
