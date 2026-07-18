'use client';

import React, { useEffect, useState } from 'react';
import { useParams, useRouter } from 'next/navigation';
import { Building2, Check, Loader2, AlertCircle, Mail, Link2 } from 'lucide-react';
import { useAuth } from '@/contexts/auth-context';

interface Preview {
  org_name: string;
  role: string;
  invite_type: 'email' | 'link';
  email?: string | null;
  status: string;
}

export default function InviteAcceptPage() {
  const params = useParams<{ token: string }>();
  const token = params?.token as string;
  const router = useRouter();
  const { switchOrg } = useAuth();

  const [preview, setPreview] = useState<Preview | null>(null);
  const [loading, setLoading] = useState(true);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState('');
  const [done, setDone] = useState<'accepted' | 'requested' | null>(null);

  useEffect(() => {
    if (!token) return;
    fetch(`/api/invitations/${token}`)
      .then((res) => res.json())
      .then((data) => {
        if (data.data?.org_name) setPreview(data.data);
        else setError(data.error?.message || 'This invitation is no longer valid.');
      })
      .catch(() => setError('Could not load this invitation.'))
      .finally(() => setLoading(false));
  }, [token]);

  const accept = async () => {
    setBusy(true);
    setError('');
    try {
      const res = await fetch(`/api/invitations/${token}/accept`, { method: 'POST' });
      const data = await res.json();
      if (res.ok && data.data?.org_id) {
        // Enter the org we just joined and land on its home.
        const result = await switchOrg(data.data.org_id);
        if (result.success && result.home) {
          window.location.assign(result.home);
          return;
        }
        setDone('accepted');
      } else {
        setError(data.error?.message || 'Could not accept this invitation.');
      }
    } catch {
      setError('Network error. Please try again.');
    } finally {
      setBusy(false);
    }
  };

  const request = async () => {
    setBusy(true);
    setError('');
    try {
      const res = await fetch(`/api/invitations/${token}/request`, { method: 'POST' });
      const data = await res.json();
      if (res.ok && data.data) {
        setDone('requested');
      } else {
        setError(data.error?.message || 'Could not send your request.');
      }
    } catch {
      setError('Network error. Please try again.');
    } finally {
      setBusy(false);
    }
  };

  return (
    <div className="min-h-screen flex items-center justify-center bg-paper-0 dark:bg-ink-1000 px-4 font-sans">
      <div className="w-full max-w-md rounded-2xl border border-ink-150 dark:border-slate-800 bg-white dark:bg-slate-900 p-8 shadow-elevated">
        {loading ? (
          <div className="flex items-center justify-center py-10 text-ink-500">
            <Loader2 className="animate-spin" />
          </div>
        ) : error && !preview ? (
          <div className="text-center space-y-3">
            <AlertCircle className="mx-auto text-rose-500" />
            <h1 className="text-lg font-bold text-ink-1000 dark:text-slate-100">Invitation unavailable</h1>
            <p className="text-sm text-ink-500">{error}</p>
            <button onClick={() => router.push('/')} className="text-xs font-semibold text-ink-700 dark:text-slate-300 underline">
              Go home
            </button>
          </div>
        ) : done === 'requested' ? (
          <div className="text-center space-y-3">
            <Check className="mx-auto text-emerald-500" />
            <h1 className="text-lg font-bold text-ink-1000 dark:text-slate-100">Request sent</h1>
            <p className="text-sm text-ink-500">
              An admin of <span className="font-semibold">{preview?.org_name}</span> will review your request to join.
            </p>
            <button onClick={() => router.push('/')} className="text-xs font-semibold text-ink-700 dark:text-slate-300 underline">
              Back to your workspace
            </button>
          </div>
        ) : done === 'accepted' ? (
          <div className="text-center space-y-3">
            <Check className="mx-auto text-emerald-500" />
            <h1 className="text-lg font-bold text-ink-1000 dark:text-slate-100">You&apos;re in</h1>
            <p className="text-sm text-ink-500">
              You&apos;ve joined <span className="font-semibold">{preview?.org_name}</span>.
            </p>
            <button onClick={() => router.push('/dashboard')} className="text-xs font-semibold text-ink-700 dark:text-slate-300 underline">
              Go to the organization
            </button>
          </div>
        ) : preview ? (
          <div className="space-y-6">
            <div className="flex flex-col items-center text-center gap-3">
              <span className="h-14 w-14 rounded-2xl bg-ink-1000 dark:bg-paper-0 text-white dark:text-ink-1000 flex items-center justify-center">
                <Building2 size={24} />
              </span>
              <div>
                <p className="text-xs uppercase tracking-widest text-ink-500 font-semibold flex items-center justify-center gap-1.5">
                  {preview.invite_type === 'email' ? <Mail size={12} /> : <Link2 size={12} />}
                  {preview.invite_type === 'email' ? 'You have been invited' : 'Join request'}
                </p>
                <h1 className="text-xl font-bold text-ink-1000 dark:text-slate-100 mt-1">{preview.org_name}</h1>
                <p className="text-sm text-ink-500 mt-1">
                  as <span className="font-semibold text-ink-900 dark:text-slate-200">{preview.role}</span>
                </p>
              </div>
            </div>

            {error && (
              <div className="flex items-center gap-2 p-3 rounded-lg border border-rose-200 bg-rose-50 text-xs text-rose-600">
                <AlertCircle size={14} />
                <span>{error}</span>
              </div>
            )}

            {preview.invite_type === 'email' ? (
              <button
                onClick={accept}
                disabled={busy}
                className="w-full flex items-center justify-center gap-2 rounded-btn bg-ink-1000 dark:bg-paper-0 text-white dark:text-ink-1000 font-bold text-sm py-2.5 disabled:opacity-50"
              >
                {busy ? <Loader2 size={16} className="animate-spin" /> : <Check size={16} />}
                {busy ? 'Joining…' : 'Accept invitation'}
              </button>
            ) : (
              <button
                onClick={request}
                disabled={busy}
                className="w-full flex items-center justify-center gap-2 rounded-btn bg-ink-1000 dark:bg-paper-0 text-white dark:text-ink-1000 font-bold text-sm py-2.5 disabled:opacity-50"
              >
                {busy ? <Loader2 size={16} className="animate-spin" /> : null}
                {busy ? 'Sending…' : 'Request to join'}
              </button>
            )}
            <p className="text-[11px] text-center text-ink-400">
              {preview.invite_type === 'email'
                ? 'You must be signed in as the invited address to accept.'
                : 'An admin approves your request before you gain access.'}
            </p>
          </div>
        ) : null}
      </div>
    </div>
  );
}
