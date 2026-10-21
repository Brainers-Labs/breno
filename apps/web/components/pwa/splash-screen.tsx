'use client';

import { AnimatePresence, motion } from 'framer-motion';
import { useEffect, useState } from 'react';
import Image from 'next/image';

const MIN_VISIBLE_MS = 500; // avoids a jarring flash if auth resolves instantly from cache

let hasBootedSession = false;

/**
 * App-shell boot screen — shows ONLY on true cold launch (first boot in this
 * browser session) while auth state resolves. It does NOT appear on normal
 * page-to-page navigation through the app.
 */
export function SplashScreen({ ready }: { ready: boolean }) {
  // The first render must match the server's HTML, which always includes the splash. Reading
  // sessionStorage here made the server (false) and the browser (true, on every load after the
  // first) disagree, so React threw the server HTML away: a hydration error, and a flash of the
  // splash on each reload. `hasBootedSession` is module state: false on a fresh page load (so it
  // matches the server) and true on client-side navigations (so those never flash it).
  const [alreadyBooted, setAlreadyBooted] = useState(() => hasBootedSession);
  const [minTimeElapsed, setMinTimeElapsed] = useState(false);

  // A reload in a session that has already booted: sessionStorage knows, so drop the splash now.
  // Until this runs, `html[data-booted]` (set before first paint) keeps it from showing.
  useEffect(() => {
    let seen = false;
    try {
      seen = sessionStorage.getItem('breno_splash_seen') === '1';
    } catch {
      /* private mode: treat as a cold launch */
    }
    if (seen) {
      hasBootedSession = true;
      setAlreadyBooted(true);
    }
  }, []);

  useEffect(() => {
    if (alreadyBooted) return;
    const t = setTimeout(() => setMinTimeElapsed(true), MIN_VISIBLE_MS);
    return () => clearTimeout(t);
  }, [alreadyBooted]);

  const done = alreadyBooted || (ready && minTimeElapsed);

  useEffect(() => {
    if (done && !alreadyBooted) {
      hasBootedSession = true;
      try {
        sessionStorage.setItem('breno_splash_seen', '1');
      } catch {
        /* ignore */
      }
    }
  }, [done, alreadyBooted]);

  if (alreadyBooted) return null;

  return (
    <AnimatePresence>
      {!done && (
        <motion.div
          data-splash
          className="fixed inset-0 z-[200] flex flex-col items-center justify-center gap-8 bg-brand-deep"
          exit={{ opacity: 0, filter: 'blur(8px)' }}
          transition={{ duration: 0.6, ease: [0.22, 1, 0.36, 1] }}
          aria-hidden
        >
          <motion.div
            initial={{ scale: 0.85, opacity: 0, filter: 'brightness(0.5) blur(2px)' }}
            animate={{
              scale: [0.85, 1.08, 0.96, 1],
              opacity: 1,
              filter: 'brightness(1) blur(0px)',
            }}
            transition={{ duration: 1.4, ease: [0.25, 1, 0.5, 1] }}
            className="rounded-2xl overflow-hidden border border-brand-white/10 bg-brand-deep p-1.5 shadow-[0_0_40px_rgba(249,115,22,0.25)]"
          >
            <Image
              src="/favicon.png"
              alt="Breno"
              width={64}
              height={64}
              className="h-16 w-16 object-contain rounded-xl"
              priority
            />
          </motion.div>
          <div className="relative h-px w-40 overflow-hidden rounded-full bg-brand-white/10">
            <motion.div
              className="absolute inset-y-0 left-0 bg-gradient-intelligence"
              initial={{ width: '0%' }}
              animate={{ width: done ? '100%' : ['0%', '70%'] }}
              transition={{ duration: done ? 0.3 : 1.6, ease: [0.65, 0, 0.35, 1] }}
            />
          </div>
          <motion.p
            initial={{ opacity: 0 }}
            animate={{ opacity: 1 }}
            transition={{ delay: 0.3, duration: 0.6 }}
            className="text-xs font-medium uppercase tracking-[0.3em] text-brand-mist"
          >
            Breno
          </motion.p>
        </motion.div>
      )}
    </AnimatePresence>
  );
}
export default SplashScreen;
