import { NextRequest } from 'next/server';
import { forward } from '@/lib/server/proxy';

type Ctx = { params: Promise<{ id: string }> };

export async function GET(request: NextRequest, props: Ctx) {
  const { id } = await props.params;
  return forward(request, `/agents/definitions/${id}`, 'GET', 'Failed to load agent');
}

export async function PUT(request: NextRequest, props: Ctx) {
  const { id } = await props.params;
  return forward(request, `/agents/definitions/${id}`, 'PUT', 'Failed to save agent');
}

export async function DELETE(request: NextRequest, props: Ctx) {
  const { id } = await props.params;
  return forward(request, `/agents/definitions/${id}`, 'DELETE', 'Failed to archive agent');
}
