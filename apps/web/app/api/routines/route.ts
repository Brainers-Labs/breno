import { NextRequest } from 'next/server';
import { forward } from '@/lib/server/proxy';

export async function GET(request: NextRequest) {
  return forward(request, '/routines', 'GET', 'Failed to load routines');
}

export async function POST(request: NextRequest) {
  return forward(request, '/routines', 'POST', 'Failed to create the routine');
}
