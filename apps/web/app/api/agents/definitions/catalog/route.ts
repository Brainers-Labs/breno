import { NextRequest } from 'next/server';
import { forward } from '@/lib/server/proxy';

export async function GET(request: NextRequest) {
  return forward(request, '/agents/definitions/catalog', 'GET', 'Failed to load the agent catalog');
}
