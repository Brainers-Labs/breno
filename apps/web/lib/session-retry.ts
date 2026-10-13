// The auth provider renews the session on every page mount, and a renewal
// rotates the session: a data request that was already in flight with the old
// token reaches the API after it was revoked and gets 401 SESSION_REVOKED.
// The cookies the renewal set are valid, so the same request simply works if
// it is sent again once the renewal has finished.
//
// This retries a GET to our own /api/ routes exactly once, and only for that
// specific answer. A session that really is gone fails the retry the same way
// and is returned unchanged, so nothing is hidden.

let installed = false;

export function installSessionRetry(settled: () => Promise<unknown>): void {
  if (installed || typeof window === 'undefined') return;
  installed = true;
  const original = window.fetch.bind(window);

  window.fetch = async (input: RequestInfo | URL, init?: RequestInit) => {
    const res = await original(input, init);
    if (res.status !== 401) return res;

    const url = typeof input === 'string' ? input : input instanceof URL ? input.href : input.url;
    const method = (init?.method || (typeof input === 'object' && 'method' in input ? input.method : 'GET')).toUpperCase();
    const path = new URL(url, window.location.origin);
    if (method !== 'GET' || path.origin !== window.location.origin) return res;
    if (!path.pathname.startsWith('/api/') || path.pathname.startsWith('/api/auth/')) return res;

    const body = await res.clone().json().catch(() => null);
    if (body?.error?.code !== 'SESSION_REVOKED') return res;

    // Give a renewal that has only just started time to register itself.
    await new Promise((r) => setTimeout(r, 300));
    await settled().catch(() => undefined);
    return original(input, init);
  };
}
