'use client';

import React, { useState } from 'react';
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
import { useRouter } from 'next/navigation';
import { OAuthButtons } from '@/components/auth/oauth-buttons';
import { useAuth } from '@/contexts/auth-context';
import { Logo } from '@/components/brand/Logo';
import { isPersonalEmail } from '@/lib/email-validator';

type AccountType = 'personal' | 'organization';

export default function RegisterPage() {
  const [accountType, setAccountType] = useState<AccountType>('personal');
  const [name, setName] = useState('');
  const [organizationName, setOrganizationName] = useState('');
  const [email, setEmail] = useState('');
  const [password, setPassword] = useState('');
  const [confirmPassword, setConfirmPassword] = useState('');
  const [showPassword, setShowPassword] = useState(false);
  const [showConfirmPassword, setShowConfirmPassword] = useState(false);
  const [showOtherMethods, setShowOtherMethods] = useState(false);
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
        setSuccess(isOrg ? 'Organization registered! Redirecting…' : 'Account created! Redirecting…');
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
    password === confirmPassword &&
    (!isOrg || organizationName.trim().length > 0) &&
    !hasPersonalEmailConflict;

  return (
    <div className="flex flex-col md:flex-row min-h-screen w-full select-none overflow-x-hidden">
      {/* ------------------------------------------------------------- */}
      {/* 1. Left Decoration Panel (MinIO Object Store aesthetic)       */}
      {/* ------------------------------------------------------------- */}
      <div className="hidden md:flex flex-col relative min-h-screen flex-1 bg-[#000106] overflow-hidden">
        {/* Pitch / Promo Container */}
        <div className="absolute top-[160px] lg:top-[190px] left-1/2 -translate-x-1/2 w-[82%] max-w-[687px] z-20">
          <h1 className="text-white text-[38px] lg:text-[46px] font-black leading-[48px] lg:leading-[58px] tracking-tight text-left">
            High-Performance Intelligence Platform
          </h1>
          <p className="mt-7 max-w-[542px] text-white/90 text-[16px] lg:text-[18px] font-light leading-[28px] lg:leading-[32px] text-left [text-shadow:0_0_5px_rgba(0,0,0,0.8)]">
            Breno is a cloud-native intelligence platform built to unify your organization&apos;s
            unstructured data, documents, and enterprise workflows with verifiable citations and
            enterprise-grade security. To learn more, visit{' '}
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
        <div className="h-[200px] flex flex-col items-center justify-center border-b border-slate-200/80 bg-white shadow-[0_3px_10px_2px_rgba(0,0,0,0.06)] px-6">
          <div className="flex flex-col items-center select-none">
            <div className="flex items-center gap-2 mb-1">
              <span className="text-[#C51B3F] text-[13px] font-black tracking-widest uppercase">
                BRENO
              </span>
            </div>
            <div className="flex items-center gap-2.5">
              <Logo size={28} className="text-slate-900" />
              <span className="text-[32px] lg:text-[35px] font-extrabold tracking-tight text-slate-900 uppercase font-sans">
                ENTERPRISE SYSTEM
              </span>
            </div>
            <div className="flex items-center gap-1.5 mt-2 bg-slate-900 text-white text-[9.5px] font-black tracking-widest px-2.5 py-0.5 rounded uppercase shadow-sm">
              <ShieldCheck size={11} className="text-emerald-400" />
              <span>REGISTRATION PORTAL</span>
            </div>
          </div>
        </div>

        {/* Main Form Container */}
        <div className="pt-6 pb-4 px-6 flex-1 flex flex-col items-center">
          <div className="w-[328px] flex-1 flex flex-col justify-between">
            <div>
              {/* Account Type Toggle */}
              <div className="mb-4 grid grid-cols-2 gap-1 rounded-[4px] border border-slate-300 bg-slate-100 p-1">
                <button
                  type="button"
                  onClick={() => {
                    setAccountType('personal');
                    setError('');
                  }}
                  className={`py-1.5 text-xs font-semibold rounded-[3px] transition ${
                    accountType === 'personal'
                      ? 'bg-white text-slate-900 shadow-sm border border-slate-200'
                      : 'text-slate-600 hover:text-slate-900'
                  }`}
                >
                  Individual
                </button>
                <button
                  type="button"
                  onClick={() => {
                    setAccountType('organization');
                    setError('');
                  }}
                  className={`py-1.5 text-xs font-semibold rounded-[3px] transition ${
                    accountType === 'organization'
                      ? 'bg-white text-slate-900 shadow-sm border border-slate-200'
                      : 'text-slate-600 hover:text-slate-900'
                  }`}
                >
                  Organization
                </button>
              </div>

              {error && (
                <div className="mb-4 flex items-center gap-2 p-3 rounded-[4px] border border-red-200 bg-red-50 text-xs text-red-600">
                  <AlertCircle size={15} className="shrink-0 text-red-500" />
                  <span>{error}</span>
                </div>
              )}

              {hasPersonalEmailConflict && (
                <div className="mb-4 flex items-start gap-2 p-3 rounded-[4px] border border-amber-300 bg-amber-50 text-xs text-amber-800">
                  <AlertCircle size={15} className="shrink-0 mt-0.5 text-amber-600" />
                  <div>
                    <p className="font-semibold">Corporate email required</p>
                    <p className="mt-0.5 text-slate-600">
                      Organization accounts require a corporate domain email address.
                    </p>
                  </div>
                </div>
              )}

              {success && (
                <div className="mb-4 flex items-center gap-2 p-3 rounded-[4px] border border-emerald-200 bg-emerald-50 text-xs text-emerald-700">
                  <CheckCircle2 size={15} className="shrink-0 text-emerald-600" />
                  <span>{success}</span>
                </div>
              )}

              <form onSubmit={handleRegister} className="w-full space-y-3">
                {/* Full Name field */}
                <div>
                  <div className="relative flex items-center">
                    <User
                      size={17}
                      className="absolute left-3.5 text-[#475569] pointer-events-none"
                    />
                    <input
                      type="text"
                      placeholder="Full name"
                      value={name}
                      onChange={(e) => setName(e.target.value)}
                      disabled={loading}
                      required
                      className="w-full h-[42px] pl-10 pr-3.5 rounded-[4px] bg-white border border-slate-300 text-slate-900 text-[14px] placeholder:text-slate-400 focus:outline-none focus:border-[#1B779A] focus:ring-1 focus:ring-[#1B779A] transition"
                    />
                  </div>
                </div>

                {/* Organization Name field (if Organization account) */}
                {isOrg && (
                  <div>
                    <div className="relative flex items-center">
                      <Building2
                        size={17}
                        className="absolute left-3.5 text-[#475569] pointer-events-none"
                      />
                      <input
                        type="text"
                        placeholder="Company / Organization name"
                        value={organizationName}
                        onChange={(e) => setOrganizationName(e.target.value)}
                        disabled={loading}
                        required={isOrg}
                        className="w-full h-[42px] pl-10 pr-3.5 rounded-[4px] bg-white border border-slate-300 text-slate-900 text-[14px] placeholder:text-slate-400 focus:outline-none focus:border-[#1B779A] focus:ring-1 focus:ring-[#1B779A] transition"
                      />
                    </div>
                  </div>
                )}

                {/* Email field */}
                <div>
                  <div className="relative flex items-center">
                    <Mail
                      size={17}
                      className="absolute left-3.5 text-[#475569] pointer-events-none"
                    />
                    <input
                      type="email"
                      placeholder={isOrg ? 'Work email (you@company.com)' : 'Email address'}
                      value={email}
                      onChange={(e) => setEmail(e.target.value)}
                      disabled={loading}
                      required
                      className={`w-full h-[42px] pl-10 pr-3.5 rounded-[4px] bg-white border text-slate-900 text-[14px] placeholder:text-slate-400 focus:outline-none transition ${
                        hasPersonalEmailConflict
                          ? 'border-amber-400 focus:border-amber-500 focus:ring-1 focus:ring-amber-500'
                          : 'border-slate-300 focus:border-[#1B779A] focus:ring-1 focus:ring-[#1B779A]'
                      }`}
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
                      placeholder="Password (min 8 characters)"
                      value={password}
                      onChange={(e) => setPassword(e.target.value)}
                      disabled={loading}
                      required
                      className="w-full h-[42px] pl-10 pr-10 rounded-[4px] bg-white border border-slate-300 text-slate-900 text-[14px] placeholder:text-slate-400 focus:outline-none focus:border-[#1B779A] focus:ring-1 focus:ring-[#1B779A] transition"
                    />
                    <button
                      type="button"
                      tabIndex={-1}
                      onClick={() => setShowPassword(!showPassword)}
                      className="absolute right-3 text-slate-400 hover:text-slate-600 transition"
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
                      placeholder="Confirm password"
                      value={confirmPassword}
                      onChange={(e) => setConfirmPassword(e.target.value)}
                      disabled={loading}
                      required
                      className="w-full h-[42px] pl-10 pr-10 rounded-[4px] bg-white border border-slate-300 text-slate-900 text-[14px] placeholder:text-slate-400 focus:outline-none focus:border-[#1B779A] focus:ring-1 focus:ring-[#1B779A] transition"
                    />
                    <button
                      type="button"
                      tabIndex={-1}
                      onClick={() => setShowConfirmPassword(!showConfirmPassword)}
                      className="absolute right-3 text-slate-400 hover:text-slate-600 transition"
                    >
                      {showConfirmPassword ? <EyeOff size={16} /> : <Eye size={16} />}
                    </button>
                  </div>
                </div>

                {/* Submit Action Button */}
                <button
                  type="submit"
                  disabled={!isFormValid || loading}
                  className={`w-full h-[40px] mt-2 rounded-[4px] text-[14px] font-semibold transition flex items-center justify-center gap-2 ${
                    isFormValid && !loading
                      ? 'bg-[#000110] hover:bg-[#081C42] text-white shadow-sm cursor-pointer'
                      : 'bg-[#DDE2E5] text-[#8E98A9] cursor-not-allowed'
                  }`}
                >
                  {loading && <Loader2 size={15} className="animate-spin text-white" />}
                  <span>
                    {loading
                      ? 'Creating account…'
                      : isOrg
                      ? 'Create Organization Account'
                      : 'Create Individual Account'}
                  </span>
                </button>
              </form>

              {/* MinIO style "Other Registration Methods" Dropdown */}
              {!isOrg && (
                <div className="mt-4">
                  <button
                    type="button"
                    onClick={() => setShowOtherMethods(!showOtherMethods)}
                    className="w-full h-[42px] px-3.5 rounded-[4px] border border-slate-300 bg-white hover:bg-slate-50 flex items-center justify-between text-[13px] font-medium text-slate-700 shadow-sm transition"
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
                    <div className="mt-2.5 p-3.5 rounded-[4px] border border-slate-200 bg-white shadow-sm transition">
                      <OAuthButtons />
                    </div>
                  )}
                </div>
              )}

              <p className="mt-4 text-[13px] text-center text-slate-600">
                Already have an account?{' '}
                <Link href="/login" className="text-blue-600 hover:underline font-semibold transition">
                  Sign in
                </Link>
              </p>
            </div>

            {/* Bottom Footer (MinIO links format) */}
            <div className="mt-8 mb-4 pt-5 border-t border-slate-200 w-full flex items-center justify-center gap-2.5 text-[13px] text-[#2563EB] font-medium select-none">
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
