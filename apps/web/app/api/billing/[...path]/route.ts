import { relayHandlers } from '@/lib/server/proxy-all';

// Relays /api/billing/** (settings, auto top-up, card, invoices, usage).
export const { GET, POST, PUT, PATCH, DELETE } = relayHandlers('/billing');
