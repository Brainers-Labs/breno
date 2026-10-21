import { NextResponse, type NextRequest } from "next/server";

export const SESSION_COOKIE = "breno_admin";

// Everything except the sign-in page and its own API needs the session cookie.
// This only keeps signed-out visitors off the pages; the API checks the token
// on every call, so a forged cookie opens nothing.
export function middleware(req: NextRequest) {
  const { pathname } = req.nextUrl;
  // /brand/ is the three public logo files, which the sign-in page and the browser tab need before there is a session.
  const open = pathname === "/login" || pathname.startsWith("/api/auth/") || pathname === "/robots.txt" || pathname.startsWith("/brand/");
  if (open || req.cookies.get(SESSION_COOKIE)?.value) return NextResponse.next();
  if (pathname.startsWith("/api/")) {
    return NextResponse.json({ success: false, error: { code: "UNAUTHORIZED", message: "sign in required" } }, { status: 401 });
  }
  const url = req.nextUrl.clone();
  url.pathname = "/login";
  url.search = "";
  return NextResponse.redirect(url);
}

export const config = { matcher: ["/((?!_next/static|_next/image|favicon.ico).*)"] };
