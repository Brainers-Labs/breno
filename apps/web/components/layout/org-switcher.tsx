"use client";

import React, { useEffect, useRef, useState } from "react";
import { useRouter } from "next/navigation";
import { Building2, Check, ChevronsUpDown, Plus, Loader2 } from "lucide-react";
import { useAuth } from "@/contexts/auth-context";

interface Org {
  org_id: string;
  name: string;
  account_type: string;
  plan: string;
  role: string;
  is_active: boolean;
}

// The organization switcher: lists every org the user belongs to and re-mints
// the session on selection. Shown in the sidebar header. Below lg the sidebar is
// an icon rail, so `collapsed` renders just the building glyph.
export const OrgSwitcher: React.FC<{ collapsed?: boolean }> = ({ collapsed }) => {
  const { switchOrg } = useAuth();
  const router = useRouter();
  const [orgs, setOrgs] = useState<Org[]>([]);
  const [open, setOpen] = useState(false);
  const [busy, setBusy] = useState(false);
  const ref = useRef<HTMLDivElement>(null);

  const load = React.useCallback(async () => {
    try {
      // Workspace vocabulary alias (arch §7.3/§8.1) — try /workspaces first,
      // fall back to /organizations for backward compat with existing backend.
      let data: any = null;
      let res = await fetch("/api/workspaces");
      if (res.ok) {
        data = await res.json();
        const list = data.data?.workspaces || data.data?.organizations;
        if (list) {
          setOrgs(list.map((o: any) => ({
            org_id: o.workspace_id || o.org_id,
            name: o.name,
            account_type: o.type || o.account_type,
            plan: o.plan,
            role: o.role,
            is_active: o.is_active,
          })));
          return;
        }
      }
      res = await fetch("/api/organizations");
      data = await res.json();
      if (res.ok && data.data?.organizations) setOrgs(data.data.organizations);
    } catch {
      /* non-fatal — switcher just stays empty */
    }
  }, []);

  useEffect(() => {
    load();
  }, [load]);

  // Close on outside click.
  useEffect(() => {
    const onClick = (e: MouseEvent) => {
      if (ref.current && !ref.current.contains(e.target as Node)) setOpen(false);
    };
    document.addEventListener("mousedown", onClick);
    return () => document.removeEventListener("mousedown", onClick);
  }, []);

  const active = orgs.find((o) => o.is_active) || orgs[0];

  const handleSwitch = async (orgId: string) => {
    if (busy || (active && orgId === active.org_id)) {
      setOpen(false);
      return;
    }
    setBusy(true);
    const result = await switchOrg(orgId);
    if (result.success && result.home) {
      // Full reload so every org-scoped server component re-fetches under the
      // new tenant; a soft push would keep stale RSC payloads.
      window.location.assign(result.home);
      return;
    }
    setBusy(false);
    setOpen(false);
  };

  // Nothing to switch between and only one org: still show the name, no chevron.
  const showChevron = orgs.length > 1;

  return (
    <div className="relative" ref={ref}>
      <button
        type="button"
        onClick={() => orgs.length > 0 && setOpen((v) => !v)}
        title={active ? (active.account_type === "personal" ? "Personal" : active.name) : undefined}
        className={`group flex items-center gap-2 w-full rounded-md px-2 py-2 text-left transition-colors duration-150 hover:bg-slate-50 dark:hover:bg-white/[0.08] ${
          collapsed ? "justify-center" : "justify-center lg:justify-start"
        }`}
      >
        <span className="h-7 w-7 flex-shrink-0 rounded-md bg-slate-900 dark:bg-white/90 text-white dark:text-av-canvas flex items-center justify-center">
          {busy ? <Loader2 size={14} className="animate-spin" /> : <Building2 size={14} />}
        </span>
        {!collapsed && (
          <span className="hidden lg:flex flex-1 min-w-0 items-center justify-between gap-1">
            <span className="min-w-0">
              <span className="block truncate text-xs font-bold text-slate-800 dark:text-white">
                {active ? (active.account_type === "personal" ? "Personal" : active.name) : "No organization"}
              </span>
              {active && active.account_type !== "personal" && (
                <span className="block truncate text-[10px] font-semibold uppercase tracking-wide text-slate-400">
                  {active.role}
                </span>
              )}
            </span>
            {showChevron && <ChevronsUpDown size={14} className="flex-shrink-0 text-slate-400" />}
          </span>
        )}
      </button>

      {open && (
        <div className="absolute left-0 top-full mt-1 w-60 max-w-[calc(100vw-2rem)] rounded-lg border border-slate-200 dark:border-white/[0.08] bg-white dark:bg-av-surface shadow-elevated z-modal p-1.5">
          <p className="px-2 py-1 text-[10px] font-bold uppercase tracking-widest text-slate-400">
            Workspaces
          </p>
          <div className="max-h-64 overflow-y-auto custom-scrollbar">
            {orgs.map((o) => (
              <button
                key={o.org_id}
                type="button"
                onClick={() => handleSwitch(o.org_id)}
                className="flex w-full items-center gap-2 rounded-md px-2 py-2 text-left text-xs hover:bg-slate-50 dark:hover:bg-white/[0.08]"
              >
                <span className="h-6 w-6 flex-shrink-0 rounded bg-slate-100 dark:bg-white/[0.06] text-slate-600 dark:text-av-mist flex items-center justify-center text-[10px] font-bold">
                  {o.account_type === "personal" ? "P" : o.name.slice(0, 1).toUpperCase()}
                </span>
                <span className="min-w-0 flex-1">
                  <span className="block truncate font-semibold text-slate-800 dark:text-white">
                    {o.account_type === "personal" ? "Personal" : o.name}
                  </span>
                  {o.account_type !== "personal" && (
                    <span className="block truncate text-[10px] text-slate-400">{o.role}</span>
                  )}
                </span>
                {o.is_active && <Check size={14} className="flex-shrink-0 text-slate-900 dark:text-white" />}
              </button>
            ))}
          </div>
          {active?.account_type !== "personal" && (
            <div className="mt-1 border-t border-slate-100 dark:border-white/[0.08] pt-1">
              <button
                type="button"
                onClick={() => {
                  setOpen(false);
                  router.push("/organizations/new");
                }}
                className="flex w-full items-center gap-2 rounded-md px-2 py-2 text-left text-xs font-semibold text-slate-700 dark:text-white hover:bg-slate-50 dark:hover:bg-white/[0.08]"
              >
                <span className="h-6 w-6 flex-shrink-0 rounded border border-dashed border-slate-300 dark:border-white/[0.14] flex items-center justify-center">
                  <Plus size={13} />
                </span>
                Create organization
              </button>
            </div>
          )}
        </div>
      )}
    </div>
  );
};

export default OrgSwitcher;
