import { NextRequest } from 'next/server';
import { forward } from '@/lib/server/proxy';

export async function POST(request: NextRequest) {
  return forward(request, '/integrations/sync', 'POST', 'Failed to refresh connections');
}
