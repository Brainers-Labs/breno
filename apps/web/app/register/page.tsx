'use client';

import React, { useState } from 'react';
import { UserPlus, Mail, Lock, AlertCircle, CheckCircle2, Loader2, Sparkles, Building2, User, ShieldCheck, Briefcase } from 'lucide-react';
import Link from 'next/link';
import { useRouter } from 'next/navigation';
import { OAuthButtons } from '@/components/auth/oauth-buttons';
import { useAuth } from '@/contexts/auth-context';
import { Logo } from '@/components/brand/Logo';
import { isPersonalEmail } from '@/lib/email-validator';

type AccountType = 'personal' | 'organization';

const INDIVIDUAL_PITCH_POINTS = [
  { icon: Sparkles, text: 'Capture anything — notes, papers, meetings, bookmarks — into one connected brain' },
  { icon: User, text: 'Personal and private: strictly isolated knowledge with zero external data sharing' },
  { icon: ShieldCheck, text: 'Encrypted at rest, exportable any time, always grounded with real citations' },
];

const ORGANIZATION_PITCH_POINTS = [
  { icon: Building2, text: 'Unified knowledge graph indexing files, chats, and apps across your company' },
  { icon: Briefcase, text: 'Autonomous agent runtime for research, reporting, quizzes, and automated workflows' },
  { icon: ShieldCheck, text: 'Enterprise-grade governance, multi-tenancy, granular RBAC, and full audit trails' },
];

export default function RegisterPage() {
  const [accountType, setAccountType] = useState<AccountType>('personal');
  const [name, setName] = useState('');
  const [organizationName, setOrganizationName] = useState('');
  const [email, setEmail] = useState('');
  const [password, setPassword] = useState('');
  const [confirmPassword, setConfirmPassword] = useState('');
  const [error, setError] = useState('');
  const [success, setSuccess] = useState('');
  const [loading, setLoading] = useState(false);
  const router = useRouter();
  const { register } = useAuth();

  const isOrg = accountType === 'organization';
  const hasPersonalEmailConflict = isOrg && email.includes('@') && isPersonalEmail(email);

  const handleRegister = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!name.trim() || !email.trim() || !password) return;

    if (isOrg && !organizationName.trim()) {
      setError('Please provide your organization or company name.');
      return;
    }

    if (isOrg && isPersonalEmail(email)) {
      setError('Organization accounts require a corporate work email address (e.g. name@company.com).');
      return;
    }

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
        accountType,
        isOrg ? organizationName.trim() : undefined
      );

      if (result.success) {
        const dest = result.home || (isOrg ? '/dashboard' : '/library');
        setSuccess(isOrg ? 'Organization created! Redirecting to dashboard…' : 'Account created! Opening your library…');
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

  const pitchPoints = isOrg ? ORGANIZATION_PITCH_POINTS : INDIVIDUAL_PITCH_POINTS;

  return (
    <div className="mx-auto flex w-full max-w-6xl items-center justify-between gap-16">
      {/* Left: Brand narrative — adaptive based on selected account type */}
      <div className="relative z-10 hidden max-w-lg flex-1 lg:block">
        <span className="text-[11px] font-bold uppercase tracking-[0.2em] text-violet/80">
          {isOrg ? 'Enterprise Intelligence Operating System' : 'The Operating System for Personal Intelligence'}
        </span>
        <h1 className="mt-4 font-display text-4xl font-bold leading-[1.1] tracking-tight text-white xl:text-5xl">
          {isOrg ? 'Empower your organization with living intelligence.' : 'Your personal second brain starts here.'}
        </h1>
        <p className="mt-5 text-[15px] leading-relaxed text-white/60">
          {isOrg
            ? 'Connect your company’s scattered files, discussions, and tools into one living intelligence model that your teams can question, reason with, and act upon.'
            : 'Capture everything you read, hear, and decide into one private knowledge network — with grounded answers, provenance, and citations back to your sources.'}
        </p>
        <ul className="mt-8 space-y-4">
          {pitchPoints.map(({ icon: Icon, text }) => (
            <li key={text} className="flex items-start gap-3">
              <span className="flex h-8 w-8 shrink-0 items-center justify-center rounded-lg border border-white/10 bg-white/[0.05] text-violet">
                <Icon size={15} />
              </span>
              <span className="pt-1.5 text-sm text-white/70">{text}</span>
            </li>
          ))}
        </ul>
      </div>

      {/* Right: Glass Card */}
      <div className="relative z-10 w-full max-w-md shrink-0">
        <div className="rounded-3xl border border-white/10 bg-[#090b10]/90 p-8 shadow-2xl shadow-black/40 backdrop-blur-xl">
          <div className="flex flex-col items-center justify-center text-center">
            <Logo size={34} className="mb-4" />
            <h2 className="text-lg font-bold tracking-tight text-white leading-tight">Create your account</h2>
            <p className="text-xs text-white/50 mt-1">Select your account edition to get started</p>
          </div>

          {/* Account Type Selector Toggle */}
          <div className="mt-5 grid grid-cols-2 gap-1.5 rounded-xl border border-white/10 bg-white/[0.03] p-1">
            <button
              type="button"
              onClick={() => {
                setAccountType('personal');
                setError('');
              }}
              className={`flex items-center justify-center gap-2 rounded-lg py-2 text-xs font-semibold transition ${
                accountType === 'personal'
                  ? 'bg-gradient-to-r from-violet to-electric text-white shadow-md shadow-violet/20'
                  : 'text-white/60 hover:text-white hover:bg-white/[0.04]'
              }`}
            >
              <User size={14} />
              <span>Individual</span>
            </button>
            <button
              type="button"
              onClick={() => {
                setAccountType('organization');
                setError('');
              }}
              className={`flex items-center justify-center gap-2 rounded-lg py-2 text-xs font-semibold transition ${
                accountType === 'organization'
                  ? 'bg-gradient-to-r from-violet to-electric text-white shadow-md shadow-violet/20'
                  : 'text-white/60 hover:text-white hover:bg-white/[0.04]'
              }`}
            >
              <Building2 size={14} />
              <span>Organization</span>
            </button>
          </div>

          {/* Edition description badge */}
          <div className="mt-3 px-1 text-center">
            <p className="text-[11px] text-white/40">
              {isOrg
                ? '🏢 For companies & teams • Work email required'
                : '👤 For solo professionals & students • Free forever'}
            </p>
          </div>

          {error && (
            <div className="mt-4 flex items-center gap-2 p-3 rounded-lg border border-error/30 bg-error/10 text-xs text-error">
              <AlertCircle size={14} className="shrink-0" />
              <span>{error}</span>
            </div>
          )}

          {hasPersonalEmailConflict && (
            <div className="mt-4 flex items-start gap-2 p-3 rounded-lg border border-amber-500/30 bg-amber-500/10 text-xs text-amber-300">
              <AlertCircle size={14} className="shrink-0 mt-0.5" />
              <div>
                <p className="font-semibold">Corporate email required</p>
                <p className="mt-0.5 text-white/70">
                  Organization accounts must use a business email (e.g. name@company.com). To use a personal email, switch to an <strong>Individual</strong> account above.
                </p>
              </div>
            </div>
          )}

          {success && (
            <div className="mt-4 flex items-center gap-2 p-3 rounded-lg border border-success/30 bg-success/10 text-xs text-success">
              <CheckCircle2 size={14} className="shrink-0" />
              <span>{success}</span>
            </div>
          )}

          <form className="mt-4 space-y-3.5" onSubmit={handleRegister}>
            <div className="flex flex-col gap-1">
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

            {isOrg && (
              <div className="flex flex-col gap-1">
                <label className="text-xs font-semibold text-white/50">Organization / Company name</label>
                <div className="relative flex items-center">
                  <Building2 size={16} className="absolute left-4 text-white/30 pointer-events-none" />
                  <input
                    type="text"
                    placeholder="Acme Corp"
                    value={organizationName}
                    onChange={(e) => setOrganizationName(e.target.value)}
                    required={isOrg}
                    className="w-full rounded-xl border border-white/10 bg-white/[0.04] pl-11 pr-4 py-2.5 text-sm text-white placeholder:text-white/25 transition focus:outline-none focus:border-violet/50 focus:bg-white/[0.06]"
                  />
                </div>
              </div>
            )}

            <div className="flex flex-col gap-1">
              <div className="flex items-center justify-between">
                <label className="text-xs font-semibold text-white/50">
                  {isOrg ? 'Work email address' : 'Email address'}
                </label>
                {isOrg && (
                  <span className="text-[10px] text-violet font-medium">Business email</span>
                )}
              </div>
              <div className="relative flex items-center">
                <Mail size={16} className="absolute left-4 text-white/30 pointer-events-none" />
                <input
                  type="email"
                  placeholder={isOrg ? 'you@company.com' : 'you@example.com'}
                  value={email}
                  onChange={(e) => setEmail(e.target.value)}
                  required
                  className={`w-full rounded-xl border bg-white/[0.04] pl-11 pr-4 py-2.5 text-sm text-white placeholder:text-white/25 transition focus:outline-none ${
                    hasPersonalEmailConflict
                      ? 'border-amber-500/70 focus:border-amber-500'
                      : 'border-white/10 focus:border-violet/50 focus:bg-white/[0.06]'
                  }`}
                />
              </div>
            </div>

            <div className="flex flex-col gap-1">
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

            <div className="flex flex-col gap-1">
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
              disabled={loading || hasPersonalEmailConflict}
              className="w-full mt-2 flex items-center justify-center gap-2 rounded-xl bg-gradient-to-r from-violet to-electric px-4 py-2.5 text-sm font-bold text-white shadow-lg shadow-violet/20 transition hover:brightness-110 disabled:opacity-50 disabled:cursor-not-allowed"
            >
              {loading && <Loader2 size={15} className="animate-spin" />}
              {loading
                ? 'Creating account…'
                : isOrg
                ? 'Create Organization Account'
                : 'Create Individual Account'}
            </button>
          </form>

          {!isOrg && (
            <div className="mt-4">
              <OAuthButtons />
            </div>
          )}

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
