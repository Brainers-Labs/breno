import { NextRequest } from 'next/server';
import { relayMultipart } from '@/lib/server/multipart';

export async function POST(request: NextRequest) {
  return relayMultipart(request, '/photo/describe', 'Failed to read the photo');
}
