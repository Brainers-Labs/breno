import React from 'react';
import Link from 'next/link';
import { Logo } from '@/components/brand/Logo';
import { AuthThemeToggle } from './auth-theme-toggle';

/**
 * Shell for sign-in and sign-up: the page's own aurora gradient, with the form
 * on the right. Everything is static (no motion). The left-hand side carries the tagline.
 * The background is decorative and pointer-transparent; the card is the only
 * interactive surface.
 */
export function AuthShell({
  children,
  badge,
}: {
  children: React.ReactNode;
  /** Small label above the form, e.g. "Secure access". */
  badge?: string;
}) {
  return (
    <div className="auth-bg relative flex min-h-screen w-full overflow-x-hidden text-primary">
      <div className="auth-bg__blob auth-bg__blob--warm" aria-hidden="true" />
      <div className="auth-bg__blob auth-bg__blob--violet" aria-hidden="true" />
      <div className="auth-bg__blob auth-bg__blob--warm2" aria-hidden="true" />
      <div className="auth-bg__grid" aria-hidden="true" />
      <AuthThemeToggle />

      <div className="relative z-10 flex w-full flex-col justify-center px-4 py-8 sm:px-8 lg:flex-row-reverse lg:items-center lg:justify-between lg:px-[5vw]">
        <main className="auth-card shell-panel shell-panel--aurora-top w-full max-w-[460px] self-center p-6 sm:p-8 lg:self-auto">
          <a
            href={process.env.NEXT_PUBLIC_SITE_URL || 'https://breno.ng'}
            aria-label="Breno home"
            className="inline-flex"
          >
            <Logo final size={36} wordmarkClassName="text-[1.6rem]" />
          </a>
          {children}
          <nav
            aria-label="Legal"
            className="mt-7 flex items-center gap-4 text-xs text-muted"
          >
            <Link href="/privacy" className="hover:text-primary">
              Privacy
            </Link>
            <Link href="/terms" className="hover:text-primary">
              Terms
            </Link>
            <Link href="/cookies" className="hover:text-primary">
              Cookies
            </Link>
          </nav>
        </main>

        <aside className="auth-tagline hidden lg:flex lg:flex-1 lg:flex-col lg:items-start lg:self-center lg:pr-10 lg:text-left" aria-hidden="true">
          <p className="auth-tagline__title font-display font-semibold tracking-[-0.04em]">
            Intelligence that stays with you.
          </p>
          <p className="mt-5 max-w-[36ch] text-[1.05rem] leading-relaxed text-secondary">
            Capture, preserve and carry what your organization knows, with its sources, across every tool.
          </p>
        </aside>
      </div>
    </div>
  );
}
