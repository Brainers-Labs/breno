'use client';

import React, { createContext, useContext, useState, useEffect, useCallback, ReactNode } from 'react';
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
    setUser(getStoredUser());
    setLoading(false);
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
        const authUser: AuthUser = {
          id: data.data.user?.id || data.data.id || '',
          email: data.data.user?.email || email,
          name: data.data.user?.name || data.data.user?.email || email,
          role: data.data.user?.role || 'Standard User',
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
