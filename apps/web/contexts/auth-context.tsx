'use client';

import { installSessionRetry } from '@/lib/session-retry';
import React, { createContext, useContext, useState, useEffect, useCallback, startTransition, ReactNode } from 'react';
import { useRouter } from 'next/navigation';
import { AuthUser, getStoredUser, storeUser, clearUser } from '@/lib/auth';

interface AuthContextType {
  user: AuthUser | null;
  loading: boolean;
  login: (email: string, password: string) => Promise<{ success: boolean; error?: string; mfaToken?: string }>;
  // Finish a two-factor sign-in started by login (which returned mfaToken).
  verifyMFA: (mfaToken: string, code: string, email: string) => Promise<{ success: boolean; error?: string }>;
  register: (name: string, email: string, password: string, workspaceName?: string, plan?: string) => Promise<{ success: boolean; home?: string; error?: string }>;
  logout: () => Promise<void>;
  // Merge a change (e.g. an updated display name) into the current user and
  // persist it, so surfaces reading `user` — sidebar, header, reload — reflect
  // the edit immediately instead of showing the stale login-time snapshot.
  updateUser: (patch: Partial<AuthUser>) => void;
  // Establish a brand-new session (OAuth/OIDC callbacks): unlike updateUser,
  // this works from a logged-out (null) state, and syncs both localStorage
  // and this context's in-memory user in one call.
  setSessionUser: (user: AuthUser) => void;
  // Switch the active workspace (re-mints the session) or create a new one
  // and switch into it. Both return the home path to navigate to.
  switchOrg: (orgId: string) => Promise<{ success: boolean; home?: string; error?: string }>;
  createOrg: (name: string, plan?: string) => Promise<{ success: boolean; home?: string; error?: string }>;
  isAuthenticated: boolean;
}

const AuthContext = createContext<AuthContextType | undefined>(undefined);

// One product: every workspace lands on the same home.
const HOME_PATH = '/home';

// Session-mutating requests must not overlap. The silent refresh ROTATES the
// refresh token and re-sets the session cookies; if one is in flight while a
// switch/create re-mints the session for another org, the stale refresh
// response lands last and clobbers the new cookies (observed live: creating an
// org sometimes bounced straight back to the personal home, or force-logged
// out with "session expired" when two rotations raced). Serializing every
// session-mutating call through one chain removes the race within a tab.
let sessionOpChain: Promise<unknown> = Promise.resolve();
// Installed at module load, not in an effect: a page's own data fetch runs
// before this provider's effects do, and it is that fetch that can be revoked.
installSessionRetry(() => sessionOpChain);
function enqueueSessionOp<T>(op: () => Promise<T>): Promise<T> {
  const run = sessionOpChain.then(op, op);
  // Keep the chain alive regardless of individual op failures.
  sessionOpChain = run.catch(() => undefined);
  return run;
}

// Once a switch/create has re-minted the session, the caller always follows
// with a full-page navigation. A refresh that slips in between rotates the
// brand-new token, and the unload can orphan its response — the browser then
// holds a token the backend just revoked, and the next page 401s straight to
// "session expired". After a successful handoff, refreshes stand down; the
// flag dies with the page.
let sessionHandoffInProgress = false;

const SESSION_TIME_KEY = 'breno_session_time';

export function markSessionFresh(): void {
  try {
    sessionStorage.setItem(SESSION_TIME_KEY, String(Date.now()));
  } catch {
    /* ignore */
  }
}

function isSessionFresh(): boolean {
  try {
    const raw = sessionStorage.getItem(SESSION_TIME_KEY);
    if (!raw) return false;
    const elapsed = Date.now() - Number(raw);
    // Fresh if created or rotated within the last 5 minutes (access token hard expires at 15m)
    return elapsed >= 0 && elapsed < 5 * 60 * 1000;
  } catch {
    return false;
  }
}

export function AuthProvider({ children }: { children: ReactNode }) {
  const [user, setUser] = useState<AuthUser | null>(null);
  const [loading, setLoading] = useState(true);
  const router = useRouter();

  useEffect(() => {
    // The token cookie is httpOnly (unreadable from JS); the stored profile is
    // our client-side signal that a session exists. The server (middleware +
    // BFF) enforces the actual token on every request.
    //
    // startTransition: this fires right after the shell hydrates, while the
    // page content may still be streaming into its Suspense boundary. A sync
    // update above a pending boundary makes React abandon the dehydrated
    // server tree and client-render it (briefly showing two copies of the
    // page); a transition lets React keep waiting and adopt the server HTML.
    startTransition(() => {
      setUser(getStoredUser());
      setLoading(false);
    });
  }, []);

  // Silent refresh: the access token hard-expires at 15 minutes, so an active
  // session renews it every 10 via the refresh cookie. A 401 means the
  // backend session was revoked/expired — drop the client session so the
  // middleware redirects to login instead of every call failing.
  useEffect(() => {
    if (!user) return;
    const refresh = () => enqueueSessionOp(async () => {
      if (sessionHandoffInProgress) return;
      if (isSessionFresh()) return;
      try {
        const res = await fetch('/api/auth/refresh', { method: 'POST' });
        if (res.status === 401) {
          if (sessionHandoffInProgress) return;
          // Session is gone server-side. Clear the stale cookie too, then
          // send the user to login — middleware only guards hard loads, so
          // without this an open tab dies quietly into dashes.
          try { await fetch('/api/auth/logout', { method: 'POST' }); } catch { /* best effort */ }
          clearUser();
          // Root-provider setState must be a transition (React 19.2 reveal
          // race): a sync set here can cancel the very navigation we issue.
          startTransition(() => setUser(null));
          router.replace('/login?reason=session-expired');
        } else if (res.ok) {
          markSessionFresh();
        }
      } catch {
        // transient network failure — keep the session, retry next tick
      }
    });
    if (!isSessionFresh()) {
      refresh();
    }
    const timer = setInterval(refresh, 10 * 60 * 1000);
    // Re-check when the tab regains focus: laptops sleep, meetings run long.
    const onFocus = () => { refresh(); };
    window.addEventListener('focus', onFocus);
    return () => {
      clearInterval(timer);
      window.removeEventListener('focus', onFocus);
    };
  }, [user, router]);

  // Map a backend session payload to the client display profile and persist
  // it. The login/register payloads return role at the top level
  // (data.data.role) with no nested user object, so the role fallback must
  // read data.data.role — reading only data.data.user?.role would drop every
  // owner/admin to 'member' and hide the Workspace hub.
  const applySession = useCallback((sessionData: any, email: string) => {
    markSessionFresh();
    const authUser: AuthUser = {
      id: sessionData.user?.id || sessionData.id || '',
      email: sessionData.user?.email || email,
      name: sessionData.user?.name || sessionData.user?.email || email,
      // Least privilege when a session payload is somehow ambiguous.
      role: sessionData.user?.role || sessionData.role || 'member',
      plan: sessionData.user?.plan || sessionData.plan || 'solo',
      onboarding_completed: sessionData.user?.onboarding_completed ?? sessionData.onboarding_completed ?? false,
      card_tour_completed: sessionData.user?.card_tour_completed ?? sessionData.card_tour_completed ?? false,
      // Fail open (default true): an older session payload without this
      // field, or a pre-verification-feature account, should never be
      // wrongly nagged by the reminder banner.
      email_verified: sessionData.user?.email_verified ?? sessionData.email_verified ?? true,
    };
    storeUser(authUser);
    startTransition(() => setUser(authUser));
  }, []);

  const login = useCallback(async (email: string, password: string) => {
    try {
      const res = await fetch('/api/auth/login', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ email, password }),
      });
      const data = await res.json();

      if (res.ok && data.data?.mfa_required) {
        return { success: false, mfaToken: data.data.mfa_token as string };
      }
      if (res.ok && data.success && data.data) {
        // Protect handoff into full-page navigation so silent refresh doesn't race
        sessionHandoffInProgress = true;
        markSessionFresh();
        // The BFF already set the httpOnly session cookie; we only persist the
        // display profile for the client UI.
        applySession(data.data, email);
        if (!data.data.onboarding_completed) {
          try {
            sessionStorage.setItem('breno_first_login_pending', '1');
          } catch {
            /* ignore */
          }
        }
        return { success: true };
      }

      return { success: false, error: data.error?.message || 'Authentication failed' };
    } catch {
      return { success: false, error: 'Network error. Please try again.' };
    }
  }, [applySession]);

  const verifyMFA = useCallback(async (mfaToken: string, code: string, email: string) => {
    try {
      const res = await fetch('/api/auth/mfa/verify', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ mfa_token: mfaToken, code }),
      });
      const data = await res.json();
      if (res.ok && data.success && data.data?.access_token) {
        applySession(data.data, email);
        return { success: true };
      }
      return { success: false, error: data.error?.message || 'That code didn’t work' };
    } catch {
      return { success: false, error: 'Network error. Please try again.' };
    }
  }, [applySession]);

  // Registration returns the same session payload as login and the BFF logs
  // the user straight in (sets the httpOnly cookie). The new user owns their
  // first workspace, so persisting the profile here is what makes the
  // Workspace hub appear immediately.
  const register = useCallback(async (name: string, email: string, password: string, workspaceName?: string, plan?: string) => {
    try {
      const res = await fetch('/api/auth/register', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ name, email, password, workspace_name: workspaceName, plan }),
      });
      const data = await res.json();

      if (res.ok && data.success && data.data?.access_token) {
        applySession(data.data, email);
        try {
          sessionStorage.setItem('breno_first_login_pending', '1');
        } catch {
          /* ignore */
        }
        return { success: true, home: HOME_PATH };
      }

      return { success: false, error: data.error?.message || 'Registration failed. Please try again.' };
    } catch {
      return { success: false, error: 'Network error. Please try again.' };
    }
  }, [applySession]);

  // A switch/create returns a LoginResult (org_id/role/plan) but no user
  // object, so we keep the existing profile's identity (id/email/name) and
  // overlay the new workspace's role and plan. Returns the home path.
  const applyOrgSession = useCallback((sessionData: any): string => {
    sessionHandoffInProgress = true;
    markSessionFresh();
    const prev = getStoredUser();
    const authUser: AuthUser = {
      id: prev?.id || sessionData.user_id || '',
      email: prev?.email || '',
      name: prev?.name || prev?.email || '',
      role: sessionData.role || 'member',
      plan: sessionData.plan || 'solo',
      onboarding_completed: sessionData.onboarding_completed ?? prev?.onboarding_completed ?? false,
      card_tour_completed: sessionData.card_tour_completed ?? prev?.card_tour_completed ?? false,
      email_verified: sessionData.email_verified ?? prev?.email_verified ?? true,
    };
    storeUser(authUser);
    startTransition(() => setUser(authUser));
    return HOME_PATH;
  }, []);

  const switchOrg = useCallback((orgId: string) => enqueueSessionOp(async () => {
    try {
      const res = await fetch('/api/auth/switch-org', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ org_id: orgId }),
      });
      const data = await res.json();
      if (res.ok && data.success && data.data) {
        return { success: true, home: applyOrgSession(data.data) };
      }
      return { success: false, error: data.error?.message || 'Could not switch workspace' };
    } catch {
      return { success: false, error: 'Network error. Please try again.' };
    }
  }), [applyOrgSession]);

  const createOrg = useCallback((name: string, plan?: string) => enqueueSessionOp(async () => {
    try {
      const res = await fetch('/api/organizations', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ name, plan }),
      });
      const data = await res.json();
      if (res.ok && data.success && data.data?.access_token) {
        return { success: true, home: applyOrgSession(data.data) };
      }
      return { success: false, error: data.error?.message || 'Could not create workspace' };
    } catch {
      return { success: false, error: 'Network error. Please try again.' };
    }
  }), [applyOrgSession]);

  const logout = useCallback(async () => {
    try {
      // The BFF clears the httpOnly session cookie server-side.
      await fetch('/api/auth/logout', { method: 'POST' });
    } catch {
      // non-fatal
    }
    clearUser();
    startTransition(() => setUser(null));
    router.push('/');
  }, [router]);

  const updateUser = useCallback((patch: Partial<AuthUser>) => {
    setUser((prev) => {
      if (!prev) return prev;
      const next = { ...prev, ...patch };
      storeUser(next); // keep localStorage in sync so a reload shows the edit
      return next;
    });
  }, []);

  // OAuth/OIDC callback pages exchange a code/id_token for a session entirely
  // outside AuthContext's own login()/applySession() path — without this,
  // they can only write localStorage directly (via the raw storeUser
  // helper), which leaves this provider's in-memory `user` stale (still
  // null from before the redirect) until a hard reload re-reads it. Anything
  // gated on useAuth().user — notably OnboardingTour, which requires a
  // truthy user to ever render — silently never shows up after such a login.
  const setSessionUser = useCallback((authUser: AuthUser) => {
    markSessionFresh();
    storeUser(authUser);
    startTransition(() => setUser(authUser));
  }, []);

  return (
    <AuthContext.Provider value={{ user, loading, login, verifyMFA, register, logout, updateUser, setSessionUser, switchOrg, createOrg, isAuthenticated: !!user }}>
      {children}
    </AuthContext.Provider>
  );
}

export function useAuth() {
  const context = useContext(AuthContext);
  if (!context) {
    throw new Error('useAuth must be used within an AuthProvider');
  }
  return context;
}
