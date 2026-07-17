'use client';

import React, { useState } from 'react';
import { Button } from '@/components/ui/button';
import { Input } from '@/components/ui/input';
import { UserPlus, Mail, Lock, Share2, AlertCircle, CheckCircle2 } from 'lucide-react';
import { useRouter } from 'next/navigation';
import Link from 'next/link';
import { useAuth } from '@/contexts/auth-context';

export default function RegisterPage() {
  const [name, setName] = useState('');
  const [email, setEmail] = useState('');
  const [password, setPassword] = useState('');
  const [confirmPassword, setConfirmPassword] = useState('');
  const [accountType, setAccountType] = useState('personal');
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
      const result = await register(name, email, password, accountType);
      if (result.success) {
        setSuccess('Account created successfully! Taking you to your workspace...');
        // Personal accounts land on Cards — the thing they came to build.
        router.push(accountType === 'personal' ? '/cards' : '/dashboard');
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
        <div className="h-12 w-12 flex items-center justify-center mb-3">
          <img src="/logo-light.png" alt="sirmX Logo" className="h-full w-auto object-contain dark:hidden" />
          <img src="/logo-dark.png" alt="sirmX Logo" className="h-full w-auto object-contain hidden dark:block" />
        </div>
        <h2 className="text-lg font-bold tracking-tight text-slate-900 dark:text-slate-100 leading-tight">Create Account</h2>
        <p className="text-xs text-slate-500 mt-1">
          Register for sirmX
        </p>
      </div>

      {error && (
        <div className="flex items-center gap-2 p-3 rounded-lg border border-rose-200 bg-rose-50 text-xs text-rose-600">
          <AlertCircle size={14} />
          <span>{error}</span>
        </div>
      )}

      {success && (
        <div className="flex items-center gap-2 p-3 rounded-lg border border-emerald-500/30 bg-emerald-500/10 text-xs text-emerald-400">
          <CheckCircle2 size={14} />
          <span>{success}</span>
        </div>
      )}

      <form className="space-y-4" onSubmit={handleRegister}>
        <div className="space-y-1.5">
          <label className="text-xs font-semibold text-slate-500 dark:text-slate-400">Account Type</label>
          <div className="grid grid-cols-2 gap-3">
            <button
              type="button"
              id="register-personal-btn"
              onClick={() => setAccountType('personal')}
              className={`flex flex-col items-center justify-center p-3 rounded-lg border text-center transition-all ${
                accountType === 'personal'
                  ? 'border-indigo-600 bg-indigo-50/50 dark:bg-indigo-950/20 text-indigo-600 dark:text-indigo-400'
                  : 'border-slate-200 dark:border-slate-800 text-slate-600 dark:text-slate-400 hover:bg-slate-50 dark:hover:bg-slate-900/50'
              }`}
            >
              <span className="text-xs font-bold">For myself</span>
              <span className="text-[10px] text-slate-500 dark:text-slate-400 mt-0.5">Personal Edition</span>
            </button>
            <button
              type="button"
              id="register-org-btn"
              onClick={() => setAccountType('organization')}
              className={`flex flex-col items-center justify-center p-3 rounded-lg border text-center transition-all ${
                accountType === 'organization'
                  ? 'border-indigo-600 bg-indigo-50/50 dark:bg-indigo-950/20 text-indigo-600 dark:text-indigo-400'
                  : 'border-slate-200 dark:border-slate-800 text-slate-600 dark:text-slate-400 hover:bg-slate-50 dark:hover:bg-slate-900/50'
              }`}
            >
              <span className="text-xs font-bold">For my team</span>
              <span className="text-[10px] text-slate-500 dark:text-slate-400 mt-0.5">Organization Edition</span>
            </button>
          </div>
        </div>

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
          label="Corporate Email Address"
          placeholder="jane@company.com"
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

        <Button
          variant="primary"
          type="submit"
          disabled={loading}
          className="w-full justify-center bg-indigo-600 hover:bg-indigo-500 text-white font-bold"
        >
          {loading ? 'Creating Account...' : 'Create Account'}
        </Button>
      </form>

      <p className="text-xs text-center text-slate-500">
        Already have an account?{' '}
        <Link href="/login" className="text-indigo-600 hover:text-indigo-700 font-semibold">
          Sign In
        </Link>
      </p>
    </div>
  );
}
