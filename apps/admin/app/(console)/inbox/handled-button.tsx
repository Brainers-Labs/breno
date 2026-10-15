"use client";

import { useState } from "react";
import { useRouter } from "next/navigation";

export function HandledButton({ id }: { id: string }) {
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const router = useRouter();
  async function go() {
    setBusy(true); setError("");
    const res = await fetch(`/api/admin/inbox/${id}/handled`, { method: "POST", headers: { "Content-Type": "application/json" }, body: "{}" });
    setBusy(false);
    if (!res.ok) { setError(res.status === 403 ? "Your role is read-only." : "Could not update."); return; }
    router.refresh();
  }
  return (
    <span className="flex items-center gap-2">
      {error && <span className="text-xs text-danger">{error}</span>}
      <button onClick={go} disabled={busy} className="rounded-md border border-hairline-strong bg-surface px-3 py-1.5 text-sm hover:bg-surface-subtle disabled:opacity-50">Mark handled</button>
    </span>
  );
}
