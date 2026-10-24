import { NextResponse } from "next/server";
import type { NextRequest } from "next/server";

const PUBLIC_ROUTES = [
  "/",
  "/login",
  "/register",
  "/forgot-password",
  "/reset-password",
  "/verify-email",
  // Demo access links: the token in the URL is the credential.
  "/demo-access",
  "/oidc/callback",
  "/google/callback",
  "/github/callback",
  // Share Challenge — anyone with the link takes the quiz, no session needed.
  "/quiz",
  // Library item share links (item 8) — same no-session-needed shape.
  "/library/shared",
  // Shared artifacts: the unguessable link is the access control.
  "/a/",
  // The legal documents. A policy only signed-in users can read is not a
  // policy — the person who needs it most is the one deciding whether to sign
  // up. Linked from the /login and /register footers, and from each other.
  // apps/landing is a separate app and does not link them; /privacy, /terms
  // and /cookies are routes of this one.
  "/privacy",
  "/terms",
  "/cookies"
];

export function middleware(request: NextRequest) {
  const { pathname } = request.nextUrl;
  const token = request.cookies.get("token")?.value;
  // One product: every workspace lands on the same home.
  const home = "/home";

  // Root "/" always immediately routes: to home if logged in, to /login if not.
  if (pathname === "/") {
    if (token) {
      return NextResponse.redirect(new URL(home, request.url));
    }
    return NextResponse.redirect(new URL("/login", request.url));
  }

  // "/" was handled above; remaining public routes match by prefix.
  const isPublic = PUBLIC_ROUTES.some((route) =>
    route === "/" ? false : pathname.startsWith(route)
  );
  const isAuthRoute = pathname.startsWith("/login") || pathname.startsWith("/register") || pathname.startsWith("/forgot-password") || pathname.startsWith("/reset-password");

  if (!token && !isPublic) {
    const loginUrl = new URL("/login", request.url);
    // Keep the query: the OAuth consent page (/oauth/consent?request=…) and
    // other deep links must come back intact after sign-in.
    loginUrl.searchParams.set("redirect", pathname + request.nextUrl.search);
    return NextResponse.redirect(loginUrl);
  }

  // The personal home was renamed /cards → /library; keep old bookmarks and
  // shared links working.
  if (pathname === "/cards" || pathname.startsWith("/cards/")) {
    const renamed = request.nextUrl.clone();
    renamed.pathname = pathname.replace(/^\/cards/, "/library");
    return NextResponse.redirect(renamed, 308);
  }

  if (token && isAuthRoute) {
    return NextResponse.redirect(new URL(home, request.url));
  }

  return NextResponse.next();
}

export const config = {
  matcher: [
    // Files served straight from /public are excluded by extension. They are not
    // routes, and matching them sent every logged-out request for an image,
    // font or video to /login — which blanked the landing page's own hero,
    // backgrounds and typeface for exactly the visitors it exists to convince.
    // _next/static only covers the build output, not /public.
    //
    // PWA infrastructure (manifest.webmanifest, sw.js, offline.html) is
    // named explicitly rather than broadly allowlisting .js/.html by
    // extension — a browser fetches these before/without any login, so
    // gating them behind auth breaks installability and service-worker
    // registration entirely for a logged-out visitor.
    "/((?!api|_next/static|_next/image|favicon.ico|manifest\\.webmanifest|sw\\.js|offline\\.html|.*\\.(?:png|jpg|jpeg|gif|svg|webp|ico|avif|webm|mp4|ttf|otf|woff|woff2|txt|xml|css|js|map)$).*)",
  ],
};
