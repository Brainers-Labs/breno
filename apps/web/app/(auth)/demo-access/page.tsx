'use client';

import React, { useEffect, useRef, useState, Suspense } from 'react';
import { useSearchParams } from 'next/navigation';
import { AlertCircle, Loader2 } from 'lucide-react';
import { markSessionFresh } from '@/contexts/auth-context';
import { storeUser } from '@/lib/auth';
import { Logo } from '@/components/brand/Logo';

type Status = 'opening' | 'error';

function DemoAccessInner() {
  const [status, setStatus] = useState<Status>('opening');
  const [message, setMessage] = useState('');
  const token = useSearchParams().get('token');
  // A link works a fixed number of times: redeem once per page load, never on
  // a re-render.
  const started = useRef(false);

  useEffect(() => {
    if (started.current) return;
    started.current = true;
    if (!token) {
      setStatus('error');
      setMessage('This link is missing its access token.');
      return;
    }
    fetch('/api/auth/demo-access', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ token }),
    })
      .then(async (res) => {
        const data = await res.json();
        if (res.ok && data.success && data.data) {
          markSessionFresh();
          storeUser({
            id: data.data.user_id,
            email: '',
            name: 'Demo visitor',
            role: data.data.role || 'viewer',
            plan: data.data.plan,
            // Read-only visitors are not walked through the setup tours.
            onboarding_completed: true,
            card_tour_completed: true,
            email_verified: true,
            demo_sandbox: data.data.demo_sandbox === true,
          });
          // Replace, so the token is not left in the history.
          window.location.replace('/home');
          return;
        }
        setStatus('error');
        setMessage(data.error?.message || 'This link could not be opened.');
      })
      .catch(() => {
        setStatus('error');
        setMessage('A network error occurred. Check your connection and try the link again.');
      });
  }, [token]);

  return (
    <div className="space-y-6 select-none font-sans text-center">
      <div className="flex justify-center mb-2">
        <Logo final size={32} wordmarkClassName="text-[1.4rem]" />
      </div>
      {status === 'opening' ? (
        <div className="space-y-4">
          <div className="flex h-12 w-12 mx-auto items-center justify-center rounded-2xl border border-hairline bg-surface-subtle text-primary">
            <Loader2 size={24} className="animate-spin text-primary" />
          </div>
          <div>
            <h2 className="font-display text-lg font-semibold tracking-[-0.02em] text-primary">Opening the demo</h2>
            <p className="mt-1.5 text-xs leading-relaxed text-secondary">
              Signing you in to a read-only workspace…
            </p>
          </div>
        </div>
      ) : (
        <div className="space-y-4">
          <div className="flex h-12 w-12 mx-auto items-center justify-center rounded-2xl border border-hairline bg-surface-subtle text-primary">
            <AlertCircle size={24} className="text-primary" />
          </div>
          <div>
            <h2 className="font-display text-lg font-semibold tracking-[-0.02em] text-primary">This demo link can’t be used</h2>
            <p className="mt-1.5 text-xs leading-relaxed text-secondary">{message}</p>
            <p className="mt-1.5 text-xs leading-relaxed text-secondary">
              Ask the person who sent it to you for a new one.
            </p>
          </div>
        </div>
      )}
    </div>
  );
}

export default function DemoAccessPage() {
  return (
    <Suspense fallback={null}>
      <DemoAccessInner />
    </Suspense>
  );
}
