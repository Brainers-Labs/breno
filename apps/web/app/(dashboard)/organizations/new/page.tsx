"use client";

import React, { useState } from "react";
import { useRouter } from "next/navigation";
import { Building2, ArrowLeft, AlertCircle, Loader2 } from "lucide-react";
import { useAuth } from "@/contexts/auth-context";

// Create a new organization and switch into it as Admin. Reachable from the org
// switcher; this is the personal→organization upgrade path (Aisha's journey).
export default function NewOrganizationPage() {
  const { createOrg } = useAuth();
  const router = useRouter();
  const [name, setName] = useState("");
  const [accountType, setAccountType] = useState<"organization" | "personal">("organization");
  const [error, setError] = useState("");
  const [loading, setLoading] = useState(false);

  const handleSubmit = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!name.trim() || loading) return;
    setLoading(true);
    setError("");
    const result = await createOrg(name.trim(), accountType);
    if (result.success && result.home) {
      // Full reload so the new tenant's server components render fresh.
      window.location.assign(result.home);
      return;
    }
    setError(result.error || "Could not create organization.");
    setLoading(false);
  };

  return (
    <div className="max-w-xl mx-auto px-4 py-10 font-sans">
      <button
        type="button"
        onClick={() => router.back()}
        className="flex items-center gap-1.5 text-xs font-semibold text-ink-500 hover:text-ink-900 dark:text-slate-400 dark:hover:text-slate-100 mb-6"
      >
        <ArrowLeft size={14} /> Back
      </button>

      <div className="flex items-center gap-3 mb-6">
        <span className="h-11 w-11 rounded-lg bg-ink-1000 dark:bg-paper-0 text-white dark:text-ink-1000 flex items-center justify-center">
          <Building2 size={20} />
        </span>
        <div>
          <h1 className="text-lg font-bold tracking-tight text-ink-1000 dark:text-slate-100">Create an organization</h1>
          <p className="text-xs text-ink-500 dark:text-slate-400">
            You&apos;ll be its Admin and switch into it right away.
          </p>
        </div>
      </div>

      {error && (
        <div className="flex items-center gap-2 p-3 mb-4 rounded-lg border border-rose-200 bg-rose-50 text-xs text-rose-600">
          <AlertCircle size={14} />
          <span>{error}</span>
        </div>
      )}

      <form onSubmit={handleSubmit} className="space-y-5">
        <div className="space-y-1.5">
          <label className="text-xs font-semibold text-ink-700 dark:text-slate-300">Organization name</label>
          <input
            type="text"
            value={name}
            onChange={(e) => setName(e.target.value)}
            placeholder="Acme Inc."
            autoFocus
            className="w-full rounded-lg border border-ink-150 dark:border-slate-700 bg-white dark:bg-slate-900 px-3 py-2 text-sm text-ink-1000 dark:text-slate-100 focus:outline-none focus:ring-2 focus:ring-ink-900/20 dark:focus:ring-slate-100/20"
          />
        </div>

        <div className="space-y-1.5">
          <label className="text-xs font-semibold text-ink-700 dark:text-slate-300">Edition</label>
          <div className="grid grid-cols-2 gap-3">
            <button
              type="button"
              onClick={() => setAccountType("organization")}
              className={`flex flex-col items-start p-3 rounded-lg border text-left transition-all ${
                accountType === "organization"
                  ? "border-ink-1000 dark:border-paper-0 bg-ink-075 dark:bg-slate-800"
                  : "border-ink-150 dark:border-slate-700 hover:bg-ink-075 dark:hover:bg-slate-800/50"
              }`}
            >
              <span className="text-xs font-bold text-ink-1000 dark:text-slate-100">Organization</span>
              <span className="text-[10px] text-ink-500 dark:text-slate-400 mt-0.5">For a team — dashboard, members, governance</span>
            </button>
            <button
              type="button"
              onClick={() => setAccountType("personal")}
              className={`flex flex-col items-start p-3 rounded-lg border text-left transition-all ${
                accountType === "personal"
                  ? "border-ink-1000 dark:border-paper-0 bg-ink-075 dark:bg-slate-800"
                  : "border-ink-150 dark:border-slate-700 hover:bg-ink-075 dark:hover:bg-slate-800/50"
              }`}
            >
              <span className="text-xs font-bold text-ink-1000 dark:text-slate-100">Personal</span>
              <span className="text-[10px] text-ink-500 dark:text-slate-400 mt-0.5">A separate personal brain — opens on Cards</span>
            </button>
          </div>
        </div>

        <button
          type="submit"
          disabled={loading || !name.trim()}
          className="w-full flex items-center justify-center gap-2 rounded-btn bg-ink-1000 dark:bg-paper-0 text-white dark:text-ink-1000 font-bold text-sm py-2.5 disabled:opacity-50 transition-opacity"
        >
          {loading ? <Loader2 size={16} className="animate-spin" /> : null}
          {loading ? "Creating…" : "Create organization"}
        </button>
      </form>
    </div>
  );
}
