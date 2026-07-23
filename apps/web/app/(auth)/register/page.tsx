'use client';

import React, { useState } from 'react';
import { Input } from '@/components/ui/input';
import { UserPlus, Mail, Lock, AlertCircle, CheckCircle2, Loader2 } from 'lucide-react';
import { useRouter } from 'next/navigation';
import Link from 'next/link';
import { LogoMark } from '@/components/brand/Logo';
import { OAuthButtons } from '@/components/auth/oauth-buttons';
import { useAuth } from '@/contexts/auth-context';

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
    <div className="space-y-6 select-none font-sans">
      <div className="flex flex-col items-center justify-center text-center">
        <div className="h-12 flex items-center justify-center mb-3">
          <LogoMark size={40} />
        </div>
        <h2 className="text-lg font-bold tracking-tight text-ink-1000 dark:text-paper-0 leading-tight">Create your account</h2>
        <p className="text-xs text-ink-500 mt-1">
          Your second brain starts here.
        </p>
      </div>

      {error && (
        <div className="flex items-center gap-2 p-3 rounded-lg border border-error/30 bg-error/10 text-xs text-error">
          <AlertCircle size={14} />
          <span>{error}</span>
        </div>
      )}

      {success && (
        <div className="flex items-center gap-2 p-3 rounded-lg border border-success/30 bg-success/10 text-xs text-success">
          <CheckCircle2 size={14} />
          <span>{success}</span>
        </div>
      )}

      <form className="space-y-4" onSubmit={handleRegister}>
        <Input
          type="text"
          label="Full Name"
          placeholder="Jane Doe"
          value={name}
          onChange={(e) => setName(e.target.value)}
          icon={<UserPlus size={16} />}
          required
        />
        <Input
          type="email"
          label="Email Address"
          placeholder="jane@example.com"
          value={email}
          onChange={(e) => setEmail(e.target.value)}
          icon={<Mail size={16} />}
          required
        />
        <Input
          type="password"
          label="Password"
          placeholder="At least 8 characters"
          value={password}
          onChange={(e) => setPassword(e.target.value)}
          icon={<Lock size={16} />}
          required
          helperText="Min 8 characters"
        />
        <Input
          type="password"
          label="Confirm Password"
          placeholder="Re-enter your password"
          value={confirmPassword}
          onChange={(e) => setConfirmPassword(e.target.value)}
          icon={<Lock size={16} />}
          required
        />

        <button
          type="submit"
          disabled={loading}
          className="w-full flex items-center justify-center gap-2 px-4 py-2.5 rounded-lg bg-ink-1000 hover:bg-ink-900 dark:bg-paper-0 dark:hover:bg-ink-075 text-paper-0 dark:text-ink-1000 text-sm font-bold disabled:opacity-50 transition"
        >
          {loading && <Loader2 size={15} className="animate-spin" />}
          {loading ? 'Creating Account...' : 'Create Account'}
        </button>
      </form>

      <OAuthButtons />

      <p className="text-xs text-center text-ink-500">
        Already have an account?{' '}
        <Link href="/login" className="text-ink-1000 dark:text-paper-0 underline underline-offset-4 font-semibold">
          Sign In
        </Link>
      </p>
    </div>
  );
}
