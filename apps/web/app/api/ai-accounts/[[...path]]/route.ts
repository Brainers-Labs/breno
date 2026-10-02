import { relayHandlers } from '@/lib/server/proxy-all';

// Relays /api/ai-accounts/** to the Go API's /ai-accounts/**.
export const { GET, POST, PUT, PATCH, DELETE } = relayHandlers('/ai-accounts');
