'use client';

import React, { createContext, useContext, useState, useEffect, useCallback, startTransition, ReactNode } from 'react';
import { useRouter } from 'next/navigation';
import { AuthUser, getStoredUser, storeUser, clearUser } from '@/lib/auth';

interface AuthContextType {
  user: AuthUser | null;
  loading: boolean;
  login: (email: string, password: string) => Promise<{ success: boolean; error?: string }>;
  register: (name: string, email: string, password: string) => Promise<{ success: boolean; error?: string }>;
  logout: () => Promise<void>;
  // Merge a change (e.g. an updated display name) into the current user and
  // persist it, so surfaces reading `user` — sidebar, header, reload — reflect
  // the edit immediately instead of showing the stale login-time snapshot.
  updateUser: (patch: Partial<AuthUser>) => void;
  isAuthenticated: boolean;
}

const AuthContext = createContext<AuthContextType | undefined>(undefined);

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
    const refresh = async () => {
      try {
        const res = await fetch('/api/auth/refresh', { method: 'POST' });
        if (res.status === 401) {
          clearUser();
          setUser(null);
        }
      } catch {
        // transient network failure — keep the session, retry next tick
      }
    };
    refresh();
    const timer = setInterval(refresh, 10 * 60 * 1000);
    return () => clearInterval(timer);
  }, [user]);

  // Map a backend session payload to the client display profile and persist
  // it. The login/register payloads return role at the top level
  // (data.data.role) with no nested user object, so the role fallback must
  // read data.data.role — reading only data.data.user?.role silently drops
  // every admin to 'Standard User' and hides the admin nav.
  const applySession = useCallback((sessionData: any, email: string) => {
    const authUser: AuthUser = {
      id: sessionData.user?.id || sessionData.id || '',
      email: sessionData.user?.email || email,
      name: sessionData.user?.name || sessionData.user?.email || email,
      role: sessionData.user?.role || sessionData.role || 'Standard User',
    };
    storeUser(authUser);
    setUser(authUser);
  }, []);

  const login = useCallback(async (email: string, password: string) => {
    try {
      const res = await fetch('/api/auth/login', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ email, password }),
      });
      const data = await res.json();

      if (res.ok && data.success && data.data) {
        // The BFF already set the httpOnly session cookie; we only persist the
        // display profile for the client UI.
        applySession(data.data, email);
        return { success: true };
      }

      return { success: false, error: data.error?.message || 'Authentication failed' };
    } catch {
      return { success: false, error: 'Network error. Please try again.' };
    }
  }, [applySession]);

  // Registration returns the same session payload as login and the BFF logs
  // the user straight in (sets the httpOnly cookie). Persisting the profile
  // here — rather than bouncing to /login with nothing stored — is what makes
  // the admin nav (Connectors, Providers, Governance…) appear immediately for
  // the org creator, who is provisioned as Organization Owner / Admin.
  const register = useCallback(async (name: string, email: string, password: string) => {
    try {
      const res = await fetch('/api/auth/register', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ name, email, password }),
      });
      const data = await res.json();

      if (res.ok && data.success && data.data?.access_token) {
        applySession(data.data, email);
        return { success: true };
      }

      return { success: false, error: data.error?.message || 'Registration failed. Please try again.' };
    } catch {
      return { success: false, error: 'Network error. Please try again.' };
    }
  }, [applySession]);

  const logout = useCallback(async () => {
    try {
      // The BFF clears the httpOnly session cookie server-side.
      await fetch('/api/auth/logout', { method: 'POST' });
    } catch {
      // non-fatal
    }
    clearUser();
    setUser(null);
    router.push('/login');
  }, [router]);

  const updateUser = useCallback((patch: Partial<AuthUser>) => {
    setUser((prev) => {
      if (!prev) return prev;
      const next = { ...prev, ...patch };
      storeUser(next); // keep localStorage in sync so a reload shows the edit
      return next;
    });
  }, []);

  return (
    <AuthContext.Provider value={{ user, loading, login, register, logout, updateUser, isAuthenticated: !!user }}>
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
