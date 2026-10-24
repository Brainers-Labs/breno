// Client-side auth state.
//
// The session token lives in an httpOnly `token` cookie set by the BFF login
// route and read server-side by middleware and the BFF proxies. It is
// deliberately NOT readable from JS (XSS hardening), so client components track
// "am I logged in?" via the stored user profile, not the token.

const USER_STORAGE_KEY = 'cb_user';

/** A member's role in the active workspace. */
export type WorkspaceRole = 'owner' | 'super_admin' | 'admin' | 'member' | 'viewer';

/** One plan ladder: a workspace starts Solo and grows. */
export type Plan = 'solo' | 'team' | 'organization' | 'enterprise';

export interface AuthUser {
  id: string;
  email: string;
  name: string;
  /** Role in the active workspace. */
  role: WorkspaceRole | string;
  plan?: Plan | string;
  // Gates the post-registration feature tour — undefined/false shows it.
  onboarding_completed?: boolean;
  // True for a visitor opened through a sandbox demo link: the workspace is a
  // disposable copy, erased when they log out. Set only from the server's reply.
  demo_sandbox?: boolean;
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

/** Owners, super admins and admins manage the workspace (members, integrations, audit). */
export function isWorkspaceAdmin(user: Pick<AuthUser, 'role'> | null | undefined): boolean {
  return user?.role === 'owner' || user?.role === 'super_admin' || user?.role === 'admin';
}

/** Viewers can read and ask, but not change anything. */
export function isReadOnly(user: Pick<AuthUser, 'role'> | null | undefined): boolean {
  return user?.role === 'viewer';
}
