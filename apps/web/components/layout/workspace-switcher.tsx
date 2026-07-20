'use client';

import React, { useEffect, useRef, useState } from 'react';
import { Building2, Check, ChevronsUpDown, Loader2, Plus } from 'lucide-react';
import { useAuth } from '@/contexts/auth-context';

interface Org {
  org_id: string;
  name: string;
  account_type: string;
  plan: string;
  role: string;
  is_active: boolean;
}

// The personal top bar's workspace menu — same job as the org sidebar's
// OrgSwitcher (list memberships, re-mint the session on selection) in the
// personal shell's ink/paper dress. Without it, a personal user who belongs
// to an organization has no way back into it from this shell.
export function WorkspaceSwitcher() {
  const { switchOrg } = useAuth();
  const [orgs, setOrgs] = useState<Org[]>([]);
  const [open, setOpen] = useState(false);
  const [busy, setBusy] = useState(false);
  const ref = useRef<HTMLDivElement>(null);

  useEffect(() => {
    (async () => {
      try {
        const res = await fetch('/api/organizations');
        const data = await res.json();
        if (res.ok && data.data?.organizations) setOrgs(data.data.organizations);
      } catch {
        /* non-fatal — the menu just stays empty */
      }
    })();
  }, []);

  useEffect(() => {
    const onClick = (e: MouseEvent) => {
      if (ref.current && !ref.current.contains(e.target as Node)) setOpen(false);
    };
    document.addEventListener('mousedown', onClick);
    return () => document.removeEventListener('mousedown', onClick);
  }, []);

  const active = orgs.find((o) => o.is_active) || orgs[0];

  // The org-of-one's auto-generated name ("Jane's Organization") is an
  // implementation detail the personal edition shouldn't surface — a personal
  // workspace is just "Personal". Real organizations show their actual name.
  const displayName = (o: Org) => (o.account_type === 'personal' ? 'Personal' : o.name);

  const handleSwitch = async (orgId: string) => {
    if (busy || (active && orgId === active.org_id)) {
      setOpen(false);
      return;
    }
    setBusy(true);
    const result = await switchOrg(orgId);
    if (result.success && result.home) {
      // Full reload so every org-scoped fetch re-runs under the new tenant.
      window.location.assign(result.home);
      return;
    }
    setBusy(false);
    setOpen(false);
  };

  if (!active) return null;

  return (
    <div className="relative hidden md:block" ref={ref}>
      <button
        type="button"
        onClick={() => setOpen((v) => !v)}
        title={displayName(active)}
        className="flex items-center gap-2 h-9 px-2.5 rounded-lg text-sm whitespace-nowrap hover:bg-ink-075 dark:hover:bg-ink-700 transition"
      >
        <span className="h-6 w-6 shrink-0 rounded-md bg-ink-1000 dark:bg-paper-0 text-paper-0 dark:text-ink-1000 flex items-center justify-center">
          {busy ? <Loader2 size={13} className="animate-spin" /> : <Building2 size={13} />}
        </span>
        <span className="max-w-32 truncate font-semibold text-ink-1000 dark:text-paper-0">{displayName(active)}</span>
        <ChevronsUpDown size={13} className="shrink-0 text-ink-500" />
      </button>

      {open && (
        <div className="absolute left-0 top-11 w-64 rounded-xl border border-ink-150 dark:border-ink-700 bg-paper-0 dark:bg-ink-900 shadow-lg z-modal p-1.5">
          <p className="px-2.5 py-1 text-[10px] font-bold uppercase tracking-widest text-ink-500">Workspaces</p>
          <div className="max-h-64 overflow-y-auto">
            {orgs.map((o) => (
              <button
                key={o.org_id}
                type="button"
                onClick={() => handleSwitch(o.org_id)}
                className="flex w-full items-center gap-2 rounded-lg px-2.5 py-2 text-left text-xs hover:bg-ink-075 dark:hover:bg-ink-700 transition"
              >
                <span className="h-6 w-6 shrink-0 rounded-md bg-ink-075 dark:bg-ink-700 text-ink-700 dark:text-ink-150 flex items-center justify-center text-[10px] font-bold">
                  {displayName(o).slice(0, 1).toUpperCase()}
                </span>
                <span className="min-w-0 flex-1">
                  <span className="block truncate font-semibold text-ink-1000 dark:text-paper-0">{displayName(o)}</span>
                  <span className="block truncate text-[10px] text-ink-500">
                    {o.account_type === 'personal' ? 'Your library' : o.role}
                  </span>
                </span>
                {o.is_active && <Check size={13} className="shrink-0 text-ink-1000 dark:text-paper-0" />}
              </button>
            ))}
          </div>
          <div className="mt-1 border-t border-ink-075 dark:border-ink-700 pt-1">
            <button
              type="button"
              onClick={() => {
                setOpen(false);
                window.dispatchEvent(new Event('open-create-org'));
              }}
              className="flex w-full items-center gap-2 rounded-lg px-2.5 py-2 text-left text-xs font-semibold text-ink-700 dark:text-ink-150 hover:bg-ink-075 dark:hover:bg-ink-700 transition"
            >
              <span className="h-6 w-6 shrink-0 rounded-md border border-dashed border-ink-300 dark:border-ink-700 flex items-center justify-center">
                <Plus size={12} />
              </span>
              Create organization
            </button>
          </div>
        </div>
      )}
    </div>
  );
}
export default WorkspaceSwitcher;
