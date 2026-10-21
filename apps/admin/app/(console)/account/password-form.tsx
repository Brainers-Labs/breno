"use client";

import { useState } from "react";
import { useRouter } from "next/navigation";

const input = "field";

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
      <h2 className="font-display text-lg font-bold tracking-[-0.02em]">Change password</h2>
      <label className="block"><span className="field-label">Current password</span><input className={input} type="password" autoComplete="current-password" required value={current} onChange={(e) => setCurrent(e.target.value)} /></label>
      <label className="block"><span className="field-label">New password (12 characters or more)</span><input className={input} type="password" autoComplete="new-password" minLength={12} required value={next} onChange={(e) => setNext(e.target.value)} /></label>
      {msg && <p role={msg.ok ? "status" : "alert"} className={msg.ok ? "text-sm text-success" : "text-sm text-danger"}>{msg.text}</p>}
      <button disabled={busy} className="btn btn-primary">{busy ? "Saving…" : "Change password"}</button>
    </form>
  );
}
