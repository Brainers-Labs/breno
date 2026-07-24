'use client';

import React, { useEffect, useState, Suspense } from 'react';
import { useRouter, useSearchParams } from 'next/navigation';
import { useAuth } from '@/contexts/auth-context';
import { Loader2, ShieldAlert } from 'lucide-react';

// GitHub's redirect carries ?code=&state= as a normal query string (no
// fragment — GitHub has no id_token/implicit flow), so the exchange happens
// server-side via /api/auth/github/login using the client secret.
function GitHubCallbackInner() {
  const router = useRouter();
  const searchParams = useSearchParams();
  const { setSessionUser } = useAuth();
  const [error, setError] = useState<string | null>(null);

  useEffect(() => {
    const code = searchParams.get('code');
    const state = searchParams.get('state');
    const idpError = searchParams.get('error_description') || searchParams.get('error');

    if (idpError) {
      setError(idpError);
      return;
    }
    if (!code) {
      setError('GitHub did not return an authorization code.');
      return;
    }
    if (state !== sessionStorage.getItem('github_state')) {
      setError('Sign-in state mismatch — please try again.');
      return;
    }
    sessionStorage.removeItem('github_state');

    fetch('/api/auth/github/login', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ code }),
    })
      .then(r => r.json())
      .then(async d => {
        if (!d.success || !d.data) {
          setError(d.error?.message || 'GitHub sign-in was rejected.');
          return;
        }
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
  }, [router, searchParams, setSessionUser]);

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
          <p className="text-sm">Completing sign-in with GitHub…</p>
        </div>
      )}
    </div>
  );
}

export default function GitHubCallbackPage() {
  return (
    <Suspense fallback={null}>
      <GitHubCallbackInner />
    </Suspense>
  );
}
