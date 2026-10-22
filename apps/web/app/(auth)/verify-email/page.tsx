'use client';

import React, { useEffect, useState, Suspense } from 'react';
import { useRouter, useSearchParams } from 'next/navigation';
import Link from 'next/link';
import { CheckCircle2, AlertCircle, Loader2, ArrowRight } from 'lucide-react';
import { useAuth, markSessionFresh } from '@/contexts/auth-context';
import { getStoredUser } from '@/lib/auth';
import { Logo } from '@/components/brand/Logo';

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
          markSessionFresh();
          if (getStoredUser()) {
            updateUser({ email_verified: true });
            setTimeout(() => {
              window.location.replace('/home');
            }, 1200);
          } else {
            setTimeout(() => {
              window.location.replace('/login?verified=true');
            }, 1500);
          }
        } else {
          setStatus('error');
          setMessage(data.error?.message || 'This verification link has expired or has already been used.');
        }
      })
      .catch(() => {
        setStatus('error');
        setMessage('A network error occurred while verifying your email.');
      });
  }, [token, router, updateUser]);

  return (
    <div className="space-y-6 select-none font-sans text-center">
      <div className="flex justify-center mb-2">
        <Logo final size={32} wordmarkClassName="text-[1.4rem]" />
      </div>

      {status === 'verifying' && (
        <div className="space-y-4">
          <div className="flex h-12 w-12 mx-auto items-center justify-center rounded-2xl border border-hairline bg-surface-subtle text-primary">
            <Loader2 size={24} className="animate-spin text-primary" />
          </div>
          <div>
            <h2 className="font-display text-lg font-semibold tracking-[-0.02em] text-primary">Verifying your email</h2>
            <p className="mt-1.5 text-xs leading-relaxed text-secondary">
              Confirming your credentials with Breno…
            </p>
          </div>
        </div>
      )}

      {status === 'verified' && (
        <div className="space-y-4">
          <div className="flex h-12 w-12 mx-auto items-center justify-center rounded-2xl border border-hairline bg-surface-subtle text-primary">
            <CheckCircle2 size={24} className="text-primary" />
          </div>
          <div>
            <h2 className="font-display text-lg font-semibold tracking-[-0.02em] text-primary">Email verified</h2>
            <p className="mt-1.5 text-xs leading-relaxed text-secondary">
              {getStoredUser()
                ? 'Your workspace is ready. Redirecting to your dashboard…'
                : 'Your email has been verified. Redirecting to sign in…'}
            </p>
          </div>

          <div className="pt-2">
            <Link
              href={getStoredUser() ? '/home' : '/login?verified=true'}
              className="inline-flex h-10 w-full items-center justify-center gap-2 rounded-full bg-action-primary text-xs font-semibold text-action-primary-text transition hover:bg-action-primary-hover active:scale-[0.98]"
            >
              <span>{getStoredUser() ? 'Continue to dashboard' : 'Sign in to workspace'}</span>
              <ArrowRight size={14} />
            </Link>
          </div>
        </div>
      )}

      {status === 'error' && (
        <div className="space-y-4">
          <div className="flex h-12 w-12 mx-auto items-center justify-center rounded-2xl border border-hairline bg-surface-subtle text-primary">
            <AlertCircle size={24} className="text-primary" />
          </div>
          <div>
            <h2 className="font-display text-lg font-semibold tracking-[-0.02em] text-primary">Verification link invalid</h2>
            <p className="mt-1.5 text-xs leading-relaxed text-secondary">{message}</p>
          </div>

          <div className="pt-2 flex flex-col gap-2">
            <Link
              href="/login"
              className="inline-flex h-10 w-full items-center justify-center rounded-full bg-action-primary text-xs font-semibold text-action-primary-text transition hover:bg-action-primary-hover active:scale-[0.98]"
            >
              Back to sign in
            </Link>
            <Link
              href="/register"
              className="inline-flex h-9 w-full items-center justify-center rounded-full border border-hairline bg-surface text-xs font-semibold text-secondary transition hover:bg-surface-subtle hover:text-primary"
            >
              Create new workspace
            </Link>
          </div>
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
