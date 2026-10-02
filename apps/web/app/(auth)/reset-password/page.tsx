'use client';

import React, { useState, Suspense } from 'react';
import { Button } from '@/components/ui/button';
import { Input } from '@/components/ui/input';
import { Lock, Share2, AlertCircle, CheckCircle2 } from 'lucide-react';
import { useRouter, useSearchParams } from 'next/navigation';
import Link from 'next/link';

function ResetPasswordForm() {
  const [password, setPassword] = useState('');
  const [confirmPassword, setConfirmPassword] = useState('');
  const [error, setError] = useState('');
  const [success, setSuccess] = useState('');
  const [loading, setLoading] = useState(false);
  const router = useRouter();
  const searchParams = useSearchParams();
  const token = searchParams.get('token');

  const handleSubmit = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!password || !confirmPassword) return;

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
      const response = await fetch('/api/auth/reset-password', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ token, password }),
      });
      const data = await response.json();

      if (response.ok && data.success) {
        setSuccess('Password reset successfully! Redirecting to login...');
        setTimeout(() => router.push('/login'), 2000);
      } else {
        setError(data.error?.message || 'Failed to reset password. The link may have expired.');
      }
    } catch {
      setError('A network error occurred.');
    } finally {
      setLoading(false);
    }
  };

  if (!token) {
    return (
      <div className="flex flex-col items-center gap-4 text-center">
        <AlertCircle size={32} className="text-secondary" />
        <p className="text-sm text-secondary">Invalid or missing reset token.</p>
        <Link href="/forgot-password" className="text-xs text-action-primary hover:text-action-primary-hover font-semibold">
          Request a new reset link
        </Link>
      </div>
    );
  }

  return (
    <div className="space-y-6 select-none font-sans">
      <div className="flex flex-col items-center justify-center text-center">
        <div className="h-12 w-12 rounded-sm bg-action-primary flex items-center justify-center text-action-primary-text mb-3 shadow-md">
          <Share2 size={24} />
        </div>
        <h2 className="text-lg font-bold tracking-tight text-primary leading-tight">Set New Password</h2>
        <p className="text-xs text-secondary mt-1">
          Enter your new password below
        </p>
      </div>

      {error && (
        <div className="flex items-center gap-2 p-3 rounded-lg border border-hairline bg-surface-subtle text-xs text-secondary">
          <AlertCircle size={14} />
          <span>{error}</span>
        </div>
      )}

      {success && (
        <div className="flex items-center gap-2 p-3 rounded-lg border border-hairline bg-surface-subtle text-xs text-secondary">
          <CheckCircle2 size={14} />
          <span>{success}</span>
        </div>
      )}

      <form className="space-y-4" onSubmit={handleSubmit}>
        <Input
          type="password"
          label="New Password"
          placeholder="At least 8 characters"
          value={password}
          onChange={(e) => setPassword(e.target.value)}
          icon={<Lock size={16} />}
          required
          helperText="Min 8 characters"
        />
        <Input
          type="password"
          label="Confirm New Password"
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
          className="w-full justify-center bg-action-primary hover:bg-action-primary-hover text-action-primary-text font-bold"
        >
          {loading ? 'Resetting...' : 'Reset Password'}
        </Button>
      </form>

      <div className="flex justify-center">
        <Link href="/login" className="text-xs text-action-primary hover:text-action-primary-hover font-semibold">
          Back to Sign In
        </Link>
      </div>
    </div>
  );
}

export default function ResetPasswordPage() {
  return (
    <Suspense fallback={<div className="text-center text-secondary">Loading...</div>}>
      <ResetPasswordForm />
    </Suspense>
  );
}
