'use client';

import { useEffect, useRef, useState } from 'react';
import { Building2, Check, Loader2, Users, X, Zap } from 'lucide-react';
import { useAuth } from '@/contexts/auth-context';

const PLANS = [
  {
    value: 'basic',
    label: 'Basic',
    icon: Users,
    blurb: 'Shared knowledge base, team chat, connectors.',
  },
  {
    value: 'pro',
    label: 'Pro',
    icon: Zap,
    blurb: 'Everything in Basic, plus advanced governance and higher limits.',
  },
] as const;

// Opened from the personal top bar / avatar menu via the `open-create-org`
// window event — same pattern as add-content-modal and settings-modal.
// Submission reuses auth-context createOrg (POST /api/organizations), whose
// BFF already re-mints the session cookies for the new org; the full reload
// then swaps the shell chrome to the organization edition.
export function CreateOrgModal() {
  const [open, setOpen] = useState(false);
  const [name, setName] = useState('');
  const [plan, setPlan] = useState<'basic' | 'pro'>('basic');
  const [submitting, setSubmitting] = useState(false);
  const [error, setError] = useState('');
  const nameRef = useRef<HTMLInputElement>(null);
  const { createOrg } = useAuth();

  useEffect(() => {
    const onOpen = () => {
      setOpen(true);
      setError('');
      setTimeout(() => nameRef.current?.focus(), 50);
    };
    const onKey = (e: KeyboardEvent) => { if (e.key === 'Escape') setOpen(false); };
    window.addEventListener('open-create-org', onOpen);
    window.addEventListener('keydown', onKey);
    return () => {
      window.removeEventListener('open-create-org', onOpen);
      window.removeEventListener('keydown', onKey);
    };
  }, []);

  if (!open) return null;

  const submit = async () => {
    if (!name.trim() || submitting) return;
    setSubmitting(true);
    setError('');
    try {
      const result = await createOrg(name.trim(), 'organization', plan);
      if (result.success && result.home) {
        // Full reload so the httpOnly/edition cookies and the org shell all
        // take effect together (same approach as /organizations/new).
        window.location.assign(result.home);
        return;
      }
      setError(result.error || 'Could not create the organization.');
    } catch {
      setError('Network error. Try again.');
    } finally {
      setSubmitting(false);
    }
  };

  return (
    <div className="fixed inset-0 z-modal bg-ink-1000/40 backdrop-blur-sm flex items-start justify-center pt-24 px-4" onClick={() => setOpen(false)}>
      <div
        className="w-full max-w-md bg-paper-0 dark:bg-ink-900 border border-ink-150 dark:border-ink-700 rounded-2xl shadow-2xl overflow-hidden"
        onClick={(e) => e.stopPropagation()}
      >
        <div className="flex items-center justify-between px-6 pt-5 pb-3">
          <h2 className="flex items-center gap-2 text-lg font-bold text-ink-1000 dark:text-paper-0">
            <Building2 size={18} /> Create organization
          </h2>
          <button onClick={() => setOpen(false)} aria-label="Close" className="h-8 w-8 flex items-center justify-center rounded-full text-ink-500 hover:bg-ink-075 dark:hover:bg-ink-700 transition">
            <X size={16} />
          </button>
        </div>

        <div className="px-6 space-y-4">
          <p className="text-xs text-ink-500">
            A shared workspace for your team — its own knowledge base, members, and permissions.
          </p>

          <div>
            <label className="text-[10px] font-bold uppercase tracking-wider text-ink-500">Organization name</label>
            <input
              ref={nameRef}
              value={name}
              onChange={(e) => setName(e.target.value)}
              onKeyDown={(e) => { if (e.key === 'Enter') submit(); }}
              placeholder="Acme Inc."
              className="mt-1.5 w-full px-3 py-2 rounded-lg border border-ink-150 dark:border-ink-700 bg-transparent text-sm outline-none text-ink-1000 dark:text-paper-0 placeholder:text-ink-500 focus:border-ink-500"
            />
          </div>

          <div>
            <label className="text-[10px] font-bold uppercase tracking-wider text-ink-500">Plan</label>
            <div className="mt-1.5 grid grid-cols-2 gap-2">
              {PLANS.map(({ value, label, icon: Icon, blurb }) => (
                <button
                  key={value}
                  onClick={() => setPlan(value)}
                  className={`relative flex flex-col items-start gap-1 p-3 rounded-lg border text-left transition ${
                    plan === value
                      ? 'border-ink-1000 dark:border-paper-0 bg-ink-075 dark:bg-ink-700'
                      : 'border-ink-150 dark:border-ink-700 hover:border-ink-500'
                  }`}
                >
                  {plan === value && (
                    <span className="absolute right-2 top-2 text-ink-1000 dark:text-paper-0"><Check size={13} /></span>
                  )}
                  <span className="flex items-center gap-1.5 text-sm font-bold text-ink-1000 dark:text-paper-0">
                    <Icon size={13} /> {label}
                  </span>
                  <span className="text-[11px] leading-snug text-ink-500">{blurb}</span>
                </button>
              ))}
            </div>
          </div>

          <p className="text-[11px] text-ink-500 border-t border-ink-075 dark:border-ink-700 pt-3">
            You&rsquo;ll switch into the new workspace as its admin. Your personal library stays yours — switch back anytime from the workspace menu.
          </p>

          {error && <p className="text-xs text-error">{error}</p>}
        </div>

        <div className="flex items-center justify-end gap-2 px-6 py-4">
          <button onClick={() => setOpen(false)} className="px-4 py-2 rounded-lg text-sm font-semibold text-ink-500 hover:bg-ink-075 dark:hover:bg-ink-700 transition">
            Cancel
          </button>
          <button
            onClick={submit}
            disabled={!name.trim() || submitting}
            className="flex items-center gap-1.5 px-4 py-2 rounded-lg bg-ink-1000 dark:bg-paper-0 text-paper-0 dark:text-ink-1000 text-sm font-bold disabled:opacity-40 hover:opacity-90 transition"
          >
            {submitting ? <Loader2 size={14} className="animate-spin" /> : <Building2 size={14} />} Create
          </button>
        </div>
      </div>
    </div>
  );
}
export default CreateOrgModal;
