import { NextRequest } from 'next/server';
import { forward } from '@/lib/server/proxy';

// Actions in the caller's active workspace.
export async function GET(request: NextRequest) {
  return forward(request, '/actions/', 'GET', 'Failed to load actions');
}
