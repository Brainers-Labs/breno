// Client-side auth state.
//
// The session token lives in an httpOnly `token` cookie set by the BFF login
// route and read server-side by middleware and the BFF proxies. It is
// deliberately NOT readable from JS (XSS hardening), so client components track
// "am I logged in?" via the stored user profile, not the token.

const USER_STORAGE_KEY = 'cb_user';

export interface AuthUser {
  id: string;
  email: string;
  name: string;
  role: string;
  account_type?: string;
  plan?: string;
  // Gates the post-registration feature tour — undefined/false shows it.
  onboarding_completed?: boolean;
  // Gates the separate library-item (card detail page) tour — independent
  // of onboarding_completed.
  card_tour_completed?: boolean;
  // Drives the persistent "verify your email" reminder banner — undefined
  // is treated as verified (fail open) so a stale/older stored profile never
  // wrongly nags an already-verified user.
  email_verified?: boolean;
}

export function getStoredUser(): AuthUser | null {
  if (typeof window === 'undefined') return null;
  try {
    const raw = localStorage.getItem(USER_STORAGE_KEY);
    return raw ? JSON.parse(raw) : null;
  } catch {
    return null;
  }
}

export function storeUser(user: AuthUser): void {
  localStorage.setItem(USER_STORAGE_KEY, JSON.stringify(user));
}

export function clearUser(): void {
  localStorage.removeItem(USER_STORAGE_KEY);
}
