import { relayHandlers } from '@/lib/server/proxy-all';

export const { GET, POST, PUT, PATCH, DELETE } = relayHandlers('/skills/toolkits');
