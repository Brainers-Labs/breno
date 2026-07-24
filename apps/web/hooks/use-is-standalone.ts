'use client';

import { useEffect, useState } from 'react';

// True only when actually running as an installed PWA — not just a small
// viewport. iOS Safari has no display-mode media query support at all, so it
// falls back to the legacy navigator.standalone flag Apple ships instead.
export function isStandalone(): boolean {
  if (typeof window === 'undefined') return false;
  const nav = window.navigator as Navigator & { standalone?: boolean };
  return window.matchMedia?.('(display-mode: standalone)').matches || nav.standalone === true;
}

export function useIsStandalone(): boolean {
  const [standalone, setStandalone] = useState(false);

  useEffect(() => {
    setStandalone(isStandalone());
  }, []);

  return standalone;
}
