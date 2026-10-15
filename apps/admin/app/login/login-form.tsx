"use client";

import { useState } from "react";
import { useRouter } from "next/navigation";
import QRCode from "qrcode";

type Step = "password" | "code" | "enroll" | "recovery";

const input = "w-full rounded-md border border-hairline-strong bg-surface px-3 py-2 text-sm outline-none focus:border-accent";
const button = "w-full rounded-md bg-action-primary px-3 py-2 text-sm font-medium text-action-primary-text hover:bg-action-primary-hover disabled:opacity-50";

async function post(step: string, body: unknown) {
  const res = await fetch(`/api/auth/${step}`, { method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify(body) });
  const json = await res.json().catch(() => ({}));
  return { ok: res.ok && json.ok, json };
}

export function LoginForm() {
  const router = useRouter();
  const [step, setStep] = useState<Step>("password");
  const [email, setEmail] = useState("");
  const [password, setPassword] = useState("");
  const [code, setCode] = useState("");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const [enroll, setEnroll] = useState<{ secret: string; qr: string } | null>(null);
  const [recovery, setRecovery] = useState<string[]>([]);

  const done = () => router.replace("/");

  async function submitPassword(e: React.FormEvent) {
    e.preventDefault();
    setBusy(true); setError("");
    const r = await post("login", { email, password });
    if (!r.ok) { setError(r.json.message || "Could not sign in."); setBusy(false); return; }
    if (r.json.purpose === "enroll") {
      const s = await post("enroll-start", {});
      if (!s.ok) { setError(s.json.message || "Could not start two-factor setup."); setBusy(false); return; }
      setEnroll({ secret: s.json.secret, qr: await QRCode.toDataURL(s.json.otpauth_url, { margin: 1, width: 192 }) });
      setStep("enroll");
    } else {
      setStep("code");
    }
    setBusy(false);
  }

  async function submitCode(e: React.FormEvent) {
    e.preventDefault();
    setBusy(true); setError("");
    const r = await post(step === "enroll" ? "enroll-confirm" : "verify", { code });
    if (!r.ok) { setError(r.json.message || "That code did not work."); setBusy(false); return; }
    if (r.json.recovery_codes?.length) { setRecovery(r.json.recovery_codes); setStep("recovery"); setBusy(false); return; }
    done();
  }

  if (step === "recovery") {
    return (
      <div className="space-y-4">
        <h1 className="text-base font-semibold">Save your recovery codes</h1>
        <p className="text-sm text-secondary">Each works once if you lose your authenticator. They are shown only now.</p>
        <ul className="grid grid-cols-2 gap-2 rounded-md border border-hairline bg-surface-subtle p-3 font-mono text-sm">
          {recovery.map((c) => <li key={c}>{c}</li>)}
        </ul>
        <button className={button} onClick={done}>I have saved them</button>
      </div>
    );
  }

  if (step === "password") {
    return (
      <form onSubmit={submitPassword} className="space-y-4">
        <label className="block text-sm">Email
          <input className={`${input} mt-1`} type="email" autoComplete="username" required value={email} onChange={(e) => setEmail(e.target.value)} />
        </label>
        <label className="block text-sm">Password
          <input className={`${input} mt-1`} type="password" autoComplete="current-password" required value={password} onChange={(e) => setPassword(e.target.value)} />
        </label>
        {error && <p role="alert" className="text-sm text-danger">{error}</p>}
        <button className={button} disabled={busy}>{busy ? "Checking…" : "Continue"}</button>
      </form>
    );
  }

  return (
    <form onSubmit={submitCode} className="space-y-4">
      {step === "enroll" && enroll && (
        <div className="space-y-3">
          <h1 className="text-base font-semibold">Set up two-factor sign-in</h1>
          <p className="text-sm text-secondary">Scan this with an authenticator app (1Password, Authy, Google Authenticator), then enter the 6-digit code.</p>
          {/* eslint-disable-next-line @next/next/no-img-element */}
          <img src={enroll.qr} alt="Two-factor setup QR code" width={192} height={192} className="rounded-md border border-hairline bg-white" />
          <p className="break-all font-mono text-xs text-muted">Or enter this key: {enroll.secret}</p>
        </div>
      )}
      <label className="block text-sm">{step === "enroll" ? "Code from the app" : "Authenticator code (or a recovery code)"}
        <input className={`${input} mt-1 tracking-widest`} inputMode="numeric" autoComplete="one-time-code" required autoFocus value={code} onChange={(e) => setCode(e.target.value)} />
      </label>
      {error && <p role="alert" className="text-sm text-danger">{error}</p>}
      <button className={button} disabled={busy}>{busy ? "Checking…" : step === "enroll" ? "Turn on and sign in" : "Sign in"}</button>
    </form>
  );
}
