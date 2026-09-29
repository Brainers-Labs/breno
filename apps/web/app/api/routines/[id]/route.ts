import { NextRequest } from 'next/server';
import { forward } from '@/lib/server/proxy';

type Params = { params: Promise<{ id: string }> };

export async function GET(request: NextRequest, props: Params) {
  const { id } = await props.params;
  return forward(request, `/routines/${encodeURIComponent(id)}`, 'GET', 'Failed to load the routine');
}

export async function PUT(request: NextRequest, props: Params) {
  const { id } = await props.params;
  return forward(request, `/routines/${encodeURIComponent(id)}`, 'PUT', 'Failed to save the routine');
}

export async function DELETE(request: NextRequest, props: Params) {
  const { id } = await props.params;
  return forward(request, `/routines/${encodeURIComponent(id)}`, 'DELETE', 'Failed to delete the routine');
}
