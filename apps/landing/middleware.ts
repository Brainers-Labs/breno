import { NextResponse, type NextRequest } from "next/server";

/**
 * The landing site is public — there is nothing here to gate. The only job
 * middleware has is the inverse: a visitor who already holds a session should
 * not be shown a sign-in form, so /login and /register hand them straight to
 * the app.
 *
 * The edition cookie decides which home to hand them to, matching the app's own
 * middleware so both agree on where "home" is.
 */
export function middleware(request: NextRequest) {
  const token = request.cookies.get("token")?.value;
  const appUrl = (
    process.env.NEXT_PUBLIC_APP_URL ||
    (process.env.NODE_ENV === "production" ? "https://app.breno.ng" : "http://localhost:3002")
  ).replace(/\/+$/, "");

  if (token) {
    const edition = request.cookies.get("sirmx_edition")?.value;
    const home = edition === "personal" ? "/library" : "/dashboard";
    return NextResponse.redirect(new URL(`${appUrl}${home}`));
  }

  const { pathname, search } = request.nextUrl;
  const target = pathname.startsWith("/register") ? "/register" : "/login";
  return NextResponse.redirect(new URL(`${appUrl}${target}${search}`));
}

export const config = {
  matcher: ["/login", "/register"],
};
