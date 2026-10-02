import { relayHandlers } from '@/lib/server/proxy-all';

// Relays /api/security/** to the Go API's /security/**.
export const { GET, POST, PUT, PATCH, DELETE } = relayHandlers('/security');
