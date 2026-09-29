import { NextRequest } from 'next/server';
import { forward } from '@/lib/server/proxy';

export async function POST(request: NextRequest) {
  return forward(request, '/actions/prepare', 'POST', 'Failed to prepare action');
}
