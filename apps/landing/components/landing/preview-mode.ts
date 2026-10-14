'use client';

import { useEffect, useState } from 'react';

/**
 * The theme a copy of an app screen should draw in: the page's own, when it
 * declares one on <html data-theme>, and light otherwise. Shared by the app
 * screen previews so they all follow the page the same way.
 */
export function usePreviewMode(): 'light' | 'dark' {
  const [mode, setMode] = useState<'light' | 'dark'>('light');
  useEffect(() => {
    const root = document.documentElement;
    const sync = () => {
      const t = root.getAttribute('data-theme');
      if (t === 'dark' || t === 'light') setMode(t);
    };
    sync();
    const mo = new MutationObserver(sync);
    mo.observe(root, { attributes: true, attributeFilter: ['data-theme'] });
    return () => mo.disconnect();
  }, []);
  return mode;
}
