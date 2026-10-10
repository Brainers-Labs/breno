import { NextRequest, NextResponse } from 'next/server';

import { backendUrl, authHeaders } from '@/lib/server/backend';

// POST /api/knowledge/imports — upload an archive and queue the job that reads
// it. The answer is a job the caller polls, not knowledge: reading a vault takes
// longer than a request may.
//
// The body is piped rather than buffered. An Obsidian vault or a Notion export
// can be most of a gigabyte (the API caps one at 1 GiB), and holding that in the
// BFF to hand it on is the failure the job queue exists to avoid. That is also
// why the incoming Content-Type goes through untouched: it carries the multipart
// boundary, and a boundary of our own would not match the bytes.
//
// `format` and `filename` travel as query parameters rather than as extra
// multipart parts. The API reads a metadata part only if it arrives before the
// file, and a person's choice of format being silently ignored because their
// browser happened to put the file first is not a failure worth risking.
export async function POST(request: NextRequest) {
  // Checked here as well as at the API, so a signed-out caller is told before a
  // gigabyte goes over the wire rather than after.
  if (!request.cookies.get('token')?.value) {
    return NextResponse.json(
      { success: false, error: { code: 'UNAUTHORIZED', message: 'Sign in to import knowledge.' } },
      { status: 401 }
    );
  }
  const body = request.body;
  if (!body) {
    return NextResponse.json(
      { success: false, error: { code: 'INVALID_REQUEST', message: 'The upload was empty.' } },
      { status: 400 }
    );
  }

  const params = new URLSearchParams();
  for (const key of ['format', 'filename']) {
    const value = request.nextUrl.searchParams.get(key);
    if (value) params.set(key, value);
  }
  const query = params.toString();

  // authHeaders carries the session and the workspace; its JSON Content-Type is
  // the one thing that must not be forwarded here, since it would drop the
  // boundary the multipart body is framed with.
  const headers = authHeaders(request);
  headers['Content-Type'] = request.headers.get('content-type') || 'application/octet-stream';

  try {
    const response = await fetch(backendUrl(`/knowledge/imports${query ? `?${query}` : ''}`), {
      method: 'POST',
      headers,
      body,
      // Node's fetch requires this whenever the body is a stream.
      duplex: 'half',
      cache: 'no-store',
    } as RequestInit & { duplex: 'half' });
    const data = await response.json().catch(() => ({}));
    return NextResponse.json(data, { status: response.status });
  } catch {
    return NextResponse.json(
      { success: false, error: { code: 'PROXY_ERROR', message: 'Failed to start the import' } },
      { status: 502 }
    );
  }
}

// GET /api/knowledge/imports — the caller's jobs, newest first.
// ?scope=workspace additionally returns other members' imports, for a workspace
// manager.
export async function GET(request: NextRequest) {
  try {
    const all = request.nextUrl.searchParams.get('scope') === 'workspace' ? '?scope=workspace' : '';
    const response = await fetch(backendUrl(`/knowledge/imports${all}`), {
      headers: authHeaders(request),
      cache: 'no-store',
    });
    const data = await response.json().catch(() => ({}));
    return NextResponse.json(data, { status: response.status });
  } catch {
    return NextResponse.json(
      { success: false, error: { code: 'PROXY_ERROR', message: 'Failed to load imports' } },
      { status: 502 }
    );
  }
}
