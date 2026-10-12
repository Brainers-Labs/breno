'use client';

import React, { Suspense, useEffect, useState } from 'react';
import {
  User,
  Lock,
  Eye,
  EyeOff,
  Building2,
  AlertCircle,
  Loader2,
  ShieldCheck,
  Sparkles,
  ArrowRight,
} from 'lucide-react';
import { useRouter, useSearchParams } from 'next/navigation';
import Link from 'next/link';
import { useAuth } from '@/contexts/auth-context';
import { OAuthButtons } from '@/components/auth/oauth-buttons';
import { Logo } from '@/components/brand/Logo';
import { rememberPostLoginRedirect } from '@/lib/post-login-redirect';

interface SSOConfig {
  enabled: boolean;
  client_id?: string;
  authorization_endpoint?: string;
}

export default function LoginPage() {
  return (
    <Suspense fallback={null}>
      <LoginPageInner />
    </Suspense>
  );
}

function LoginPageInner() {
  const router = useRouter();
  const searchParams = useSearchParams();
  const { login, verifyMFA } = useAuth();
  const [mfaToken, setMfaToken] = useState<string | null>(null);
  const [mfaCode, setMfaCode] = useState('');

  const [email, setEmail] = useState(() => searchParams.get('email') || '');
  const [password, setPassword] = useState(() => searchParams.get('password') || '');
  const [showPassword, setShowPassword] = useState(false);
  const [error, setError] = useState('');
  const [loading, setLoading] = useState(false);
  const [sso, setSso] = useState<SSOConfig | null>(null);

  useEffect(() => {
    const qEmail = searchParams.get('email');
    const qPass = searchParams.get('password');
    if (qEmail) setEmail(qEmail);
    if (qPass) setPassword(qPass);
  }, [searchParams]);

  useEffect(() => {
    fetch('/api/auth/oidc/config')
      .then((r) => r.json())
      .then((d) => setSso(d.data ?? null))
      .catch(() => setSso(null));
  }, []);

  const performLogin = async (targetEmail: string, targetPass: string) => {
    if (!targetEmail.trim()) {
      setError('Please enter your work email address.');
      return;
    }
    if (!targetPass) {
      setError('Please enter your password.');
      return;
    }

    setLoading(true);
    setError('');

    try {
      const result = await login(targetEmail.trim(), targetPass);

      if (result.mfaToken) {
        setMfaToken(result.mfaToken);
        setEmail(targetEmail.trim());
        setLoading(false);
        return;
      }
      if (result.success) {
        const requested = searchParams.get('redirect');
        const redirect = requested && requested.startsWith('/') && !requested.startsWith('//') ? requested : '/knowledge';
        window.location.replace(redirect);
      } else {
        setError(result.error || 'Invalid credentials. Please verify your email and password.');
        setLoading(false);
      }
    } catch (err: any) {
      setError(err?.message || 'Login failed. Please try again.');
      setLoading(false);
    }
  };

  const handleFormSubmit = async (e?: React.SyntheticEvent) => {
    if (e) {
      e.preventDefault();
      e.stopPropagation();
    }
    const emailEl = document.getElementById('email') as HTMLInputElement | null;
    const passEl = document.getElementById('password') as HTMLInputElement | null;
    const targetEmail = (emailEl?.value || email).trim();
    const targetPass = passEl?.value || password;

    await performLogin(targetEmail, targetPass);
  };

  const startSSO = () => {
    if (!sso?.enabled || !sso.authorization_endpoint || !sso.client_id) return;
    const state = crypto.randomUUID();
    const nonce = crypto.randomUUID();
    sessionStorage.setItem('oidc_state', state);
    sessionStorage.setItem('oidc_nonce', nonce);
    rememberPostLoginRedirect();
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

  const finishMFA = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!mfaToken) return;
    setLoading(true);
    setError('');
    const res = await verifyMFA(mfaToken, mfaCode.trim(), email.trim());
    if (res.success) {
      const requested = searchParams.get('redirect');
      window.location.replace(requested && requested.startsWith('/') && !requested.startsWith('//') ? requested : '/knowledge');
      return;
    }
    setError(res.error || 'That code didn’t work');
    if (res.error?.toLowerCase().includes('expired')) setMfaToken(null);
    setLoading(false);
  };

  if (mfaToken) {
    return (
      <div className="flex min-h-screen items-center justify-center bg-canvas p-4">
        <form onSubmit={finishMFA} className="w-full max-w-sm rounded-[16px] border border-hairline bg-surface p-6 shadow-elevated">
          <h1 className="text-xl font-semibold text-primary">Two-factor authentication</h1>
          <p className="mt-1 text-sm text-secondary">Enter the 6-digit code from your authenticator app, or one of your recovery codes.</p>
          <input
            autoFocus
            inputMode="text"
            autoComplete="one-time-code"
            value={mfaCode}
            onChange={(e) => setMfaCode(e.target.value)}
            placeholder="123 456"
            aria-label="Authentication code"
            className="mt-5 w-full rounded-[10px] border border-hairline bg-surface px-3 py-2.5 text-center text-lg tracking-[0.3em] text-primary outline-none focus:border-action-primary"
          />
          {error && (
            <p role="alert" className="mt-3 text-sm text-primary">
              <span className="font-semibold">Error: </span>
              {error}
            </p>
          )}
          <button
            type="submit"
            disabled={loading || mfaCode.trim().length < 6}
            className="mt-5 h-10 w-full rounded-full bg-action-primary text-sm font-semibold text-action-primary-text hover:bg-action-primary-hover disabled:opacity-50"
          >
            {loading ? 'Checking…' : 'Verify and sign in'}
          </button>
          <button type="button" onClick={() => { setMfaToken(null); setMfaCode(''); setError(''); }} className="mt-3 w-full text-center text-xs font-semibold text-secondary hover:text-primary">
            Back to sign in
          </button>
        </form>
      </div>
    );
  }

  return (
    <div className="flex flex-col lg:flex-row min-h-screen w-full overflow-x-hidden bg-canvas">
      {/* ------------------------------------------------------------- */}
      {/* 1. Left Showcase / Intelligence Theater (Desktop)             */}
      {/* ------------------------------------------------------------- */}
      <div className="hidden lg:flex flex-col relative min-h-screen flex-1 overflow-hidden bg-gradient-ambient-light dark:bg-gradient-ambient-dark justify-between p-12 xl:p-16 border-r border-hairline">

        {/* Layer 1: Living Amber Aurora Core */}
        <div className="animate-aurora-amber absolute -top-16 left-1/4 w-[500px] h-[500px] rounded-full bg-gradient-aurora-amber blur-3xl pointer-events-none" />

        {/* Layer 2: Living Lavender / Violet Atmosphere */}
        <div className="animate-aurora-purple absolute bottom-8 left-1/2 w-[540px] h-[440px] rounded-full bg-gradient-aurora-purple blur-3xl pointer-events-none" />

        {/* Top Header / Identity */}
        <div className="relative z-10 flex items-center justify-between">
          <div className="flex items-center gap-3">
            <div className="w-10 h-10 rounded-2xl bg-surface/90 backdrop-blur-md border border-hairline flex items-center justify-center shadow-sm">
              <svg className="w-5 h-5 text-brand-emerald animate-spin-slow" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2.2" strokeLinecap="round">
                <line x1="12" y1="2" x2="12" y2="6" />
                <line x1="12" y1="18" x2="12" y2="22" />
                <line x1="4.93" y1="4.93" x2="7.76" y2="7.76" />
                <line x1="16.24" y1="16.24" x2="19.07" y2="19.07" />
                <line x1="2" y1="12" x2="6" y2="12" />
                <line x1="18" y1="12" x2="22" y2="12" />
                <line x1="4.93" y1="19.07" x2="7.76" y2="16.24" />
                <line x1="16.24" y1="7.76" x2="19.07" y2="4.93" />
              </svg>
            </div>
            <div>
              <span className="text-[13px] font-black tracking-widest text-brand-emerald uppercase block">BRENO</span>
              <span className="text-[11px] font-semibold tracking-wider text-secondary uppercase">Intelligence Layer</span>
            </div>
          </div>

          <div className="flex items-center gap-2 px-3.5 py-1.5 rounded-full bg-surface/80 backdrop-blur-sm border border-hairline text-[11px] font-semibold text-secondary shadow-sm">
            <span className="w-2 h-2 rounded-full bg-intelligence-accent animate-pulse" />
            <span>Continuous Memory Layer</span>
          </div>
        </div>

        {/* Pitch Headline & Value Proposition */}
        <div className="relative z-10 max-w-[580px] my-auto space-y-6">
          <div className="inline-flex items-center gap-2 px-3.5 py-1 rounded-full bg-brand-forest text-inverted text-[11px] font-bold tracking-wider uppercase shadow-md border border-hairline-strong">
            <Sparkles size={12} className="text-intelligence-accent" />
            Organizational Memory Layer
          </div>

          <h1 className="text-primary text-[42px] xl:text-[48px] font-extrabold leading-[1.12] tracking-tight text-left">
            Your knowledge stays with you.
          </h1>

          <p className="text-secondary text-[16px] xl:text-[17px] font-normal leading-relaxed text-left max-w-[520px]">
            Capture what matters from your documents, tools and conversations. Breno keeps it with its sources, answers from it with citations, and lets you carry it into any AI tool — or take all of it out.
          </p>

          {/* Value Badges */}
          <div className="grid grid-cols-2 gap-3 pt-2">
            <div className="p-3.5 rounded-xl bg-surface/85 backdrop-blur-sm border border-hairline shadow-sm">
              <div className="text-[11px] font-bold text-primary flex items-center gap-1.5 mb-1">
                <span className="w-1.5 h-1.5 rounded-full bg-brand-emerald" /> Multi-Source Memory
              </div>
              <div className="text-[11px] text-secondary leading-snug">
                Continuously indexes Notion, Slack, Drive, and meeting transcripts.
              </div>
            </div>

            <div className="p-3.5 rounded-xl bg-surface/85 backdrop-blur-sm border border-hairline shadow-sm">
              <div className="text-[11px] font-bold text-primary flex items-center gap-1.5 mb-1">
                <span className="w-1.5 h-1.5 rounded-full bg-intelligence-accent" /> Semantic Lineage
              </div>
              <div className="text-[11px] text-secondary leading-snug">
                Trace every insight directly back to source evidence and authors.
              </div>
            </div>
          </div>
        </div>

        {/* Bottom Marquee Preview */}
        <div className="relative z-10 w-full overflow-hidden mask-fade-x">
          <div className="flex w-max animate-marquee gap-3 py-1 hover:[animation-play-state:paused]">

            <div className="w-[210px] h-[90px] bg-surface/95 backdrop-blur-sm rounded-xl border border-hairline shadow-sm p-3 flex flex-col justify-between flex-shrink-0">
              <div className="flex justify-between items-center text-[10px] font-bold text-primary">
                <span>Active Context</span>
                <span className="font-mono text-secondary text-[9px]">01</span>
              </div>
              <div className="text-[10px] text-secondary font-medium">Synced meeting action items & decisions</div>
              <div className="flex items-center gap-1 text-[8px] text-brand-emerald font-semibold">
                <span className="w-1.5 h-1.5 rounded-full bg-brand-emerald" /> Live Synced
              </div>
            </div>

            <div className="w-[210px] h-[90px] bg-surface/95 backdrop-blur-sm rounded-xl border border-hairline shadow-sm p-3 flex flex-col justify-between flex-shrink-0">
              <div className="flex justify-between items-center text-[10px] font-bold text-primary">
                <span>Knowledge Graph</span>
                <span className="font-mono text-secondary text-[9px]">02</span>
              </div>
              <div className="text-[10px] text-secondary font-medium">Automatic entity extraction & relations</div>
              <div className="flex items-center gap-1 text-[8px] text-intelligence-accent font-semibold">
                <span className="w-1.5 h-1.5 rounded-full bg-intelligence-accent" /> Neo4j Connected
              </div>
            </div>

            <div className="w-[210px] h-[90px] bg-surface/95 backdrop-blur-sm rounded-xl border border-hairline shadow-sm p-3 flex flex-col justify-between flex-shrink-0">
              <div className="flex justify-between items-center text-[10px] font-bold text-primary">
                <span>Governance Guard</span>
                <span className="font-mono text-secondary text-[9px]">03</span>
              </div>
              <div className="text-[10px] text-secondary font-medium">Strict tenant boundaries & RLS enforcers</div>
              <div className="flex items-center gap-1 text-[8px] text-secondary font-semibold">
                <span className="w-1.5 h-1.5 rounded-full bg-brand-stone" /> Protected
              </div>
            </div>

            {/* Repeated for smooth loop */}
            <div className="w-[210px] h-[90px] bg-surface/95 backdrop-blur-sm rounded-xl border border-hairline shadow-sm p-3 flex flex-col justify-between flex-shrink-0">
              <div className="flex justify-between items-center text-[10px] font-bold text-primary">
                <span>Active Context</span>
                <span className="font-mono text-secondary text-[9px]">01</span>
              </div>
              <div className="text-[10px] text-secondary font-medium">Synced meeting action items & decisions</div>
              <div className="flex items-center gap-1 text-[8px] text-brand-emerald font-semibold">
                <span className="w-1.5 h-1.5 rounded-full bg-brand-emerald" /> Live Synced
              </div>
            </div>

          </div>
        </div>

      </div>

      {/* ------------------------------------------------------------- */}
      {/* 2. Right Form Panel (Clean, Accessible, Always Clickable)    */}
      {/* ------------------------------------------------------------- */}
      <div className="w-full lg:w-[500px] xl:w-[540px] shrink-0 min-h-screen flex flex-col justify-between bg-surface px-6 sm:px-12 py-8 relative z-30 shadow-2xl">

        {/* Top Header */}
        <div className="flex items-center justify-between pb-6 border-b border-hairline">
          <a
            href={process.env.NEXT_PUBLIC_SITE_URL || "https://breno.ng"}
            className="flex items-center gap-2 hover:opacity-80 transition-opacity"
            title="Return to Breno Home"
          >
            <Logo size={26} className="text-primary" />
            <span className="text-[18px] font-black tracking-tight text-primary">
              BRENO
            </span>
          </a>

          <div className="flex items-center gap-1.5 bg-brand-forest text-inverted text-[9.5px] font-bold tracking-widest px-3 py-1 rounded-full uppercase border border-hairline-strong">
            <ShieldCheck size={11} className="text-brand-mint" />
            <span>Secure Access</span>
          </div>
        </div>

        {/* Center Auth Form */}
        <div className="w-full max-w-[380px] mx-auto my-auto py-8 space-y-6">

          <div className="space-y-1.5">
            <h2 className="text-[26px] font-extrabold text-primary tracking-tight">
              Sign In to Breno
            </h2>
            <p className="text-[13px] text-secondary">
              Enter your credentials to access your organizational memory layer.
            </p>
          </div>

          {/* Error Banner */}
          {error && (
            <div className="flex items-center gap-2 p-3 rounded-xl border border-hairline bg-surface-subtle text-xs text-secondary">
              <AlertCircle size={15} className="shrink-0 text-secondary" />
              <span>{error}</span>
            </div>
          )}

          {/* Standard Login Form */}
          <form
            onSubmit={handleFormSubmit}
            className="space-y-4"
            autoComplete="off"
          >
            {/* Email Field */}
            <div>
              <label htmlFor="email" className="block text-xs font-semibold text-secondary mb-1.5">
                Work email address
              </label>
              <div className="relative flex items-center">
                <User
                  size={17}
                  className="absolute left-3.5 text-secondary pointer-events-none"
                />
                <input
                  type="email"
                  id="email"
                  name="email"
                  autoComplete="off"
                  placeholder="name@company.com"
                  value={email}
                  onChange={(e) => setEmail(e.target.value)}
                  onKeyDown={(e) => {
                    if (e.key === 'Enter') {
                      e.preventDefault();
                      handleFormSubmit(e);
                    }
                  }}
                  disabled={loading}
                  className="w-full h-[44px] pl-10 pr-3.5 rounded-xl bg-surface-subtle border border-hairline text-primary text-[14px] placeholder:text-secondary focus:outline-none focus:border-action-primary focus:bg-surface focus:ring-2 focus:ring-action-primary/20 transition"
                />
              </div>
            </div>

            {/* Password Field */}
            <div>
              <div className="flex items-center justify-between mb-1.5">
                <label htmlFor="password" className="block text-xs font-semibold text-secondary">
                  Password
                </label>
                <Link
                  href="/forgot-password"
                  className="text-xs text-action-primary hover:underline font-medium"
                >
                  Forgot password?
                </Link>
              </div>
              <div className="relative flex items-center">
                <Lock
                  size={16}
                  className="absolute left-3.5 text-secondary pointer-events-none"
                />
                <input
                  type={showPassword ? 'text' : 'password'}
                  id="password"
                  name="password"
                  autoComplete="off"
                  placeholder="Enter your password"
                  value={password}
                  onChange={(e) => setPassword(e.target.value)}
                  onKeyDown={(e) => {
                    if (e.key === 'Enter') {
                      e.preventDefault();
                      handleFormSubmit(e);
                    }
                  }}
                  disabled={loading}
                  className="w-full h-[44px] pl-10 pr-10 rounded-xl bg-surface-subtle border border-hairline text-primary text-[14px] placeholder:text-secondary focus:outline-none focus:border-action-primary focus:bg-surface focus:ring-2 focus:ring-action-primary/20 transition"
                />
                <button
                  type="button"
                  tabIndex={-1}
                  onClick={() => setShowPassword(!showPassword)}
                  className="absolute right-3 p-1 text-secondary hover:text-primary transition cursor-pointer"
                  aria-label={showPassword ? 'Hide password' : 'Show password'}
                >
                  {showPassword ? <EyeOff size={16} /> : <Eye size={16} />}
                </button>
              </div>
            </div>

            {/* Submit Action Button — Explicit type="button" with onClick handler */}
            <button
              type="button"
              id="do-login"
              onClick={handleFormSubmit}
              disabled={loading}
              className="w-full h-[46px] rounded-xl text-[14px] font-bold text-action-primary-text shadow-action-glow bg-gradient-intelligence hover:opacity-95 active:scale-[0.98] transition-all duration-150 flex items-center justify-center gap-2 cursor-pointer focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-action-primary disabled:opacity-75 disabled:cursor-not-allowed"
            >
              {loading && <Loader2 size={16} className="animate-spin text-action-primary-text" />}
              <span>{loading ? 'Signing in…' : 'Sign In'}</span>
              {!loading && <ArrowRight size={15} />}
            </button>
          </form>

          {/* SSO & Alternative Identity Providers */}
          <div className="space-y-4 pt-2">
            <div className="relative flex items-center justify-center">
              <div className="absolute inset-0 flex items-center">
                <div className="w-full border-t border-hairline" />
              </div>
              <span className="relative bg-surface px-3 text-[11px] font-medium uppercase tracking-wider text-secondary">
                Or continue with
              </span>
            </div>

            {sso?.enabled && (
              <button
                type="button"
                onClick={startSSO}
                className="w-full h-[40px] flex items-center justify-center gap-2 rounded-xl border border-hairline bg-surface-subtle text-xs font-semibold text-primary transition hover:bg-surface-elevated active:scale-[0.98] cursor-pointer"
              >
                <Building2 size={15} />
                <span>Sign in with Enterprise SSO</span>
              </button>
            )}

            <div className="w-full">
              <OAuthButtons />
            </div>
          </div>

          {/* Registration Redirect */}
          <div className="text-center pt-2 text-[13px] text-secondary">
            <span>Don&apos;t have an organization workspace? </span>
            <Link
              href="/register"
              className="text-action-primary hover:underline font-bold transition"
            >
              Create workspace
            </Link>
          </div>
        </div>

        {/* Bottom Security / Trust Footer */}
        <div className="pt-4 border-t border-hairline text-center space-y-1">
          <div className="flex items-center justify-center gap-4 text-[12px] text-secondary font-medium">
            <Link href="/privacy" className="hover:text-primary transition">
              Privacy
            </Link>
            <span>•</span>
            <Link href="/terms" className="hover:text-primary transition">
              Terms
            </Link>
            <span>•</span>
            <Link href="/cookies" className="hover:text-primary transition">
              Cookies
            </Link>
          </div>
          <p className="text-[11px] text-secondary">
            Enterprise-grade organizational intelligence • Zero model training on customer data
          </p>
        </div>

      </div>
    </div>
  );
}
