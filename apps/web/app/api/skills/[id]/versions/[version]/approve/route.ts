import { NextRequest } from 'next/server';
import { forward } from '@/lib/server/proxy';

export async function POST(request: NextRequest, props: { params: Promise<{ id: string; version: string }> }) {
  const { id, version } = await props.params;
  return forward(request, `/skills/${encodeURIComponent(id)}/versions/${encodeURIComponent(version)}/approve`, 'POST', 'That did not save');
}
