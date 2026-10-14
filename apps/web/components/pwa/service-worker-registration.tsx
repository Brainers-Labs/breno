'use client';

import { useEffect } from 'react';

// Registers public/sw.js on mount. Silent no-op in unsupported browsers or
// during local dev over plain HTTP (service workers require a secure
// context — https or localhost — which the dev server already satisfies).
export function ServiceWorkerRegistration() {
  useEffect(() => {
    if (typeof window === 'undefined' || !('serviceWorker' in navigator)) return;
    // The worker caches /_next/static cache-first, which is only safe for a
    // production build's hashed files. In dev it serves stale bundles.
    if (process.env.NODE_ENV !== 'production') {
      navigator.serviceWorker.getRegistrations().then((rs) => rs.forEach((r) => r.unregister()));
      return;
    }
    navigator.serviceWorker.register('/sw.js').catch(() => {
      // Best-effort — a failed registration should never block the app.
    });
  }, []);

  return null;
}
export default ServiceWorkerRegistration;
