import { relayHandlers } from '@/lib/server/proxy-all';

// Relays /api/team/** to the Go API's /team/**.
export const { GET, POST, PUT, PATCH, DELETE } = relayHandlers('/team');
