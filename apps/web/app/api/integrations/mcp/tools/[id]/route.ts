import { NextRequest } from 'next/server';
import { forward } from '@/lib/server/proxy';

export async function PATCH(request: NextRequest, props: { params: Promise<{ id: string }> }) {
  const { id } = await props.params;
  return forward(request, `/integrations/mcp/tools/${encodeURIComponent(id)}`, 'PATCH', 'Failed to update the tool');
}
