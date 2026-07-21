import { NextRequest, NextResponse } from 'next/server'

import { API_ORIGIN as API_BASE, authHeaders } from '@/lib/server/backend';

type RouteContext = { params: Promise<{ provider: string }> }

// The browser navigates here directly (window.location.assign, not fetch) —
// this has to be a real page navigation since it ends with the user on the
// provider's own consent screen. We relay it server-side so the session
// cookie (never readable by client JS) can be turned into the Authorization
// header the Go API's Authenticate middleware expects.
export async function GET(req: NextRequest, ctx: RouteContext) {
  const { provider } = await ctx.params
  const res = await fetch(`${API_BASE}/api/v1/connectors/oauth/${provider}/authorize`, {
    headers: authHeaders(req),
    redirect: 'manual',
  })

  const location = res.headers.get('location')
  if (!location) {
    // The backend answered with an error (401 unauthenticated, 503 not
    // configured) instead of a redirect — surface it as JSON so the button
    // that triggered this can show a real message instead of navigating to
    // a blank error page.
    const data = await res.json().catch(() => ({ success: false, error: 'OAuth authorize failed' }))
    return NextResponse.json(data, { status: res.status })
  }
  return NextResponse.redirect(location)
}
