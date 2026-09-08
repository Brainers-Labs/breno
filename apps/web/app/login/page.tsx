'use client';

import React, { Suspense, useEffect, useState } from 'react';
import { KeyRound, Mail, Building2, AlertCircle, Loader2, Quote, Network, ShieldCheck } from 'lucide-react';
import { useRouter, useSearchParams } from 'next/navigation';
import Link from 'next/link';
import { useAuth } from '@/contexts/auth-context';
import { getStoredUser } from '@/lib/auth';
import { OAuthButtons } from '@/components/auth/oauth-buttons';
import { Logo } from '@/components/brand/Logo';

interface SSOConfig {
  enabled: boolean;
  client_id?: string;
  authorization_endpoint?: string;
}

const PITCH_POINTS = [
  { icon: Quote, text: 'Ask anything, get answers with real citations back to your own sources' },
  { icon: Network, text: 'Everything you capture connects itself into a living knowledge graph' },
  { icon: ShieldCheck, text: 'Enterprise-hardened: multi-tenancy, RBAC, full audit trails, and SSO' },
];

// useSearchParams() requires a Suspense boundary during static prerender —
// this used to be silently satisfied by the app's root loading.tsx (now
// removed since it was causing a full-screen splash on every navigation).
export default function LoginPage() {
  return (
    <Suspense fallback={null}>
      <LoginPageInner />
    </Suspense>
  );
}

function LoginPageInner() {
  const [email, setEmail] = useState('');
  const [password, setPassword] = useState('');
  const [error, setError] = useState('');
  const [loading, setLoading] = useState(false);
  const [sso, setSso] = useState<SSOConfig | null>(null);
  const router = useRouter();
  const searchParams = useSearchParams();
  const { login } = useAuth();

  // The SSO button appears only when the backend has an IdP configured.
  useEffect(() => {
    fetch('/api/auth/oidc/config')
      .then(r => r.json())
      .then(d => setSso(d.data ?? null))
      .catch(() => setSso(null));
  }, []);

  const startSSO = () => {
    if (!sso?.enabled || !sso.authorization_endpoint || !sso.client_id) return;
    // Implicit id_token flow: state guards the round trip; the backend
    // verifies the token's signature/issuer/audience/expiry on exchange.
    const state = crypto.randomUUID();
    const nonce = crypto.randomUUID();
    sessionStorage.setItem('oidc_state', state);
    sessionStorage.setItem('oidc_nonce', nonce);
    const params = new URLSearchParams({
      response_type: 'id_token',
      response_mode: 'fragment',
      client_id: sso.client_id,
      redirect_uri: `${window.location.origin}/oidc/callback`,
      scope: 'openid email profile',
      state,
      nonce,
    });
    window.location.href = `${sso.authorization_endpoint}?${params.toString()}`;
  };

  const handleLogin = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!email || !password) return;

    setLoading(true);
    setError('');

    const result = await login(email, password);

    if (result.success) {
      // A personal brain opens on its cards, an organization on its dashboard.
      const isPersonal = getStoredUser()?.account_type === 'personal';
      const home = isPersonal ? '/library' : '/dashboard';
      const requested = searchParams.get('redirect');
      // A stale bookmark, shared link, or expired session can bounce a
      // logged-out visitor here with ?redirect=/dashboard (or /admin,
      // /governance, /trust) attached by middleware.ts before we know who
      // they are. Never send a personal account into one of those org-only
      // surfaces just because that's what the URL happened to say.
      const isOrgOnlyPath = (path: string) =>
        path === '/dashboard' || path.startsWith('/dashboard/') ||
        path.startsWith('/governance') || path.startsWith('/admin') || path.startsWith('/trust');
      const redirect = requested && !(isPersonal && isOrgOnlyPath(requested)) ? requested : home;
      router.push(redirect);
    } else {
      setError(result.error || 'Authentication failed. Please verify credentials.');
    }

    setLoading(false);
  };

  return (
    <div className="mx-auto flex w-full max-w-6xl items-center justify-between gap-16">
      {/* Left: brand narrative — hidden below lg, this is what makes the split read as
          "background on the left, card on the right" rather than just an off-center card. */}
      <div className="relative z-10 hidden max-w-lg flex-1 lg:block">
        <span className="text-[11px] font-bold uppercase tracking-[0.2em] text-violet/80">
          The Operating System for Human Intelligence
        </span>
        <h1 className="mt-4 font-display text-4xl font-bold leading-[1.1] tracking-tight text-white xl:text-5xl">
          Sign in to your second brain.
        </h1>
        <p className="mt-5 text-[15px] leading-relaxed text-white/60">
          Breno captures everything you save, connects it into a living knowledge graph, and
          answers your questions with real citations — not guesses. Built for individuals,
          and hardened for the enterprises that run on it.
        </p>
        <ul className="mt-8 space-y-4">
          {PITCH_POINTS.map(({ icon: Icon, text }) => (
            <li key={text} className="flex items-start gap-3">
              <span className="flex h-8 w-8 shrink-0 items-center justify-center rounded-lg border border-white/10 bg-white/[0.05] text-violet">
                <Icon size={15} />
              </span>
              <span className="pt-1.5 text-sm text-white/70">{text}</span>
            </li>
          ))}
        </ul>
      </div>

      {/* Right: the glass card */}
      <div className="relative z-10 w-full max-w-md shrink-0">
        <div className="rounded-3xl border border-white/10 bg-[#090b10]/90 p-8 shadow-2xl shadow-black/40 backdrop-blur-xl">
          <div className="flex flex-col items-center justify-center text-center">
            <Logo size={34} className="mb-4" />
            <h2 className="text-lg font-bold tracking-tight text-white leading-tight">Welcome back</h2>
            <p className="text-xs text-white/50 mt-1">Sign in to pick up where you left off</p>
          </div>

          {error && (
            <div className="mt-6 flex items-center gap-2 p-3 rounded-lg border border-error/30 bg-error/10 text-xs text-error">
              <AlertCircle size={14} className="shrink-0" />
              <span>{error}</span>
            </div>
          )}

          <form className="mt-6 space-y-4" onSubmit={handleLogin}>
            <div className="flex flex-col gap-1.5">
              <label className="text-xs font-semibold text-white/50">Email address</label>
              <div className="relative flex items-center">
                <Mail size={16} className="absolute left-4 text-white/30 pointer-events-none" />
                <input
                  type="email"
                  placeholder="you@example.com"
                  value={email}
                  onChange={(e) => setEmail(e.target.value)}
                  required
                  className="w-full rounded-xl border border-white/10 bg-white/[0.04] pl-11 pr-4 py-2.5 text-sm text-white placeholder:text-white/25 transition focus:outline-none focus:border-violet/50 focus:bg-white/[0.06]"
                />
              </div>
            </div>

            <div className="flex flex-col gap-1.5">
              <label className="text-xs font-semibold text-white/50">Password</label>
              <div className="relative flex items-center">
                <KeyRound size={16} className="absolute left-4 text-white/30 pointer-events-none" />
                <input
                  type="password"
                  placeholder="••••••••••••"
                  value={password}
                  onChange={(e) => setPassword(e.target.value)}
                  required
                  className="w-full rounded-xl border border-white/10 bg-white/[0.04] pl-11 pr-4 py-2.5 text-sm text-white placeholder:text-white/25 transition focus:outline-none focus:border-violet/50 focus:bg-white/[0.06]"
                />
              </div>
            </div>

            <div className="flex justify-end">
              <Link href="/forgot-password" className="text-xs text-white/50 hover:text-white/80 font-semibold transition">
                Forgot password?
              </Link>
            </div>

            <button
              type="submit"
              disabled={loading}
              className="w-full flex items-center justify-center gap-2 rounded-xl bg-gradient-to-r from-violet to-electric px-4 py-2.5 text-sm font-bold text-white shadow-lg shadow-violet/20 transition hover:brightness-110 disabled:opacity-50"
            >
              {loading && <Loader2 size={15} className="animate-spin" />}
              {loading ? 'Signing in…' : 'Sign in'}
            </button>
          </form>

          {sso?.enabled && (
            <>
              <div className="mt-5 flex items-center gap-3">
                <div className="flex-1 h-px bg-white/10" />
                <span className="text-[10px] uppercase font-bold tracking-wider text-white/30">or</span>
                <div className="flex-1 h-px bg-white/10" />
              </div>
              <button
                type="button"
                onClick={startSSO}
                className="mt-4 w-full flex items-center justify-center gap-2 rounded-xl border border-white/10 bg-white/[0.04] py-2.5 text-sm font-semibold text-white/80 transition hover:bg-white/[0.08]"
              >
                <Building2 size={16} />
                Sign in with SSO
              </button>
            </>
          )}

          <div className="mt-4">
            <OAuthButtons />
          </div>

          <p className="mt-6 text-xs text-center text-white/40">
            Don&apos;t have an account?{' '}
            <Link href="/register" className="text-white/80 hover:text-white font-semibold transition">
              Create one
            </Link>
          </p>
        </div>
      </div>
    </div>
  );
}
