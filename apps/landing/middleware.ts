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
  if (!token) return NextResponse.next();

  const edition = request.cookies.get("sirmx_edition")?.value;
  const home = edition === "personal" ? "/library" : "/dashboard";

  const appUrl = (process.env.NEXT_PUBLIC_APP_URL || "http://localhost:3000").replace(
    /\/+$/,
    ""
  );

  return NextResponse.redirect(new URL(`${appUrl}${home}`));
}

export const config = {
  matcher: ["/login", "/register"],
};
