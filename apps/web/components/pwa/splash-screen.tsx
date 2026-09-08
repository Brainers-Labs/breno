'use client';

import { AnimatePresence, motion } from 'framer-motion';
import { useEffect, useState } from 'react';
import Image from 'next/image';

const MIN_VISIBLE_MS = 500; // avoids a jarring flash if auth resolves instantly from cache

/**
 * App-shell boot screen — this is Preloader.tsx's exact visual language
 * (components/chrome/Preloader.tsx, used on the marketing site) adapted to
 * gate on real auth-state resolution instead of a fixed timeout, since this
 * is what stands in for iOS's native splash screen (Safari doesn't support
 * generating one from the web manifest the way Android/Chrome does).
 * Android gets its splash from manifest.ts automatically; this component is
 * what makes the launch feel equally native on iOS, and on a cold PWA
 * launch on either platform before auth/theme state is known.
 */
export function SplashScreen({ ready }: { ready: boolean }) {
  const [minTimeElapsed, setMinTimeElapsed] = useState(false);

  useEffect(() => {
    const t = setTimeout(() => setMinTimeElapsed(true), MIN_VISIBLE_MS);
    return () => clearTimeout(t);
  }, []);

  const done = ready && minTimeElapsed;

  return (
    <AnimatePresence>
      {!done && (
        <motion.div
          className="fixed inset-0 z-[200] flex flex-col items-center justify-center gap-8 bg-space"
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
            className="rounded-2xl overflow-hidden border border-white/10 bg-[#0A0A0F] p-1.5 shadow-[0_0_40px_rgba(61,123,255,0.25)]"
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
          <div className="relative h-px w-40 overflow-hidden rounded-full bg-white/10">
            <motion.div
              className="absolute inset-y-0 left-0 bg-gradient-to-r from-accent to-violet"
              initial={{ width: '0%' }}
              animate={{ width: done ? '100%' : ['0%', '70%'] }}
              transition={{ duration: done ? 0.3 : 1.6, ease: [0.65, 0, 0.35, 1] }}
            />
          </div>
          <motion.p
            initial={{ opacity: 0 }}
            animate={{ opacity: 1 }}
            transition={{ delay: 0.3, duration: 0.6 }}
            className="text-xs font-medium uppercase tracking-[0.3em] text-text-muted"
          >
            Breno
          </motion.p>
        </motion.div>
      )}
    </AnimatePresence>
  );
}
export default SplashScreen;
