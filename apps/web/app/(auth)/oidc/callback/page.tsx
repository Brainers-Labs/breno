'use client';

import React, { useEffect, useState } from 'react';
import { useRouter } from 'next/navigation';
import { useAuth } from '@/contexts/auth-context';
import { Loader2, ShieldAlert } from 'lucide-react';

// SSO front-channel callback: the IdP redirects here with #id_token=…&state=….
// We validate state, exchange the token through the BFF (which verifies it
// server-side and sets the httpOnly session cookies), then land on the
// dashboard.
export default function OIDCCallbackPage() {
  const router = useRouter();
  const { setSessionUser } = useAuth();
  const [error, setError] = useState<string | null>(null);

  useEffect(() => {
    const params = new URLSearchParams(window.location.hash.replace(/^#/, ''));
    const idToken = params.get('id_token');
    const state = params.get('state');
    const idpError = params.get('error_description') || params.get('error');

    // Clear the fragment so the token never lingers in history.
    window.history.replaceState(null, '', window.location.pathname);

    if (idpError) {
      setError(idpError);
      return;
    }
    if (!idToken) {
      setError('The identity provider did not return a token.');
      return;
    }
    if (state !== sessionStorage.getItem('oidc_state')) {
      setError('SSO state mismatch — please start the sign-in again.');
      return;
    }
    sessionStorage.removeItem('oidc_state');
    sessionStorage.removeItem('oidc_nonce');

    fetch('/api/auth/oidc/login', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ id_token: idToken }),
    })
      .then(r => r.json())
      .then(async d => {
        if (d.success && d.data) {
          // LoginResult carries no onboarding/account fields — fetch the
          // full profile so OnboardingTour (and the account-type-based
          // routing everywhere else) sees the real values, not undefined.
          const me = await fetch('/api/auth/me').then(r => r.json()).catch(() => null);
          const profile = me?.data;
          setSessionUser({
            id: profile?.id || d.data.user?.id || '',
            email: profile?.email || d.data.user?.email || '',
            name: profile?.name || d.data.user?.name || d.data.user?.email || '',
            role: profile?.role || d.data.user?.role || d.data.role || 'Standard User',
            account_type: profile?.account_type || d.data.account_type || 'organization',
            plan: profile?.plan || d.data.plan,
            onboarding_completed: profile?.onboarding_completed ?? d.data.onboarding_completed ?? false,
            card_tour_completed: profile?.card_tour_completed ?? d.data.card_tour_completed ?? false,
            email_verified: profile?.email_verified ?? d.data.email_verified ?? true,
          });
          router.replace('/dashboard');
          return;
        }
        setError(d.error?.message || 'SSO sign-in was rejected.');
      })
      .catch(() => setError('Could not reach the sign-in service.'));
  }, [router, setSessionUser]);

  return (
    <div className="space-y-6 select-none font-sans text-center">
      {error ? (
        <div className="space-y-3">
          <ShieldAlert size={28} className="mx-auto text-rose-400" />
          <p className="text-sm text-rose-300">{error}</p>
          <button
            onClick={() => router.replace('/login')}
            className="text-xs text-indigo-400 hover:text-indigo-300 font-semibold underline underline-offset-2"
          >
            Back to sign in
          </button>
        </div>
      ) : (
        <div className="space-y-3 text-slate-400">
          <Loader2 size={28} className="mx-auto animate-spin text-indigo-400" />
          <p className="text-sm">Completing single sign-on…</p>
        </div>
      )}
    </div>
  );
}
