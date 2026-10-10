import { relayHandlers } from '@/lib/server/proxy-all';

// Relays /api/artifacts/** to the Go API's /artifacts/**.
export const { GET, POST, PUT, PATCH, DELETE } = relayHandlers('/artifacts');
