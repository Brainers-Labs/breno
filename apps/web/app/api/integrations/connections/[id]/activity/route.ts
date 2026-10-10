import { NextRequest } from 'next/server';
import { forward } from '@/lib/server/proxy';

// A connection's recent sync jobs, log lines and health.
export async function GET(request: NextRequest, props: { params: Promise<{ id: string }> }) {
  const { id } = await props.params;
  return forward(request, `/integrations/connections/${encodeURIComponent(id)}/activity`, 'GET', 'Could not load sync activity');
}
