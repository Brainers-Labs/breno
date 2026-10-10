import { NextRequest } from 'next/server';
import { forward } from '@/lib/server/proxy';

export async function POST(request: NextRequest, props: { params: Promise<{ id: string }> }) {
  const { id } = await props.params;
  return forward(request, `/approvals/${id}/approve`, 'POST', 'Failed to record the decision');
}
