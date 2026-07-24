'use client';

import React, { useState } from 'react';
import { UserPlus, Mail, Lock, AlertCircle, CheckCircle2, Loader2, Sparkles, Users, Lock as LockIcon } from 'lucide-react';
import Link from 'next/link';
import { useRouter } from 'next/navigation';
import { OAuthButtons } from '@/components/auth/oauth-buttons';
import { useAuth } from '@/contexts/auth-context';
import { Logo } from '@/components/brand/Logo';

const PITCH_POINTS = [
  { icon: Sparkles, text: 'Save anything — articles, papers, meetings — and ask questions across all of it' },
  { icon: Users, text: 'Free for individuals. Invite your team or organization the moment you need to' },
  { icon: LockIcon, text: 'Your knowledge stays yours: encrypted at rest, exportable any time, never sold' },
];

export default function RegisterPage() {
  const [name, setName] = useState('');
  const [email, setEmail] = useState('');
  const [password, setPassword] = useState('');
  const [confirmPassword, setConfirmPassword] = useState('');
  const [error, setError] = useState('');
  const [success, setSuccess] = useState('');
  const [loading, setLoading] = useState(false);
  const router = useRouter();
  const { register } = useAuth();

  const handleRegister = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!name || !email || !password) return;

    if (password !== confirmPassword) {
      setError('Passwords do not match');
      return;
    }

    if (password.length < 8) {
      setError('Password must be at least 8 characters');
      return;
    }

    setLoading(true);
    setError('');
    setSuccess('');

    try {
      // Everyone signs up as a personal account (an org-of-one). Organizations
      // are created later from inside the app — see create-org-modal.tsx. The
      // edition must be sent explicitly: the backend defaults an empty
      // account_type to "organization".
      const result = await register(name, email, password, 'personal');
      if (result.success) {
        setSuccess('Account created! Taking you to your library...');
        router.push('/library');
      } else {
        setError(result.error || 'Registration failed. Please try again.');
      }
    } catch {
      setError('A network error occurred.');
    } finally {
      setLoading(false);
    }
  };

  return (
    <div className="mx-auto flex w-full max-w-6xl items-center justify-between gap-16">
      {/* Left: brand narrative — same treatment as /login, hidden below lg */}
      <div className="relative z-10 hidden max-w-lg flex-1 lg:block">
        <span className="text-[11px] font-bold uppercase tracking-[0.2em] text-violet/80">
          The Operating System for Human Intelligence
        </span>
        <h1 className="mt-4 font-display text-4xl font-bold leading-[1.1] tracking-tight text-white xl:text-5xl">
          Your second brain starts here.
        </h1>
        <p className="mt-5 text-[15px] leading-relaxed text-white/60">
          Create a free personal account in seconds. Arvix connects everything you save into one
          living knowledge graph — and it's ready to grow into your whole organization's
          intelligence layer whenever you are.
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
            <h2 className="text-lg font-bold tracking-tight text-white leading-tight">Create your account</h2>
            <p className="text-xs text-white/50 mt-1">Free for individuals — upgrade any time</p>
          </div>

          {error && (
            <div className="mt-6 flex items-center gap-2 p-3 rounded-lg border border-error/30 bg-error/10 text-xs text-error">
              <AlertCircle size={14} className="shrink-0" />
              <span>{error}</span>
            </div>
          )}

          {success && (
            <div className="mt-6 flex items-center gap-2 p-3 rounded-lg border border-success/30 bg-success/10 text-xs text-success">
              <CheckCircle2 size={14} className="shrink-0" />
              <span>{success}</span>
            </div>
          )}

          <form className="mt-6 space-y-4" onSubmit={handleRegister}>
            <div className="flex flex-col gap-1.5">
              <label className="text-xs font-semibold text-white/50">Full name</label>
              <div className="relative flex items-center">
                <UserPlus size={16} className="absolute left-4 text-white/30 pointer-events-none" />
                <input
                  type="text"
                  placeholder="Jane Doe"
                  value={name}
                  onChange={(e) => setName(e.target.value)}
                  required
                  className="w-full rounded-xl border border-white/10 bg-white/[0.04] pl-11 pr-4 py-2.5 text-sm text-white placeholder:text-white/25 transition focus:outline-none focus:border-violet/50 focus:bg-white/[0.06]"
                />
              </div>
            </div>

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
                <Lock size={16} className="absolute left-4 text-white/30 pointer-events-none" />
                <input
                  type="password"
                  placeholder="At least 8 characters"
                  value={password}
                  onChange={(e) => setPassword(e.target.value)}
                  required
                  className="w-full rounded-xl border border-white/10 bg-white/[0.04] pl-11 pr-4 py-2.5 text-sm text-white placeholder:text-white/25 transition focus:outline-none focus:border-violet/50 focus:bg-white/[0.06]"
                />
              </div>
            </div>

            <div className="flex flex-col gap-1.5">
              <label className="text-xs font-semibold text-white/50">Confirm password</label>
              <div className="relative flex items-center">
                <Lock size={16} className="absolute left-4 text-white/30 pointer-events-none" />
                <input
                  type="password"
                  placeholder="Re-enter your password"
                  value={confirmPassword}
                  onChange={(e) => setConfirmPassword(e.target.value)}
                  required
                  className="w-full rounded-xl border border-white/10 bg-white/[0.04] pl-11 pr-4 py-2.5 text-sm text-white placeholder:text-white/25 transition focus:outline-none focus:border-violet/50 focus:bg-white/[0.06]"
                />
              </div>
            </div>

            <button
              type="submit"
              disabled={loading}
              className="w-full flex items-center justify-center gap-2 rounded-xl bg-gradient-to-r from-violet to-electric px-4 py-2.5 text-sm font-bold text-white shadow-lg shadow-violet/20 transition hover:brightness-110 disabled:opacity-50"
            >
              {loading && <Loader2 size={15} className="animate-spin" />}
              {loading ? 'Creating account…' : 'Create account'}
            </button>
          </form>

          <div className="mt-4">
            <OAuthButtons />
          </div>

          <p className="mt-6 text-xs text-center text-white/40">
            Already have an account?{' '}
            <Link href="/login" className="text-white/80 hover:text-white font-semibold transition">
              Sign in
            </Link>
          </p>
        </div>
      </div>
    </div>
  );
}
