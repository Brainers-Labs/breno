"use client";

import { useState } from "react";
import { useRouter } from "next/navigation";

type Kind = "suspend" | "reactivate" | "grant";

const input = "w-full rounded-md border border-hairline-strong bg-surface px-3 py-2 text-sm outline-none focus:border-accent";

// Every action asks for a written reason and a fresh code from the administrator's
// authenticator; the API checks both again, and writes the audit.
export function WorkspaceActions({ id, status }: { id: string; status: string }) {
  const [open, setOpen] = useState<Kind | null>(null);
  const [reason, setReason] = useState("");
  const [code, setCode] = useState("");
  const [coins, setCoins] = useState("");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const router = useRouter();

  const titles: Record<Kind, string> = { suspend: "Suspend workspace", reactivate: "Reactivate workspace", grant: "Grant coins" };

  async function submit(e: React.FormEvent) {
    e.preventDefault();
    if (!open) return;
    setBusy(true); setError("");
    const res = await fetch(`/api/admin/workspaces/${id}/${open}`, {
      method: "POST", headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ reason, totp_code: code, ...(open === "grant" ? { coins: Number(coins), request_id: crypto.randomUUID() } : {}) }),
    });
    const j = await res.json().catch(() => ({}));
    setBusy(false);
    if (!res.ok) { setError(j?.error?.message || "Could not complete that."); return; }
    setOpen(null); setReason(""); setCode(""); setCoins("");
    router.refresh();
  }

  const btn = "rounded-md border border-hairline-strong bg-surface px-3 py-1.5 text-sm hover:bg-surface-subtle";
  return (
    <>
      <div className="flex gap-2">
        <button className={btn} onClick={() => setOpen("grant")}>Grant coins</button>
        {status === "suspended"
          ? <button className={btn} onClick={() => setOpen("reactivate")}>Reactivate</button>
          : <button className={`${btn} text-danger`} onClick={() => setOpen("suspend")}>Suspend</button>}
      </div>
      {open && (
        <div className="fixed inset-0 z-50 grid place-items-center bg-black/40 p-4" role="dialog" aria-modal="true" aria-label={titles[open]}>
          <form onSubmit={submit} className="w-full max-w-md space-y-4 rounded-lg border border-hairline bg-surface p-5 shadow-card">
            <h2 className="text-base font-semibold">{titles[open]}</h2>
            {open === "suspend" && <p className="text-sm text-secondary">Members and tokens of this workspace are refused until it is reactivated.</p>}
            {open === "grant" && (
              <label className="block text-sm">Coins (1 to 1,000,000)
                <input className={`${input} mt-1`} type="number" min={1} max={1000000} required value={coins} onChange={(e) => setCoins(e.target.value)} />
              </label>
            )}
            <label className="block text-sm">Reason (kept in the audit)
              <textarea className={`${input} mt-1`} rows={3} minLength={10} required value={reason} onChange={(e) => setReason(e.target.value)} />
            </label>
            <label className="block text-sm">Code from your authenticator
              <input className={`${input} mt-1 tracking-widest`} inputMode="numeric" autoComplete="one-time-code" required value={code} onChange={(e) => setCode(e.target.value)} />
            </label>
            {error && <p role="alert" className="text-sm text-danger">{error}</p>}
            <div className="flex justify-end gap-2">
              <button type="button" className={btn} onClick={() => { setOpen(null); setError(""); }}>Cancel</button>
              <button className="rounded-md bg-action-primary px-3 py-1.5 text-sm font-medium text-action-primary-text disabled:opacity-50" disabled={busy}>{busy ? "Working…" : "Confirm"}</button>
            </div>
          </form>
        </div>
      )}
    </>
  );
}
