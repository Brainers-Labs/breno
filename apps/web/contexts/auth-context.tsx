'use client';

import React, { createContext, useContext, useState, useEffect, useCallback, startTransition, ReactNode } from 'react';
import { useRouter } from 'next/navigation';
import { AuthUser, getStoredUser, storeUser, clearUser } from '@/lib/auth';

interface AuthContextType {
  user: AuthUser | null;
  loading: boolean;
  login: (email: string, password: string) => Promise<{ success: boolean; error?: string }>;
  logout: () => Promise<void>;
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
        const authUser: AuthUser = {
          id: data.data.user?.id || data.data.id || '',
          email: data.data.user?.email || email,
          name: data.data.user?.name || data.data.user?.email || email,
          // The login payload returns role at the top level (data.data.role)
          // and has no nested user object, so the old data.data.user?.role
          // always fell through to 'Standard User' — hiding the entire admin
          // nav (Connectors, Providers, Governance…) from real admins. The
          // OIDC callback already reads data.role; keep login consistent.
          role: data.data.user?.role || data.data.role || 'Standard User',
        };
        storeUser(authUser);
        setUser(authUser);
        return { success: true };
      }

      return { success: false, error: data.error?.message || 'Authentication failed' };
    } catch {
      return { success: false, error: 'Network error. Please try again.' };
    }
  }, []);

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

  return (
    <AuthContext.Provider value={{ user, loading, login, logout, isAuthenticated: !!user }}>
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
