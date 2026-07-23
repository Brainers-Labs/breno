'use client';

import React, { useEffect, useState, Suspense } from 'react';
import { useRouter, useSearchParams } from 'next/navigation';
import Link from 'next/link';
import { CheckCircle2, AlertCircle, Loader2 } from 'lucide-react';
import { useAuth } from '@/contexts/auth-context';
import { getStoredUser } from '@/lib/auth';

type Status = 'verifying' | 'verified' | 'error';

function VerifyEmailInner() {
  const [status, setStatus] = useState<Status>('verifying');
  const [message, setMessage] = useState('');
  const router = useRouter();
  const searchParams = useSearchParams();
  const token = searchParams.get('token');
  const { updateUser } = useAuth();

  useEffect(() => {
    if (!token) {
      setStatus('error');
      setMessage('Invalid or missing verification link.');
      return;
    }

    fetch('/api/auth/verify-email', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ token }),
    })
      .then(async (res) => {
        const data = await res.json();
        if (res.ok && data.success) {
          setStatus('verified');
          // If this browser already has an active session for this account,
          // update it in place — no manual reload needed for the reminder
          // banner to clear. A different device (no local session) just
          // shows the success state below with a link into the app.
          if (getStoredUser()) {
            updateUser({ email_verified: true });
            setTimeout(() => router.replace('/library'), 1500);
          }
        } else {
          setStatus('error');
          setMessage(data.error?.message || 'This link is invalid or has expired.');
        }
      })
      .catch(() => {
        setStatus('error');
        setMessage('A network error occurred.');
      });
  }, [token, router, updateUser]);

  return (
    <div className="space-y-6 select-none font-sans text-center">
      {status === 'verifying' && (
        <div className="space-y-3 text-ink-500">
          <Loader2 size={28} className="mx-auto animate-spin" />
          <p className="text-sm">Verifying your email…</p>
        </div>
      )}

      {status === 'verified' && (
        <div className="space-y-3">
          <CheckCircle2 size={32} className="mx-auto text-success" />
          <h2 className="text-lg font-bold tracking-tight text-ink-1000 dark:text-paper-0">Email verified</h2>
          {getStoredUser() ? (
            <p className="text-sm text-ink-500">Taking you back into Arvix…</p>
          ) : (
            <>
              <p className="text-sm text-ink-500">You can now sign in to your account.</p>
              <Link href="/login" className="inline-block text-xs text-ink-1000 dark:text-paper-0 underline underline-offset-4 font-semibold">
                Sign in
              </Link>
            </>
          )}
        </div>
      )}

      {status === 'error' && (
        <div className="space-y-3">
          <AlertCircle size={32} className="mx-auto text-error" />
          <p className="text-sm text-ink-500">{message}</p>
          <Link href="/login" className="inline-block text-xs text-ink-1000 dark:text-paper-0 underline underline-offset-4 font-semibold">
            Back to sign in
          </Link>
        </div>
      )}
    </div>
  );
}

export default function VerifyEmailPage() {
  return (
    <Suspense fallback={null}>
      <VerifyEmailInner />
    </Suspense>
  );
}
