import { relayHandlers } from '@/lib/server/proxy-all';

// Relays /api/requests/** to the Go API's /requests/**.
export const { GET, POST, PUT, PATCH, DELETE } = relayHandlers('/requests');
