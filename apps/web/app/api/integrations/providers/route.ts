import { NextRequest } from 'next/server';
import { relay } from '@/lib/server/proxy-all';

export async function GET(request: NextRequest) {
  return relay(request, '/integrations/providers', [], 'GET');
}
