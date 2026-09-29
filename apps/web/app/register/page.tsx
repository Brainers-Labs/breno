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
  // One product: everyone starts the same way. A plan chosen on the pricing
  // page arrives as ?plan=…; otherwise the workspace starts on Solo.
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
        const dest = result.home || '/library';
        setSuccess('Account created! Redirecting…');
        router.push(dest);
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
    <div className="flex flex-col md:flex-row min-h-screen w-full select-none overflow-x-hidden">
      {/* ------------------------------------------------------------- */}
      {/* 1. Left Decoration Panel (Exact match with Login Page)        */}
      {/* ------------------------------------------------------------- */}
      <div className="hidden md:flex flex-col relative min-h-screen flex-1 bg-[#071412] overflow-hidden">
        {/* Pitch / Promo Container */}
        <div className="absolute top-[160px] lg:top-[190px] left-1/2 -translate-x-1/2 w-[82%] max-w-[687px] z-20">
          <h1 className="text-white text-[38px] lg:text-[46px] font-black leading-[48px] lg:leading-[58px] tracking-tight text-left">
            High-Performance Knowledge Graph
          </h1>
          <p className="mt-7 max-w-[542px] text-white/90 text-[16px] lg:text-[18px] font-light leading-[28px] lg:leading-[32px] text-left [text-shadow:0_0_5px_rgba(0,0,0,0.8)]">
            Breno is a cloud-native intelligence engine built to unify your organization&apos;s
            knowledge, documents, and interactions into a living knowledge graph with verifiable
            citations and enterprise-grade security. To learn more, visit{' '}
            <a
              href="https://breno.dev"
              target="_blank"
              rel="noopener noreferrer"
              className="text-white font-bold hover:underline"
            >
              www.breno.dev
            </a>
            .
          </p>
        </div>

        {/* Video Background Container with edge blend gradients */}
        <div className="absolute bottom-0 right-0 w-full min-h-[220px] overflow-hidden pointer-events-none z-10">
          {/* Top blend gradient */}
          <div className="absolute top-0 left-0 w-full h-[80px] bg-gradient-to-b from-[#071412] via-[#000106]/70 to-transparent z-10" />
          {/* Left blend gradient */}
          <div className="absolute top-0 left-0 w-[140px] h-full bg-gradient-to-r from-[#071412] via-[#000106]/70 to-transparent z-10" />

          {/* Particle wave video */}
          <video
            autoPlay
            playsInline
            muted
            loop
            disablePictureInPicture
            className="w-full h-auto object-cover min-w-[700px] select-none pointer-events-none"
          >
            <source src="/static/media/videoBG.17363418b3c2246a0e27.mp4" type="video/mp4" />
          </video>
        </div>
      </div>

      {/* ------------------------------------------------------------- */}
      {/* 2. Right Form Panel (Matching Login Page layout)              */}
      {/* ------------------------------------------------------------- */}
      <div className="w-full md:w-[480px] lg:w-[520px] shrink-0 min-h-screen flex flex-col justify-between bg-[#F7F8F4] text-slate-800 shadow-2xl relative z-30 overflow-y-auto">
        {/* Top Logo Container — exact match with Login Page */}
        <div className="h-[215px] shrink-0 flex flex-col items-center justify-center border-b border-slate-200/80 bg-white shadow-[0_3px_10px_2px_rgba(0,0,0,0.06)] px-6">
          <div className="flex flex-col items-center select-none">
            <div className="flex items-center gap-2 mb-1">
              <span className="text-[#176B5B] text-[13px] font-black tracking-widest uppercase">
                BRENO
              </span>
            </div>
            <div className="flex items-center gap-2.5">
              <Logo size={28} className="text-slate-900" />
              <span className="text-[32px] lg:text-[35px] font-extrabold tracking-tight text-slate-900 uppercase font-sans">
                INTELLIGENCE LAYER
              </span>
            </div>
            <div className="flex items-center gap-1.5 mt-2 bg-[#0D2924] text-white text-[9.5px] font-black tracking-widest px-2.5 py-0.5 rounded uppercase shadow-sm">
              <ShieldCheck size={11} className="text-emerald-400" />
              <span>INTELLIGENCE THAT STAYS WITH YOU</span>
            </div>
          </div>
        </div>

        {/* Main Form Container */}
        <div className="pt-8 pb-4 px-6 flex-1 flex flex-col items-center">
          <div className="w-[328px] flex-1 flex flex-col justify-between">
            <div>
              {error && (
                <div className="mb-3.5 flex items-center gap-2 p-3 rounded-[4px] border border-red-200 bg-red-50 text-xs text-red-600">
                  <AlertCircle size={15} className="shrink-0 text-red-500" />
                  <span>{error}</span>
                </div>
              )}

              {success && (
                <div className="mb-3.5 flex items-center gap-2 p-3 rounded-[4px] border border-emerald-200 bg-emerald-50 text-xs text-emerald-700">
                  <CheckCircle2 size={15} className="shrink-0 text-emerald-600" />
                  <span>{success}</span>
                </div>
              )}

              <form onSubmit={handleRegister} className="w-full space-y-3.5">
                {/* Full Name field */}
                <div>
                  <div className="relative flex items-center">
                    <User
                      size={18}
                      className="absolute left-3.5 text-[#475569] pointer-events-none"
                    />
                    <input
                      type="text"
                      id="name"
                      name="name"
                      autoComplete="name"
                      placeholder="Full name"
                      value={name}
                      onChange={(e) => setName(e.target.value)}
                      disabled={loading}
                      required
                      className="w-full h-[44px] pl-10 pr-3.5 rounded-[4px] bg-white border border-slate-300 text-slate-900 text-[14px] placeholder:text-slate-400 focus:outline-none focus:border-[#176B5B] focus:ring-1 focus:ring-[#1B779A] transition"
                    />
                  </div>
                </div>

                {/* Optional workspace name — defaults to "<Name>'s workspace".
                    Teammates can be invited into it later. */}
                <div>
                  <div className="relative flex items-center">
                    <Building2
                      size={17}
                      className="absolute left-3.5 text-[#475569] pointer-events-none"
                    />
                    <input
                      type="text"
                      id="workspaceName"
                      name="workspaceName"
                      autoComplete="organization"
                      placeholder="Workspace name (optional)"
                      value={workspaceName}
                      onChange={(e) => setWorkspaceName(e.target.value)}
                      disabled={loading}
                      className="w-full h-[44px] pl-10 pr-3.5 rounded-[4px] bg-white border border-slate-300 text-slate-900 text-[14px] placeholder:text-slate-400 focus:outline-none focus:border-[#176B5B] focus:ring-1 focus:ring-[#1B779A] transition"
                    />
                  </div>
                </div>

                {/* Email field */}
                <div>
                  <div className="relative flex items-center">
                    <Mail
                      size={17}
                      className="absolute left-3.5 text-[#475569] pointer-events-none"
                    />
                    <input
                      type="email"
                      id="email"
                      name="email"
                      autoComplete="email"
                      placeholder="Email address"
                      value={email}
                      onChange={(e) => setEmail(e.target.value)}
                      disabled={loading}
                      required
                      className="w-full h-[44px] pl-10 pr-3.5 rounded-[4px] bg-white border border-slate-300 text-slate-900 text-[14px] placeholder:text-slate-400 focus:outline-none focus:border-[#176B5B] focus:ring-1 focus:ring-[#1B779A] transition"
                    />
                  </div>
                </div>

                {/* Password field */}
                <div>
                  <div className="relative flex items-center">
                    <Lock
                      size={17}
                      className="absolute left-3.5 text-[#475569] pointer-events-none"
                    />
                    <input
                      type={showPassword ? 'text' : 'password'}
                      id="password"
                      name="password"
                      autoComplete="new-password"
                      placeholder="Password (min 8 characters)"
                      value={password}
                      onChange={(e) => setPassword(e.target.value)}
                      disabled={loading}
                      required
                      className="w-full h-[44px] pl-10 pr-10 rounded-[4px] bg-white border border-slate-300 text-slate-900 text-[14px] placeholder:text-slate-400 focus:outline-none focus:border-[#176B5B] focus:ring-1 focus:ring-[#1B779A] transition"
                    />
                    <button
                      type="button"
                      tabIndex={-1}
                      onClick={() => setShowPassword(!showPassword)}
                      className="absolute right-3 text-slate-400 hover:text-slate-600 transition"
                      aria-label={showPassword ? 'Hide password' : 'Show password'}
                    >
                      {showPassword ? <EyeOff size={16} /> : <Eye size={16} />}
                    </button>
                  </div>
                </div>

                {/* Confirm Password field */}
                <div>
                  <div className="relative flex items-center">
                    <Lock
                      size={17}
                      className="absolute left-3.5 text-[#475569] pointer-events-none"
                    />
                    <input
                      type={showConfirmPassword ? 'text' : 'password'}
                      id="confirmPassword"
                      name="confirmPassword"
                      autoComplete="new-password"
                      placeholder="Confirm password"
                      value={confirmPassword}
                      onChange={(e) => setConfirmPassword(e.target.value)}
                      disabled={loading}
                      required
                      className="w-full h-[44px] pl-10 pr-10 rounded-[4px] bg-white border border-slate-300 text-slate-900 text-[14px] placeholder:text-slate-400 focus:outline-none focus:border-[#176B5B] focus:ring-1 focus:ring-[#1B779A] transition"
                    />
                    <button
                      type="button"
                      tabIndex={-1}
                      onClick={() => setShowConfirmPassword(!showConfirmPassword)}
                      className="absolute right-3 text-slate-400 hover:text-slate-600 transition"
                      aria-label={showConfirmPassword ? 'Hide password' : 'Show password'}
                    >
                      {showConfirmPassword ? <EyeOff size={16} /> : <Eye size={16} />}
                    </button>
                  </div>
                </div>

                {/* Submit Action Button — matching login page */}
                <button
                  type="submit"
                  id="do-register"
                  disabled={!isFormValid || loading}
                  className={`w-full h-[40px] mt-1 rounded-[4px] text-[14px] font-semibold transition flex items-center justify-center gap-2 ${
                    isFormValid && !loading
                      ? 'bg-[#176B5B] hover:bg-[#21816E] text-white shadow-sm cursor-pointer'
                      : 'bg-[#DDE2E5] text-[#8E98A9] cursor-not-allowed'
                  }`}
                >
                  {loading && <Loader2 size={15} className="animate-spin text-white" />}
                  <span>
                    {loading ? 'Creating account…' : 'Create account'}
                  </span>
                </button>
              </form>

              {/* "Other Registration Methods" Dropdown */}
              {(
                <div className="mt-6">
                  <button
                    type="button"
                    id="alternativeMethods"
                    onClick={() => setShowOtherMethods(!showOtherMethods)}
                    className="w-full h-[44px] px-3.5 rounded-[4px] border border-slate-300 bg-white hover:bg-slate-50 flex items-center justify-between text-[13.5px] font-medium text-slate-700 shadow-sm transition"
                  >
                    <span>Other Registration Methods</span>
                    <ChevronDown
                      size={16}
                      className={`text-slate-500 transition-transform duration-200 ${
                        showOtherMethods ? 'rotate-180' : ''
                      }`}
                    />
                  </button>

                  {showOtherMethods && (
                    <div className="mt-3 p-4 rounded-[4px] border border-slate-200 bg-white shadow-sm space-y-3 transition">
                      {sso?.enabled && (
                        <button
                          type="button"
                          onClick={startSSO}
                          className="w-full flex items-center justify-center gap-2 rounded-[4px] border border-slate-300 bg-slate-50 py-2.5 text-xs font-semibold text-slate-800 transition hover:bg-slate-100"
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
              )}

              {/* Sign in redirect link */}
              <div className="mt-6 text-center text-[13px] text-slate-600">
                <span>Already have an account? </span>
                <Link
                  href="/login"
                  className="text-blue-600 hover:underline font-semibold transition"
                >
                  Sign in
                </Link>
              </div>
            </div>

            {/* Bottom Footer (Exact match with Login Page) */}
            <div className="mt-8 mb-4 pt-6 border-t border-slate-200 w-full flex items-center justify-center gap-2.5 text-[13px] text-[#2563EB] font-medium select-none">
              <a href="#" className="hover:underline transition">
                Documentation
              </a>
              <span className="text-slate-300">|</span>
              <a href="#" className="hover:underline transition">
                GitHub
              </a>
              <span className="text-slate-300">|</span>
              <a href="#" className="hover:underline transition">
                Support
              </a>
              <span className="text-slate-300">|</span>
              <a href="#" className="hover:underline transition">
                Download
              </a>
            </div>
          </div>
        </div>
      </div>
    </div>
  );
}
