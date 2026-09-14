'use client';

import React, { Suspense, useEffect, useState } from 'react';
import {
  User,
  Lock,
  Eye,
  EyeOff,
  ChevronDown,
  Building2,
  AlertCircle,
  Loader2,
  ShieldCheck,
} from 'lucide-react';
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
  const [showPassword, setShowPassword] = useState(false);
  const [showOtherMethods, setShowOtherMethods] = useState(false);
  const [error, setError] = useState('');
  const [loading, setLoading] = useState(false);
  const [sso, setSso] = useState<SSOConfig | null>(null);

  const router = useRouter();
  const searchParams = useSearchParams();
  const { login } = useAuth();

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

  const handleLogin = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!email || !password) return;

    setLoading(true);
    setError('');

    const result = await login(email, password);

    if (result.success) {
      const isPersonal = getStoredUser()?.account_type === 'personal';
      const home = isPersonal ? '/library' : '/dashboard';
      const requested = searchParams.get('redirect');
      const isOrgOnlyPath = (path: string) =>
        path === '/dashboard' ||
        path.startsWith('/dashboard/') ||
        path.startsWith('/governance') ||
        path.startsWith('/admin') ||
        path.startsWith('/trust');
      const redirect = requested && !(isPersonal && isOrgOnlyPath(requested)) ? requested : home;
      router.push(redirect);
    } else {
      setError(result.error || 'Authentication failed. Please verify credentials.');
    }

    setLoading(false);
  };

  const isFormValid = email.trim().length > 0 && password.trim().length > 0;

  return (
    <div className="flex flex-col md:flex-row min-h-screen w-full select-none overflow-x-hidden">
      {/* ------------------------------------------------------------- */}
      {/* 1. Left Decoration Panel (MinIO Object Store aesthetic)       */}
      {/* ------------------------------------------------------------- */}
      <div className="hidden md:flex flex-col relative min-h-screen flex-1 bg-[#000106] overflow-hidden">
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
          <div className="absolute top-0 left-0 w-full h-[80px] bg-gradient-to-b from-[#000106] via-[#000106]/70 to-transparent z-10" />
          {/* Left blend gradient */}
          <div className="absolute top-0 left-0 w-[140px] h-full bg-gradient-to-r from-[#000106] via-[#000106]/70 to-transparent z-10" />

          {/* MinIO particle wave video */}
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
      {/* 2. Right Form Panel (MinIO layout on our light background)   */}
      {/* ------------------------------------------------------------- */}
      <div className="w-full md:w-[480px] lg:w-[520px] shrink-0 min-h-screen flex flex-col justify-between bg-[#F8FAFC] text-slate-800 shadow-2xl relative z-30">
        {/* Top Logo Container */}
        <div className="h-[215px] flex flex-col items-center justify-center border-b border-slate-200/80 bg-white shadow-[0_3px_10px_2px_rgba(0,0,0,0.06)] px-6">
          <div className="flex flex-col items-center select-none">
            <div className="flex items-center gap-2 mb-1">
              <span className="text-[#C51B3F] text-[13px] font-black tracking-widest uppercase">
                BRENO
              </span>
            </div>
            <div className="flex items-center gap-2.5">
              <Logo size={28} className="text-slate-900" />
              <span className="text-[32px] lg:text-[35px] font-extrabold tracking-tight text-slate-900 uppercase font-sans">
                COMPANY BRAIN
              </span>
            </div>
            <div className="flex items-center gap-1.5 mt-2 bg-slate-900 text-white text-[9.5px] font-black tracking-widest px-2.5 py-0.5 rounded uppercase shadow-sm">
              <ShieldCheck size={11} className="text-emerald-400" />
              <span>ENTERPRISE LICENSE</span>
            </div>
          </div>
        </div>

        {/* Main Form Container */}
        <div className="pt-8 pb-4 px-6 flex-1 flex flex-col items-center">
          <div className="w-[328px] flex-1 flex flex-col justify-between">
            <div>
              {error && (
                <div className="mb-4 flex items-center gap-2 p-3 rounded-[4px] border border-red-200 bg-red-50 text-xs text-red-600">
                  <AlertCircle size={15} className="shrink-0 text-red-500" />
                  <span>{error}</span>
                </div>
              )}

              <form onSubmit={handleLogin} className="w-full">
                {/* Username / Email field */}
                <div className="mb-3.5">
                  <div className="relative flex items-center">
                    <User
                      size={18}
                      className="absolute left-3.5 text-[#475569] pointer-events-none"
                    />
                    <input
                      type="email"
                      id="accessKey"
                      name="accessKey"
                      autoComplete="username"
                      placeholder="Username (admin@company-brain.dev)"
                      value={email}
                      onChange={(e) => setEmail(e.target.value)}
                      disabled={loading}
                      required
                      className="w-full h-[44px] pl-10 pr-3.5 rounded-[4px] bg-white border border-slate-300 text-slate-900 text-[14px] placeholder:text-slate-400 focus:outline-none focus:border-[#1B779A] focus:ring-1 focus:ring-[#1B779A] transition"
                    />
                  </div>
                </div>

                {/* Password field */}
                <div className="mb-5">
                  <div className="relative flex items-center">
                    <Lock
                      size={17}
                      className="absolute left-3.5 text-[#475569] pointer-events-none"
                    />
                    <input
                      type={showPassword ? 'text' : 'password'}
                      id="secretKey"
                      name="secretKey"
                      autoComplete="current-password"
                      placeholder="Password"
                      value={password}
                      onChange={(e) => setPassword(e.target.value)}
                      disabled={loading}
                      required
                      className="w-full h-[44px] pl-10 pr-10 rounded-[4px] bg-white border border-slate-300 text-slate-900 text-[14px] placeholder:text-slate-400 focus:outline-none focus:border-[#1B779A] focus:ring-1 focus:ring-[#1B779A] transition"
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

                {/* Submit Action Button */}
                <button
                  type="submit"
                  id="do-login"
                  disabled={!isFormValid || loading}
                  className={`w-full h-[40px] rounded-[4px] text-[14px] font-semibold transition flex items-center justify-center gap-2 ${
                    isFormValid && !loading
                      ? 'bg-[#000110] hover:bg-[#081C42] text-white shadow-sm cursor-pointer'
                      : 'bg-[#DDE2E5] text-[#8E98A9] cursor-not-allowed'
                  }`}
                >
                  {loading && <Loader2 size={15} className="animate-spin text-white" />}
                  <span>{loading ? 'Signing in…' : 'Sign in'}</span>
                </button>
              </form>

              {/* MinIO style "Other Authentication Methods" Dropdown */}
              <div className="mt-8">
                <button
                  type="button"
                  id="alternativeMethods"
                  onClick={() => setShowOtherMethods(!showOtherMethods)}
                  className="w-full h-[44px] px-3.5 rounded-[4px] border border-slate-300 bg-white hover:bg-slate-50 flex items-center justify-between text-[13.5px] font-medium text-slate-700 shadow-sm transition"
                >
                  <span>Other Authentication Methods</span>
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
                        Sign in with SSO
                      </button>
                    )}

                    <div className="w-full">
                      <OAuthButtons />
                    </div>

                    <div className="pt-2 border-t border-slate-100 flex items-center justify-between text-xs text-slate-500">
                      <Link
                        href="/forgot-password"
                        className="text-blue-600 hover:underline font-medium"
                      >
                        Forgot password?
                      </Link>
                      <Link
                        href="/register"
                        className="text-slate-700 hover:text-slate-900 font-medium hover:underline"
                      >
                        Create account
                      </Link>
                    </div>
                  </div>
                )}
              </div>
            </div>

            {/* Bottom Footer (MinIO links format) */}
            <div className="mt-10 mb-4 pt-6 border-t border-slate-200 w-full flex items-center justify-center gap-2.5 text-[13px] text-[#2563EB] font-medium select-none">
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
