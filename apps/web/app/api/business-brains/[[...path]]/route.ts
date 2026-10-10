import { relayHandlers } from '@/lib/server/proxy-all';

// Relays /api/business-brains/** to the Go API's /business-brains/**.
export const { GET, POST, PUT, PATCH, DELETE } = relayHandlers('/business-brains');
