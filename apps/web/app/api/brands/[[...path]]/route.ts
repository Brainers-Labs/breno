import { relayHandlers } from '@/lib/server/proxy-all';

// Relays /api/brands/** to the Go API's /brands/**.
export const { GET, POST, PUT, PATCH, DELETE } = relayHandlers('/brands');
