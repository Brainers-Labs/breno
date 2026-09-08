'use client';

import React, { useState } from 'react';
import { MailWarning, Loader2 } from 'lucide-react';
import { useAuth } from '@/contexts/auth-context';

const DISMISS_KEY = 'breno-verify-banner-dismissed';

// Soft reminder, not a hard gate: unverified accounts stay fully usable
// (Register already logs them in immediately) — this just nudges toward
// verifying, and disappears the moment the account is (verify-email/page.tsx
// updates AuthContext in place, no reload needed).
export function VerifyEmailBanner() {
  const { user } = useAuth();
  const [dismissed, setDismissed] = useState(
    () => typeof window !== 'undefined' && sessionStorage.getItem(DISMISS_KEY) === '1'
  );
  const [sending, setSending] = useState(false);
  const [sent, setSent] = useState(false);

  if (!user || user.email_verified !== false || dismissed) return null;

  const resend = async () => {
    setSending(true);
    try {
      await fetch('/api/auth/resend-verification', { method: 'POST' });
      setSent(true);
    } finally {
      setSending(false);
    }
  };

  const dismiss = () => {
    sessionStorage.setItem(DISMISS_KEY, '1');
    setDismissed(true);
  };

  return (
    <div className="flex items-center justify-center gap-3 px-4 py-2 text-xs bg-amber-50 dark:bg-amber-500/10 text-amber-800 dark:text-amber-300 border-b border-amber-200/60 dark:border-amber-500/20">
      <MailWarning size={14} className="shrink-0" />
      <span>
        {sent ? 'Verification email sent — check your inbox.' : 'Verify your email to secure your account.'}
      </span>
      {!sent && (
        <button
          onClick={resend}
          disabled={sending}
          className="font-semibold underline underline-offset-2 disabled:opacity-50 inline-flex items-center gap-1"
        >
          {sending && <Loader2 size={12} className="animate-spin" />}
          Resend link
        </button>
      )}
      <button onClick={dismiss} className="ml-1 opacity-60 hover:opacity-100" aria-label="Dismiss">
        ✕
      </button>
    </div>
  );
}
