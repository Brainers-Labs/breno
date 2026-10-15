"use client";

import { useState } from "react";
import { useRouter } from "next/navigation";

const input = "w-full rounded-md border border-hairline-strong bg-surface px-3 py-2 text-sm outline-none focus:border-accent";

export function PasswordForm() {
  const [current, setCurrent] = useState("");
  const [next, setNext] = useState("");
  const [msg, setMsg] = useState<{ ok: boolean; text: string } | null>(null);
  const [busy, setBusy] = useState(false);
  const router = useRouter();

  async function submit(e: React.FormEvent) {
    e.preventDefault();
    setBusy(true); setMsg(null);
    const res = await fetch("/api/auth/password", { method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify({ current, next }) });
    const j = await res.json().catch(() => ({}));
    setBusy(false);
    if (!res.ok || !j.ok) { setMsg({ ok: false, text: j.message || "Could not change the password." }); return; }
    setMsg({ ok: true, text: "Password changed. Other sessions were signed out." });
    setCurrent(""); setNext("");
    router.refresh();
    setTimeout(() => router.push("/"), 800);
  }

  return (
    <form onSubmit={submit} className="max-w-md space-y-4">
      <h2 className="text-base font-semibold">Change password</h2>
      <label className="block text-sm">Current password<input className={`${input} mt-1`} type="password" autoComplete="current-password" required value={current} onChange={(e) => setCurrent(e.target.value)} /></label>
      <label className="block text-sm">New password (12 characters or more)<input className={`${input} mt-1`} type="password" autoComplete="new-password" minLength={12} required value={next} onChange={(e) => setNext(e.target.value)} /></label>
      {msg && <p role={msg.ok ? "status" : "alert"} className={msg.ok ? "text-sm text-success" : "text-sm text-danger"}>{msg.text}</p>}
      <button disabled={busy} className="rounded-md bg-action-primary px-4 py-2 text-sm font-medium text-action-primary-text disabled:opacity-50">{busy ? "Saving…" : "Change password"}</button>
    </form>
  );
}
