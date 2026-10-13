'use client';

import React from 'react';
import { Moon, Sun } from 'lucide-react';
import { useTheme } from '@/components/providers/theme-provider';

/** Light/dark switch for the signed-out pages, pinned to the top-right corner. */
export function AuthThemeToggle() {
  const { theme, toggleTheme } = useTheme();
  const dark = theme === 'dark';
  return (
    <button
      type="button"
      onClick={toggleTheme}
      aria-label={dark ? 'Switch to light mode' : 'Switch to dark mode'}
      title={dark ? 'Light mode' : 'Dark mode'}
      className="absolute right-4 top-4 z-20 flex h-10 w-10 items-center justify-center rounded-full border border-hairline-strong bg-surface/80 text-primary backdrop-blur transition hover:bg-surface sm:right-6 sm:top-6"
    >
      {dark ? <Sun size={17} /> : <Moon size={17} />}
    </button>
  );
}
