import { NextRequest } from 'next/server';
import { forward } from '@/lib/server/proxy';

// A native connector's sync health (read-only; any member).
export async function GET(request: NextRequest, props: { params: Promise<{ id: string }> }) {
  const { id } = await props.params;
  return forward(request, `/connectors/${encodeURIComponent(id)}/health`, 'GET', 'Could not load sync health');
}
