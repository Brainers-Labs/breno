"use client";

import React, { useState } from "react";
import { useRouter } from "next/navigation";
import { Building2, ArrowLeft, AlertCircle, Loader2 } from "lucide-react";
import { useAuth } from "@/contexts/auth-context";

// Create another workspace and switch into it as its owner. Reachable from the
// workspace switcher. Every workspace is the same product; invite people once
// it exists.
export default function NewOrganizationPage() {
  const { createOrg } = useAuth();
  const router = useRouter();
  const [name, setName] = useState("");
  const [error, setError] = useState("");
  const [loading, setLoading] = useState(false);

  const handleSubmit = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!name.trim() || loading) return;
    setLoading(true);
    setError("");
    const result = await createOrg(name.trim());
    if (result.success && result.home) {
      // Full reload so the new tenant's server components render fresh.
      window.location.assign(result.home);
      return;
    }
    setError(result.error || "Could not create workspace.");
    setLoading(false);
  };

  return (
    <div className="max-w-xl mx-auto px-4 py-10 font-sans">
      <button
        type="button"
        onClick={() => router.back()}
        className="flex items-center gap-1.5 text-xs font-semibold text-secondary hover:text-primary mb-6"
      >
        <ArrowLeft size={14} /> Back
      </button>

      <div className="flex items-center gap-3 mb-6">
        <span className="h-11 w-11 rounded-lg bg-brand-forest dark:bg-brand-white text-inverted flex items-center justify-center">
          <Building2 size={20} />
        </span>
        <div>
          <h1 className="text-lg font-bold tracking-tight text-primary">Create a workspace</h1>
          <p className="text-xs text-secondary">
            You&apos;ll own it and switch into it right away. Invite people whenever you&apos;re ready.
          </p>
        </div>
      </div>

      {error && (
        <div className="flex items-center gap-2 p-3 mb-4 rounded-lg border border-hairline bg-surface-subtle text-xs text-secondary">
          <AlertCircle size={14} />
          <span>{error}</span>
        </div>
      )}

      <form onSubmit={handleSubmit} className="space-y-5">
        <div className="space-y-1.5">
          <label className="text-xs font-semibold text-secondary">Workspace name</label>
          <input
            type="text"
            value={name}
            onChange={(e) => setName(e.target.value)}
            placeholder="Acme Inc."
            autoFocus
            className="w-full rounded-lg border border-hairline bg-surface px-3 py-2 text-sm text-primary focus:outline-none focus:ring-2 focus:ring-hairline-strong"
          />
        </div>

        <button
          type="submit"
          disabled={loading || !name.trim()}
          className="w-full flex items-center justify-center gap-2 rounded-btn bg-action-primary text-action-primary-text font-bold text-sm py-2.5 disabled:opacity-50 transition-opacity"
        >
          {loading ? <Loader2 size={16} className="animate-spin" /> : null}
          {loading ? "Creating…" : "Create workspace"}
        </button>
      </form>
    </div>
  );
}
