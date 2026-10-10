import { NextRequest } from 'next/server';
import { forward } from '@/lib/server/proxy';

export async function POST(request: NextRequest, props: { params: Promise<{ id: string }> }) {
  const { id } = await props.params;
  return forward(request, `/integrations/connections/${encodeURIComponent(id)}/sync-now`, 'POST', 'Failed to start the sync');
}
