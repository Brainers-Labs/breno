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
import { AuthShell } from '@/components/auth/auth-shell';
import { AuthButton } from '@/components/auth/auth-button';

import { useAuth } from '@/contexts/auth-context';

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

  const [registeredEmail, setRegisteredEmail] = useState('');
  const [resending, setResending] = useState(false);
  const [resendStatus, setResendStatus] = useState<string | null>(null);

  const router = useRouter();
  const { register } = useAuth();
  const plan = useSearchParams().get('plan') || undefined;

  useEffect(() => {
    fetch('/api/auth/oidc/config')
      .then((r) => r.json())
      .then((d) => setSso(d.data ?? null))
      .catch(() => setSso(null));
  }, []);

  const handleResend = async () => {
    setResending(true);
    setResendStatus(null);
    try {
      const res = await fetch('/api/auth/resend-verification', { method: 'POST' });
      if (res.ok) {
        setResendStatus('Verification link resent. Please check your inbox.');
      } else {
        setResendStatus('Could not resend link. Please try again shortly.');
      }
    } catch {
      setResendStatus('Network error while resending link.');
    } finally {
      setResending(false);
    }
  };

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

    const targetEmail = email.trim().toLowerCase();

    try {
      const result = await register(
        name.trim(),
        targetEmail,
        password,
        workspaceName.trim() || undefined,
        plan
      );

      if (result.success) {
        setRegisteredEmail(targetEmail);
      } else {
        setError(result.error || 'Registration failed. Please try again.');
      }
    } catch {
      setError('A network error occurred. Please check your connection.');
    } finally {
      setLoading(false);
    }
  };

  if (registeredEmail) {
    return (
      <AuthShell>
        <div className="mt-6 space-y-5">
          <div className="flex h-12 w-12 items-center justify-center rounded-2xl border border-hairline bg-surface-subtle text-primary">
            <Mail size={22} className="text-primary" />
          </div>

          <div>
            <h1 className="font-display text-[1.75rem] font-semibold leading-tight tracking-[-0.03em] text-primary">
              Verify your email
            </h1>
            <p className="mt-2 text-sm leading-relaxed text-secondary">
              We’ve sent a verification link to{' '}
              <span className="font-semibold text-primary">{registeredEmail}</span>.
              Click the link in your email to automatically verify your account and access your dashboard.
            </p>
          </div>

          {resendStatus && (
            <div role="status" className="flex items-center gap-2 rounded-xl border border-hairline bg-surface-subtle p-3 text-xs text-secondary">
              <CheckCircle2 size={15} className="shrink-0 text-primary" />
              <span>{resendStatus}</span>
            </div>
          )}

          <div className="rounded-xl border border-hairline bg-surface-subtle p-4 text-xs text-secondary space-y-1.5">
            <p className="font-medium text-primary">Automatic verification</p>
            <p>Once you click the link in your email, your workspace will be verified immediately and you will be taken straight to your dashboard.</p>
          </div>

          <div className="pt-2 flex flex-col gap-2.5">
            <Link
              href="/home"
              className="flex h-11 w-full items-center justify-center rounded-full bg-action-primary text-sm font-semibold text-action-primary-text transition hover:bg-action-primary-hover active:scale-[0.98]"
            >
              Continue to dashboard
            </Link>

            <button
              type="button"
              onClick={handleResend}
              disabled={resending}
              className="flex h-10 w-full items-center justify-center rounded-full border border-hairline bg-surface text-xs font-semibold text-secondary transition hover:bg-surface-subtle hover:text-primary disabled:opacity-50"
            >
              {resending ? 'Sending…' : 'Resend verification link'}
            </button>
          </div>

          <p className="text-center text-xs text-muted">
            Wrong email address?{' '}
            <button
              type="button"
              onClick={() => { setRegisteredEmail(''); setError(''); }}
              className="font-medium text-accent underline-offset-2 hover:underline"
            >
              Create workspace with another email
            </button>
          </p>
        </div>
      </AuthShell>
    );
  }

  const isFormValid =
    name.trim().length > 0 &&
    email.trim().length > 0 &&
    password.length >= 8 &&
    password === confirmPassword;

  return (
    <AuthShell>
      <h1 className="mt-6 font-display text-[1.75rem] font-semibold leading-tight tracking-[-0.03em] text-primary">
        Create workspace
      </h1>

      {error && (
        <div role="alert" className="mt-5 flex items-center gap-2 rounded-xl border border-hairline bg-surface-subtle p-3 text-xs text-secondary">
          <AlertCircle size={15} className="shrink-0" />
          <span>{error}</span>
        </div>
      )}

      {success && (
        <div role="status" className="mt-5 flex items-center gap-2 rounded-xl border border-hairline bg-surface-subtle p-3 text-xs text-secondary">
          <CheckCircle2 size={15} className="shrink-0" />
          <span>{success}</span>
        </div>
      )}

      <form onSubmit={handleRegister} className="mt-5 space-y-3.5">
        <div>
          <label htmlFor="name" className="mb-1.5 block text-xs font-semibold text-secondary">
            Full name
          </label>
          <div className="relative flex items-center">
            <User size={17} className="pointer-events-none absolute left-3.5 text-secondary" />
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
              className="auth-input"
            />
          </div>
        </div>

        <div>
          <label htmlFor="workspaceName" className="mb-1.5 block text-xs font-semibold text-secondary">
            Workspace name <span className="font-normal text-muted">(optional)</span>
          </label>
          <div className="relative flex items-center">
            <Building2 size={17} className="pointer-events-none absolute left-3.5 text-secondary" />
            <input
              type="text"
              id="workspaceName"
              name="workspaceName"
              autoComplete="organization"
              placeholder="Acme Intelligence"
              value={workspaceName}
              onChange={(e) => setWorkspaceName(e.target.value)}
              disabled={loading}
              className="auth-input"
            />
          </div>
        </div>

        <div>
          <label htmlFor="email" className="mb-1.5 block text-xs font-semibold text-secondary">
            Email address
          </label>
          <div className="relative flex items-center">
            <Mail size={17} className="pointer-events-none absolute left-3.5 text-secondary" />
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
              className="auth-input"
            />
          </div>
        </div>

        <div className="grid gap-3.5 sm:grid-cols-2">
          <div>
            <label htmlFor="password" className="mb-1.5 block text-xs font-semibold text-secondary">
              Password <span className="font-normal text-muted">(min 8)</span>
            </label>
            <div className="relative flex items-center">
              <Lock size={17} className="pointer-events-none absolute left-3.5 text-secondary" />
              <input
                type={showPassword ? 'text' : 'password'}
                id="password"
                name="password"
                autoComplete="new-password"
                placeholder="••••••••"
                value={password}
                onChange={(e) => setPassword(e.target.value)}
                disabled={loading}
                required
                className="auth-input pr-10"
              />
              <button
                type="button"
                tabIndex={-1}
                onClick={() => setShowPassword(!showPassword)}
                className="absolute right-3 text-secondary transition hover:text-primary"
                aria-label={showPassword ? 'Hide password' : 'Show password'}
              >
                {showPassword ? <EyeOff size={16} /> : <Eye size={16} />}
              </button>
            </div>
          </div>

          <div>
            <label htmlFor="confirmPassword" className="mb-1.5 block text-xs font-semibold text-secondary">
              Confirm password
            </label>
            <div className="relative flex items-center">
              <Lock size={17} className="pointer-events-none absolute left-3.5 text-secondary" />
              <input
                type={showConfirmPassword ? 'text' : 'password'}
                id="confirmPassword"
                name="confirmPassword"
                autoComplete="new-password"
                placeholder="••••••••"
                value={confirmPassword}
                onChange={(e) => setConfirmPassword(e.target.value)}
                disabled={loading}
                required
                className="auth-input pr-10"
              />
              <button
                type="button"
                tabIndex={-1}
                onClick={() => setShowConfirmPassword(!showConfirmPassword)}
                className="absolute right-3 text-secondary transition hover:text-primary"
                aria-label={showConfirmPassword ? 'Hide password' : 'Show password'}
              >
                {showConfirmPassword ? <EyeOff size={16} /> : <Eye size={16} />}
              </button>
            </div>
          </div>
        </div>

        <div className="pt-1">
          <AuthButton type="submit" id="do-register" disabled={!isFormValid || loading} loading={loading}>
            {loading ? 'Creating workspace…' : 'Create Breno workspace'}
          </AuthButton>
        </div>
      </form>

      {sso?.enabled && (
      <div className="mt-5">
        <button
          type="button"
          id="alternativeMethods"
          onClick={() => setShowOtherMethods(!showOtherMethods)}
          className="flex h-[42px] w-full items-center justify-between rounded-xl border border-hairline bg-surface-subtle px-3.5 text-[12px] font-medium text-secondary transition hover:bg-surface-elevated"
          aria-expanded={showOtherMethods}
        >
          <span>Other registration methods</span>
          <ChevronDown size={16} className={`transition-transform duration-200 ${showOtherMethods ? 'rotate-180' : ''}`} />
        </button>

        {showOtherMethods && (
          <div className="mt-3 space-y-3 rounded-xl border border-hairline bg-surface p-4">
            {sso?.enabled && (
              <button
                type="button"
                onClick={startSSO}
                className="flex w-full items-center justify-center gap-2 rounded-lg border border-hairline bg-surface-subtle py-2.5 text-xs font-semibold text-primary transition hover:bg-surface-elevated"
              >
                <Building2 size={15} />
                Sign up with SSO
              </button>
            )}
          </div>
        )}
      </div>
      )}

      <p className="mt-5 text-[12px] text-secondary">
        Already have an account?{' '}
        <Link href="/login" className="font-semibold text-accent underline-offset-2 hover:text-accent-hover hover:underline">
          Sign in
        </Link>
      </p>
    </AuthShell>
  );
}
