'use client';

import React, { useEffect, useState } from 'react';
import { useRouter } from 'next/navigation';
import { useAuth } from '@/contexts/auth-context';
import { Loader2, ShieldAlert } from 'lucide-react';

// Google front-channel callback: same shape as oidc/callback, but for the
// self-serve "Continue with Google" flow (auto-creates a personal account on
// a first-time identity, unlike enterprise SSO). Google always lands on
// /library — these accounts are personal by construction.
export default function GoogleCallbackPage() {
  const router = useRouter();
  const { setSessionUser } = useAuth();
  const [error, setError] = useState<string | null>(null);

  useEffect(() => {
    const params = new URLSearchParams(window.location.hash.replace(/^#/, ''));
    const idToken = params.get('id_token');
    const state = params.get('state');
    const idpError = params.get('error_description') || params.get('error');

    window.history.replaceState(null, '', window.location.pathname);

    if (idpError) {
      setError(idpError);
      return;
    }
    if (!idToken) {
      setError('Google did not return a token.');
      return;
    }
    if (state !== sessionStorage.getItem('google_state')) {
      setError('Sign-in state mismatch — please try again.');
      return;
    }
    sessionStorage.removeItem('google_state');
    sessionStorage.removeItem('google_nonce');

    fetch('/api/auth/google/login', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ id_token: idToken }),
    })
      .then(r => r.json())
      .then(async d => {
        if (!d.success || !d.data) {
          setError(d.error?.message || 'Google sign-in was rejected.');
          return;
        }
        // LoginResult carries no email/name — fetch the profile so the
        // stored user isn't left with blank display fields.
        const me = await fetch('/api/auth/me').then(r => r.json()).catch(() => null);
        const profile = me?.data;
        setSessionUser({
          id: profile?.id || d.data.user_id || '',
          email: profile?.email || '',
          name: profile?.name || profile?.email || '',
          role: profile?.role || d.data.role || 'Standard User',
          account_type: profile?.account_type || d.data.account_type || 'personal',
          plan: profile?.plan || d.data.plan,
          onboarding_completed: profile?.onboarding_completed ?? d.data.onboarding_completed ?? false,
          card_tour_completed: profile?.card_tour_completed ?? d.data.card_tour_completed ?? false,
          email_verified: profile?.email_verified ?? d.data.email_verified ?? true,
        });
        router.replace('/library');
      })
      .catch(() => setError('Could not reach the sign-in service.'));
  }, [router, setSessionUser]);

  return (
    <div className="space-y-6 select-none font-sans text-center">
      {error ? (
        <div className="space-y-3">
          <ShieldAlert size={28} className="mx-auto text-error" />
          <p className="text-sm text-error">{error}</p>
          <button
            onClick={() => router.replace('/login')}
            className="text-xs text-ink-1000 dark:text-paper-0 font-semibold underline underline-offset-2"
          >
            Back to sign in
          </button>
        </div>
      ) : (
        <div className="space-y-3 text-ink-500">
          <Loader2 size={28} className="mx-auto animate-spin" />
          <p className="text-sm">Completing sign-in with Google…</p>
        </div>
      )}
    </div>
  );
}
