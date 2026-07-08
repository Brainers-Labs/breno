'use client';

import React, { useEffect, useState } from 'react';
import { useRouter } from 'next/navigation';
import { storeUser } from '@/lib/auth';
import { Loader2, ShieldAlert } from 'lucide-react';

// SSO front-channel callback: the IdP redirects here with #id_token=…&state=….
// We validate state, exchange the token through the BFF (which verifies it
// server-side and sets the httpOnly session cookies), then land on the
// dashboard.
export default function OIDCCallbackPage() {
  const router = useRouter();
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
      .then(d => {
        if (d.success && d.data) {
          storeUser({
            id: d.data.user?.id || '',
            email: d.data.user?.email || '',
            name: d.data.user?.name || d.data.user?.email || '',
            role: d.data.user?.role || d.data.role || 'Standard User',
          });
          router.replace('/dashboard');
          return;
        }
        setError(d.error?.message || 'SSO sign-in was rejected.');
      })
      .catch(() => setError('Could not reach the sign-in service.'));
  }, [router]);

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
