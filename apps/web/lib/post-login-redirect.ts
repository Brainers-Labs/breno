// Where to land after a sign-in that leaves the page (Google, GitHub, SSO).
// The login page receives ?redirect=/path?query (set by middleware); a
// password login uses it directly, but the provider round-trips lose it, so
// it is parked in sessionStorage for the callback page. Only same-origin
// relative paths are ever honored (no open redirect).

const KEY = 'post_login_redirect';

export function safeRedirectPath(value: string | null | undefined): string | null {
  if (!value || !value.startsWith('/') || value.startsWith('//') || value.startsWith('/\\')) return null;
  return value;
}

export function rememberPostLoginRedirect(): void {
  try {
    const target = safeRedirectPath(new URLSearchParams(window.location.search).get('redirect'));
    if (target) sessionStorage.setItem(KEY, target);
    else sessionStorage.removeItem(KEY);
  } catch {
    /* storage unavailable: fall back to the default landing page */
  }
}

export function takePostLoginRedirect(fallback: string): string {
  try {
    const target = safeRedirectPath(sessionStorage.getItem(KEY));
    sessionStorage.removeItem(KEY);
    return target || fallback;
  } catch {
    return fallback;
  }
}
