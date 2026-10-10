import { NextRequest } from 'next/server';
import { forward } from '@/lib/server/proxy';

export async function GET(request: NextRequest) {
  return forward(request, '/agents/definitions/', 'GET', 'Failed to load agents');
}

export async function POST(request: NextRequest) {
  return forward(request, '/agents/definitions/', 'POST', 'Failed to create agent');
}
