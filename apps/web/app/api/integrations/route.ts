import { NextRequest } from 'next/server';
import { forward } from '@/lib/server/proxy';

export async function GET(request: NextRequest) {
  return forward(request, '/integrations', 'GET', 'Failed to load integrations');
}
