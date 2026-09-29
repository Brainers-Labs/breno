import { NextRequest } from 'next/server';
import { forward } from '@/lib/server/proxy';

export async function GET(request: NextRequest) {
  if (request.nextUrl.searchParams.get('include_archived') === 'true') {
    return forward(request, '/skills?include_archived=true', 'GET', 'Failed to load skills');
  }
  return forward(request, '/skills', 'GET', 'Failed to load skills');
}

export async function POST(request: NextRequest) {
  return forward(request, '/skills', 'POST', 'Failed to save the draft');
}
