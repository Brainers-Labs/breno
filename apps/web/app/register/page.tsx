'use client';

import React, { Suspense, useEffect, useState } from 'react';
import {
  User,
  Building2,
  Mail,
  Lock,
  Eye,
  EyeOff,
  AlertCircle,
  CheckCircle2,
  Loader2,
  ShieldCheck,
  ChevronDown,
  Sparkles,
} from 'lucide-react';
import Link from 'next/link';
import { useRouter, useSearchParams } from 'next/navigation';
import { OAuthButtons } from '@/components/auth/oauth-buttons';
import { useAuth } from '@/contexts/auth-context';
import { Logo } from '@/components/brand/Logo';

interface SSOConfig {
  enabled: boolean;
  client_id?: string;
  authorization_endpoint?: string;
}

export default function RegisterPage() {
  return (
    <Suspense fallback={null}>
      <RegisterPageInner />
    </Suspense>
  );
}

function RegisterPageInner() {
  const [name, setName] = useState('');
  const [workspaceName, setWorkspaceName] = useState('');
  const [email, setEmail] = useState('');
  const [password, setPassword] = useState('');
  const [confirmPassword, setConfirmPassword] = useState('');
  const [showPassword, setShowPassword] = useState(false);
  const [showConfirmPassword, setShowConfirmPassword] = useState(false);
  const [showOtherMethods, setShowOtherMethods] = useState(false);
  const [error, setError] = useState('');
  const [success, setSuccess] = useState('');
  const [loading, setLoading] = useState(false);
  const [sso, setSso] = useState<SSOConfig | null>(null);

  const router = useRouter();
  const { register } = useAuth();
  const plan = useSearchParams().get('plan') || undefined;

  useEffect(() => {
    fetch('/api/auth/oidc/config')
      .then((r) => r.json())
      .then((d) => setSso(d.data ?? null))
      .catch(() => setSso(null));
  }, []);

  const startSSO = () => {
    if (!sso?.enabled || !sso.authorization_endpoint || !sso.client_id) return;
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

  const handleRegister = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!name.trim() || !email.trim() || !password) return;

    if (password !== confirmPassword) {
      setError('Passwords do not match.');
      return;
    }

    if (password.length < 8) {
      setError('Password must be at least 8 characters.');
      return;
    }

    setLoading(true);
    setError('');
    setSuccess('');

    try {
      const result = await register(
        name.trim(),
        email.trim().toLowerCase(),
        password,
        workspaceName.trim() || undefined,
        plan
      );

      if (result.success) {
        const dest = result.home || '/knowledge';
        setSuccess('Account created! Redirecting…');
        window.location.replace(dest);
      } else {
        setError(result.error || 'Registration failed. Please try again.');
      }
    } catch {
      setError('A network error occurred. Please check your connection.');
    } finally {
      setLoading(false);
    }
  };

  const isFormValid =
    name.trim().length > 0 &&
    email.trim().length > 0 &&
    password.length >= 8 &&
    password === confirmPassword;

  return (
    <div className="flex flex-col md:flex-row min-h-screen w-full select-none overflow-x-hidden bg-canvas">
      {/* ------------------------------------------------------------- */}
      {/* 1. Left Showcase / Theater Panel                             */}
      {/* ------------------------------------------------------------- */}
      <div className="hidden md:flex flex-col relative min-h-screen flex-1 overflow-hidden bg-gradient-ambient-light dark:bg-gradient-ambient-dark justify-between p-12 lg:p-16">

        {/* Layer 1: Living Amber Aurora Core */}
        <div className="animate-aurora-amber absolute -top-12 left-1/4 w-[480px] h-[480px] rounded-full bg-gradient-aurora-amber blur-3xl pointer-events-none" />

        {/* Layer 2: Living Lavender / Violet Atmosphere */}
        <div className="animate-aurora-purple absolute bottom-10 left-1/2 w-[520px] h-[420px] rounded-full bg-gradient-aurora-purple blur-3xl pointer-events-none" />

        {/* Top Header */}
        <div className="relative z-10 flex items-center justify-between">
          <div className="flex items-center gap-3">
            <div className="w-10 h-10 rounded-2xl bg-surface/80 backdrop-blur-md border border-hairline flex items-center justify-center shadow-sm">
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
              <span className="text-[12px] font-black tracking-widest text-brand-emerald uppercase block">BRENO</span>
              <span className="text-[10px] font-semibold tracking-wider text-secondary uppercase">Intelligence Layer</span>
            </div>
          </div>

          <div className="flex items-center gap-2 px-3 py-1 rounded-full bg-surface/80 backdrop-blur-sm border border-hairline text-[11px] font-semibold text-secondary shadow-sm">
            <span className="w-2 h-2 rounded-full bg-intelligence-accent animate-pulse" />
            <span>Autonomous Continuity</span>
          </div>
        </div>

        {/* Pitch Headline */}
        <div className="relative z-10 max-w-[620px] my-auto space-y-6">
          <div className="inline-flex items-center gap-2 px-3.5 py-1 rounded-full bg-brand-forest text-inverted text-[11px] font-bold tracking-wider uppercase shadow-md">
            <Sparkles size={12} className="text-intelligence-accent" />
            Personal & Team Knowledge
          </div>

          <h1 className="text-primary text-[42px] lg:text-[50px] font-extrabold leading-[1.12] tracking-tight text-left">
            Your knowledge stays with you.
          </h1>

          <p className="text-secondary text-[16px] lg:text-[18px] font-normal leading-relaxed text-left max-w-[540px]">
            Bring in your documents, links and notes, connect the tools your knowledge lives in, and take it anywhere — Claude, ChatGPT, Cursor, or a plain export you own.
          </p>

          <div className="flex flex-wrap gap-2.5 pt-2">
            <span className="px-3 py-1.5 rounded-lg bg-surface/90 border border-hairline text-xs font-semibold text-primary shadow-sm flex items-center gap-1.5">
              <span className="w-1.5 h-1.5 rounded-full bg-brand-emerald" /> One-Click Connectors
            </span>
            <span className="px-3 py-1.5 rounded-lg bg-surface/90 border border-hairline text-xs font-semibold text-primary shadow-sm flex items-center gap-1.5">
              <span className="w-1.5 h-1.5 rounded-full bg-intelligence-accent" /> Automatic Graph Ingestion
            </span>
          </div>
        </div>

        {/* Bottom marquee */}
        <div className="relative z-10 w-full overflow-hidden mask-fade-x">
          <div className="flex w-max animate-marquee gap-3 py-1 hover:[animation-play-state:paused]">
            <div className="w-[200px] h-[85px] bg-surface/95 backdrop-blur-sm rounded-xl border border-hairline shadow-sm p-3 flex flex-col justify-between flex-shrink-0">
              <span className="text-[9px] font-bold text-primary">Continuous Context</span>
              <span className="text-[10px] text-secondary font-medium">Synced across desktop, web & mobile</span>
              <span className="text-[8px] text-brand-emerald font-semibold">Active Engine</span>
            </div>
            <div className="w-[200px] h-[85px] bg-surface/95 backdrop-blur-sm rounded-xl border border-hairline shadow-sm p-3 flex flex-col justify-between flex-shrink-0">
              <span className="text-[9px] font-bold text-primary">Private by Design</span>
              <span className="text-[10px] text-secondary font-medium">Your data never trains third-party models</span>
              <span className="text-[8px] text-secondary font-semibold">Verified Guard</span>
            </div>
            <div className="w-[200px] h-[85px] bg-surface/95 backdrop-blur-sm rounded-xl border border-hairline shadow-sm p-3 flex flex-col justify-between flex-shrink-0">
              <span className="text-[9px] font-bold text-primary">Continuous Context</span>
              <span className="text-[10px] text-secondary font-medium">Synced across desktop, web & mobile</span>
              <span className="text-[8px] text-brand-emerald font-semibold">Active Engine</span>
            </div>
          </div>
        </div>

      </div>

      {/* ------------------------------------------------------------- */}
      {/* 2. Right Form Panel                                          */}
      {/* ------------------------------------------------------------- */}
      <div className="w-full md:w-[480px] lg:w-[520px] shrink-0 min-h-screen flex flex-col justify-between bg-surface border-l border-hairline shadow-2xl relative z-30 overflow-y-auto">

        {/* Top Logo Container */}
        <div className="h-[180px] shrink-0 flex flex-col items-center justify-center border-b border-hairline bg-surface px-6">
          <div className="flex flex-col items-center select-none">
            <div className="flex items-center gap-2 mb-1">
              <span className="text-brand-emerald text-[13px] font-black tracking-widest uppercase">
                BRENO
              </span>
            </div>
            <a
              href={process.env.NEXT_PUBLIC_SITE_URL || "https://breno.ng"}
              className="flex items-center gap-2.5 hover:opacity-80 transition-opacity"
              title="Return to Breno Home"
            >
              <Logo size={28} className="text-primary" />
              <span className="text-[28px] lg:text-[31px] font-extrabold tracking-tight text-primary uppercase font-sans">
                INTELLIGENCE LAYER
              </span>
            </a>
            <div className="flex items-center gap-1.5 mt-2 bg-brand-forest text-inverted text-[9px] font-black tracking-widest px-3 py-0.5 rounded-full uppercase shadow-sm border border-hairline-strong">
              <ShieldCheck size={11} className="text-brand-mint" />
              <span>CREATE WORKSPACE</span>
            </div>
          </div>
        </div>

        {/* Main Form Container */}
        <div className="pt-6 pb-6 px-8 flex-1 flex flex-col items-center justify-center">
          <div className="w-full max-w-[340px] flex-1 flex flex-col justify-between">
            <div>
              {error && (
                <div className="mb-3.5 flex items-center gap-2 p-3 rounded-lg border border-hairline bg-surface-subtle text-xs text-secondary">
                  <AlertCircle size={15} className="shrink-0 text-secondary" />
                  <span>{error}</span>
                </div>
              )}

              {success && (
                <div className="mb-3.5 flex items-center gap-2 p-3 rounded-lg border border-hairline bg-surface-subtle text-xs text-secondary">
                  <CheckCircle2 size={15} className="shrink-0 text-secondary" />
                  <span>{success}</span>
                </div>
              )}

              <form onSubmit={handleRegister} className="w-full space-y-3">
                {/* Full Name field */}
                <div>
                  <label className="block text-xs font-semibold text-secondary mb-1">
                    Full name
                  </label>
                  <div className="relative flex items-center">
                    <User
                      size={18}
                      className="absolute left-3.5 text-secondary pointer-events-none"
                    />
                    <input
                      type="text"
                      id="name"
                      name="name"
                      autoComplete="name"
                      placeholder="Jane Doe"
                      value={name}
                      onChange={(e) => setName(e.target.value)}
                      disabled={loading}
                      required
                      className="w-full h-[42px] pl-10 pr-3.5 rounded-xl bg-surface border border-hairline text-primary text-[14px] placeholder:text-secondary focus:outline-none focus:border-action-primary focus:ring-2 focus:ring-action-primary/20 transition"
                    />
                  </div>
                </div>

                {/* Workspace name */}
                <div>
                  <label className="block text-xs font-semibold text-secondary mb-1">
                    Workspace name <span className="text-secondary font-normal">(optional)</span>
                  </label>
                  <div className="relative flex items-center">
                    <Building2
                      size={17}
                      className="absolute left-3.5 text-secondary pointer-events-none"
                    />
                    <input
                      type="text"
                      id="workspaceName"
                      name="workspaceName"
                      autoComplete="organization"
                      placeholder="Acme Intelligence"
                      value={workspaceName}
                      onChange={(e) => setWorkspaceName(e.target.value)}
                      disabled={loading}
                      className="w-full h-[42px] pl-10 pr-3.5 rounded-xl bg-surface border border-hairline text-primary text-[14px] placeholder:text-secondary focus:outline-none focus:border-action-primary focus:ring-2 focus:ring-action-primary/20 transition"
                    />
                  </div>
                </div>

                {/* Email field */}
                <div>
                  <label className="block text-xs font-semibold text-secondary mb-1">
                    Email address
                  </label>
                  <div className="relative flex items-center">
                    <Mail
                      size={17}
                      className="absolute left-3.5 text-secondary pointer-events-none"
                    />
                    <input
                      type="email"
                      id="email"
                      name="email"
                      autoComplete="email"
                      placeholder="jane@acme.com"
                      value={email}
                      onChange={(e) => setEmail(e.target.value)}
                      disabled={loading}
                      required
                      className="w-full h-[42px] pl-10 pr-3.5 rounded-xl bg-surface border border-hairline text-primary text-[14px] placeholder:text-secondary focus:outline-none focus:border-action-primary focus:ring-2 focus:ring-action-primary/20 transition"
                    />
                  </div>
                </div>

                {/* Password field */}
                <div>
                  <label className="block text-xs font-semibold text-secondary mb-1">
                    Password (min 8 characters)
                  </label>
                  <div className="relative flex items-center">
                    <Lock
                      size={17}
                      className="absolute left-3.5 text-secondary pointer-events-none"
                    />
                    <input
                      type={showPassword ? 'text' : 'password'}
                      id="password"
                      name="password"
                      autoComplete="new-password"
                      placeholder="••••••••••••"
                      value={password}
                      onChange={(e) => setPassword(e.target.value)}
                      disabled={loading}
                      required
                      className="w-full h-[42px] pl-10 pr-10 rounded-xl bg-surface border border-hairline text-primary text-[14px] placeholder:text-secondary focus:outline-none focus:border-action-primary focus:ring-2 focus:ring-action-primary/20 transition"
                    />
                    <button
                      type="button"
                      tabIndex={-1}
                      onClick={() => setShowPassword(!showPassword)}
                      className="absolute right-3 text-secondary hover:text-primary transition"
                    >
                      {showPassword ? <EyeOff size={16} /> : <Eye size={16} />}
                    </button>
                  </div>
                </div>

                {/* Confirm Password field */}
                <div>
                  <label className="block text-xs font-semibold text-secondary mb-1">
                    Confirm password
                  </label>
                  <div className="relative flex items-center">
                    <Lock
                      size={17}
                      className="absolute left-3.5 text-secondary pointer-events-none"
                    />
                    <input
                      type={showConfirmPassword ? 'text' : 'password'}
                      id="confirmPassword"
                      name="confirmPassword"
                      autoComplete="new-password"
                      placeholder="••••••••••••"
                      value={confirmPassword}
                      onChange={(e) => setConfirmPassword(e.target.value)}
                      disabled={loading}
                      required
                      className="w-full h-[42px] pl-10 pr-10 rounded-xl bg-surface border border-hairline text-primary text-[14px] placeholder:text-secondary focus:outline-none focus:border-action-primary focus:ring-2 focus:ring-action-primary/20 transition"
                    />
                    <button
                      type="button"
                      tabIndex={-1}
                      onClick={() => setShowConfirmPassword(!showConfirmPassword)}
                      className="absolute right-3 text-secondary hover:text-primary transition"
                    >
                      {showConfirmPassword ? <EyeOff size={16} /> : <Eye size={16} />}
                    </button>
                  </div>
                </div>

                {/* Submit Action Button */}
                <button
                  type="submit"
                  id="do-register"
                  disabled={!isFormValid || loading}
                  className={`w-full h-[46px] mt-2 rounded-xl text-[14px] font-semibold transition-all duration-150 flex items-center justify-center gap-2 ${
                    isFormValid && !loading
                      ? 'bg-gradient-intelligence hover:opacity-95 text-action-primary-text shadow-action-glow active:scale-[0.99] cursor-pointer'
                      : 'bg-surface-subtle text-secondary cursor-not-allowed'
                  }`}
                >
                  {loading && <Loader2 size={16} className="animate-spin text-action-primary-text" />}
                  <span>{loading ? 'Creating workspace…' : 'Create Breno Workspace'}</span>
                </button>
              </form>

              {/* Other Registration Methods */}
              <div className="mt-4">
                <button
                  type="button"
                  id="alternativeMethods"
                  onClick={() => setShowOtherMethods(!showOtherMethods)}
                  className="w-full h-[40px] px-3.5 rounded-xl border border-hairline bg-surface hover:bg-surface-subtle flex items-center justify-between text-[13px] font-medium text-secondary shadow-sm transition"
                >
                  <span>Other Registration Methods</span>
                  <ChevronDown
                    size={16}
                    className={`text-secondary transition-transform duration-200 ${
                      showOtherMethods ? 'rotate-180' : ''
                    }`}
                  />
                </button>

                {showOtherMethods && (
                  <div className="mt-3 p-4 rounded-xl border border-hairline bg-surface shadow-sm space-y-3 transition">
                    {sso?.enabled && (
                      <button
                        type="button"
                        onClick={startSSO}
                        className="w-full flex items-center justify-center gap-2 rounded-lg border border-hairline bg-surface-subtle py-2.5 text-xs font-semibold text-primary transition hover:bg-surface-elevated"
                      >
                        <Building2 size={15} />
                        Sign up with SSO
                      </button>
                    )}
                    <div className="w-full">
                      <OAuthButtons />
                    </div>
                  </div>
                )}
              </div>

              {/* Sign in link */}
              <div className="mt-5 text-center text-[13px] text-secondary">
                <span>Already have an account? </span>
                <Link
                  href="/login"
                  className="text-action-primary hover:underline font-semibold transition"
                >
                  Sign in
                </Link>
              </div>
            </div>

            {/* Bottom Footer */}
            <div className="mt-6 mb-2 pt-4 border-t border-hairline w-full flex items-center justify-center gap-2.5 text-[12px] text-secondary font-medium select-none">
              <Link href="/privacy" className="hover:text-primary transition">
                Privacy
              </Link>
              <span className="text-secondary">•</span>
              <Link href="/terms" className="hover:text-primary transition">
                Terms
              </Link>
              <span className="text-secondary">•</span>
              <Link href="/cookies" className="hover:text-primary transition">
                Cookies
              </Link>
            </div>
          </div>
        </div>
      </div>
    </div>
  );
}
