'use client';

import { useEffect } from 'react';

// Registers public/sw.js on mount. Silent no-op in unsupported browsers or
// during local dev over plain HTTP (service workers require a secure
// context — https or localhost — which the dev server already satisfies).
export function ServiceWorkerRegistration() {
  useEffect(() => {
    if (typeof window === 'undefined' || !('serviceWorker' in navigator)) return;
    navigator.serviceWorker.register('/sw.js').catch(() => {
      // Best-effort — a failed registration should never block the app.
    });
  }, []);

  return null;
}
export default ServiceWorkerRegistration;
