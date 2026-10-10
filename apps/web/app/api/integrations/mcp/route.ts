import { NextRequest } from 'next/server';
import { forward } from '@/lib/server/proxy';

export async function GET(request: NextRequest) {
  return forward(request, '/integrations/mcp', 'GET', 'Failed to load MCP servers');
}
