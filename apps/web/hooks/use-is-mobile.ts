'use client';

import { useEffect, useState } from 'react';

const MOBILE_QUERY = '(max-width: 767px)'; // below Tailwind's md breakpoint

// SSR-safe: defaults to desktop (false) on the server and first client
// render, then corrects on mount — same hydration-safety shape
// DashboardLayout already uses for its own isPersonal tri-state, so the
// mobile shell never flashes before the real value is known.
export function useIsMobile(): boolean {
  const [isMobile, setIsMobile] = useState(false);

  useEffect(() => {
    const mql = window.matchMedia(MOBILE_QUERY);
    setIsMobile(mql.matches);
    const onChange = (e: MediaQueryListEvent) => setIsMobile(e.matches);
    mql.addEventListener('change', onChange);
    return () => mql.removeEventListener('change', onChange);
  }, []);

  return isMobile;
}
