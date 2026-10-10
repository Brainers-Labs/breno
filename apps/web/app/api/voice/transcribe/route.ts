import { NextRequest } from 'next/server';
import { relayMultipart } from '@/lib/server/multipart';

export async function POST(request: NextRequest) {
  return relayMultipart(request, '/voice/transcribe', 'Failed to transcribe the recording');
}
