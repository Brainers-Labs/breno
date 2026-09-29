import { NextRequest } from 'next/server';
import { forward } from '@/lib/server/proxy';

export async function POST(request: NextRequest, props: { params: Promise<{ stepId: string }> }) {
  const { stepId } = await props.params;
  return forward(request, `/agents/workflows/steps/${stepId}/reject`, 'POST', 'Failed to reject the step');
}
