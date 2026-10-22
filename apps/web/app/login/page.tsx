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
  CheckCircle2,
  Sparkles,
  ArrowRight,
} from 'lucide-react';
import { useRouter, useSearchParams } from 'next/navigation';
import Link from 'next/link';
import { useAuth } from '@/contexts/auth-context';
import { AuthShell } from '@/components/auth/auth-shell';
import { AuthButton } from '@/components/auth/auth-button';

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
        const redirect = requested && requested.startsWith('/') && !requested.startsWith('//') ? requested : '/home';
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
      window.location.replace(requested && requested.startsWith('/') && !requested.startsWith('//') ? requested : '/home');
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
            className="mt-5 w-full rounded-[10px] border border-input bg-surface px-3 py-2.5 text-center text-lg tracking-[0.3em] text-primary outline-none focus:border-action-primary"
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
    <AuthShell>
      <h1 className="mt-6 font-display text-[1.75rem] font-semibold leading-tight tracking-[-0.03em] text-primary">
        Sign in
      </h1>

      {searchParams.get('verified') === 'true' && (
        <div role="status" className="mt-5 flex items-center gap-2 rounded-xl border border-hairline bg-surface-subtle p-3 text-xs text-secondary">
          <CheckCircle2 size={15} className="shrink-0 text-primary" />
          <span>Email verified successfully. Please sign in to access your workspace.</span>
        </div>
      )}

      {searchParams.get('reason') === 'session-expired' && !error && (
        <div role="status" className="mt-5 flex items-center gap-2 rounded-xl border border-hairline bg-surface-subtle p-3 text-xs text-secondary">
          <AlertCircle size={15} className="shrink-0 text-primary" />
          <span>Your session has ended. Please sign in to continue.</span>
        </div>
      )}

      {error && (
        <div role="alert" className="mt-5 flex items-center gap-2 rounded-xl border border-hairline bg-surface-subtle p-3 text-xs text-secondary">
          <AlertCircle size={15} className="shrink-0 text-primary" />
          <span>{error}</span>
        </div>
      )}

      <form onSubmit={handleFormSubmit} className="mt-5 space-y-4" autoComplete="off">
        <div>
          <label htmlFor="email" className="mb-1.5 block text-xs font-semibold text-secondary">
            Email
          </label>
          <div className="relative flex items-center">
            <User size={17} className="pointer-events-none absolute left-3.5 text-secondary" />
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
              className="auth-input"
            />
          </div>
        </div>

        <div>
          <div className="mb-1.5 flex items-center justify-between">
            <label htmlFor="password" className="block text-xs font-semibold text-secondary">
              Password
            </label>
            <Link href="/forgot-password" className="text-xs font-medium text-accent underline-offset-2 hover:text-accent-hover hover:underline">
              Forgot password?
            </Link>
          </div>
          <div className="relative flex items-center">
            <Lock size={16} className="pointer-events-none absolute left-3.5 text-secondary" />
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
              className="auth-input pr-10"
            />
            <button
              type="button"
              tabIndex={-1}
              onClick={() => setShowPassword(!showPassword)}
              className="absolute right-3 cursor-pointer p-1 text-secondary transition hover:text-primary"
              aria-label={showPassword ? 'Hide password' : 'Show password'}
            >
              {showPassword ? <EyeOff size={16} /> : <Eye size={16} />}
            </button>
          </div>
        </div>

        <div className="pt-1">
          <AuthButton type="button" id="do-login" onClick={handleFormSubmit} disabled={loading} loading={loading}>
            {loading ? 'Signing in…' : 'Sign in'}
          </AuthButton>
        </div>
      </form>

      <div className="mt-4 space-y-3">
        {sso?.enabled && (
          <button
            type="button"
            onClick={startSSO}
            className="flex h-[42px] w-full cursor-pointer items-center justify-center gap-2 rounded-xl border border-hairline bg-surface-subtle text-xs font-semibold text-primary transition hover:bg-surface-elevated active:scale-[0.98]"
          >
            <Building2 size={15} />
            <span>Sign in with Enterprise SSO</span>
          </button>
        )}
      </div>

      <p className="mt-5 text-[12px] text-secondary">
        New to Breno?{' '}
        <Link href="/register" className="font-semibold text-accent underline-offset-2 hover:text-accent-hover hover:underline">
          Create workspace
        </Link>
      </p>
    </AuthShell>
  );
}
