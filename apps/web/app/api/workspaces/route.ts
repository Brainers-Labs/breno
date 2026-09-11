import { NextRequest, NextResponse } from 'next/server';

import { backendUrl, authHeaders } from '@/lib/server/backend';

// GET /api/workspaces — workspace vocabulary alias over /organizations.
// Frontend should use this going forward (arch §7.3 rename at interface).
// Backend still serves /organizations; proxy tries /workspaces first, falls back.
export async function GET(request: NextRequest) {
  try {
    // Prefer workspace endpoint if backend exposes it, else fall back.
    let response = await fetch(backendUrl('/workspaces/'), {
      method: 'GET',
      headers: authHeaders(request),
    });
    if (response.status === 404) {
      response = await fetch(backendUrl('/organizations/'), {
        method: 'GET',
        headers: authHeaders(request),
      });
    }
    const data = await response.json();
    // Normalize to workspace shape so the switcher can consume either.
    if (data.data?.organizations && !data.data?.workspaces) {
      data.data.workspaces = data.data.organizations.map((o: any) => ({
        workspace_id: o.org_id,
        org_id: o.org_id,
        name: o.name,
        account_type: o.account_type,
        type: o.account_type,
        plan: o.plan,
        role: o.role,
        is_active: o.is_active,
      }));
    }
    return NextResponse.json(data, { status: response.status });
  } catch {
    return NextResponse.json(
      { success: false, error: { code: 'PROXY_ERROR', message: 'Failed to list workspaces' } },
      { status: 502 }
    );
  }
}
