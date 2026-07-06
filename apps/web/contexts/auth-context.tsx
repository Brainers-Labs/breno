'use client';

import React, { createContext, useContext, useState, useEffect, useCallback, ReactNode } from 'react';
import { useRouter } from 'next/navigation';
import { AuthUser, getToken, setToken, clearToken, getStoredUser, storeUser, clearUser, isAuthenticated } from '@/lib/auth';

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
    if (isAuthenticated()) {
      setUser(getStoredUser());
    }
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
        const token = data.data.access_token;
        setToken(token);
        if (typeof window !== 'undefined') {
          localStorage.setItem('cb_access_token', token);
        }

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
      await fetch('/api/auth/logout', { method: 'POST' });
    } catch {
      // non-fatal
    }
    clearToken();
    clearUser();
    if (typeof window !== 'undefined') {
      localStorage.removeItem('cb_access_token');
    }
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
