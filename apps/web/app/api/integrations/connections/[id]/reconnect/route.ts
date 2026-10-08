import { NextRequest } from 'next/server';
import { forward } from '@/lib/server/proxy';

// Re-authorize an existing connection in place (same Nango connection id,
// same Breno row).
export async function POST(request: NextRequest, props: { params: Promise<{ id: string }> }) {
  const { id } = await props.params;
  return forward(request, `/integrations/connections/${encodeURIComponent(id)}/reconnect`, 'POST', 'Could not start reconnecting');
}
