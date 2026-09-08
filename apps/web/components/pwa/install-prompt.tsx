'use client';

import { useEffect, useState } from 'react';
import { Download, Share, X } from 'lucide-react';
import { isStandalone } from '@/hooks/use-is-standalone';
import { useIsMobile } from '@/hooks/use-is-mobile';

const DISMISS_KEY = 'breno-install-dismissed';

// Real platform difference, not an oversight: Android/Chrome fires
// beforeinstallprompt and lets us trigger the native install dialog
// directly. iOS Safari has no such API at all — "Add to Home Screen" only
// exists behind the Share sheet, so the best we can do is show the user
// exactly where to find it.
function isIOS(): boolean {
  if (typeof navigator === 'undefined') return false;
  return /iphone|ipad|ipod/i.test(navigator.userAgent);
}

interface BeforeInstallPromptEvent extends Event {
  prompt: () => Promise<void>;
  userChoice: Promise<{ outcome: 'accepted' | 'dismissed' }>;
}

export function InstallPrompt() {
  const isMobile = useIsMobile();
  const [deferred, setDeferred] = useState<BeforeInstallPromptEvent | null>(null);
  const [showIOSHint, setShowIOSHint] = useState(false);
  const [dismissed, setDismissed] = useState(true); // default hidden until checked, avoids a flash

  useEffect(() => {
    // Installing is a mobile pitch — "full-screen, near-native" means
    // nothing on a desktop browser that's already full-screen-capable.
    if (!isMobile || isStandalone() || localStorage.getItem(DISMISS_KEY)) return;
    setDismissed(false);

    if (isIOS()) {
      setShowIOSHint(true);
      return;
    }
    const onPrompt = (e: Event) => {
      e.preventDefault();
      setDeferred(e as BeforeInstallPromptEvent);
    };
    window.addEventListener('beforeinstallprompt', onPrompt);
    return () => window.removeEventListener('beforeinstallprompt', onPrompt);
  }, [isMobile]);

  const dismiss = () => {
    localStorage.setItem(DISMISS_KEY, '1');
    setDismissed(true);
  };

  const install = async () => {
    if (!deferred) return;
    await deferred.prompt();
    const { outcome } = await deferred.userChoice;
    if (outcome === 'accepted') dismiss();
    else dismiss(); // either way, don't ask again this session's install path
  };

  if (dismissed || (!deferred && !showIOSHint)) return null;

  return (
    <div className="fixed top-3 left-3 right-3 z-modal mx-auto max-w-md flex items-center gap-3 px-4 py-3 rounded-2xl bg-ink-1000 dark:bg-paper-0 text-paper-0 dark:text-ink-1000 shadow-xl">
      <span className="h-9 w-9 shrink-0 flex items-center justify-center rounded-xl bg-paper-0/10 dark:bg-ink-1000/10">
        {showIOSHint ? <Share size={16} /> : <Download size={16} />}
      </span>
      <div className="min-w-0 flex-1 text-xs leading-snug">
        {showIOSHint ? (
          <>Tap <b>Share</b>, then <b>Add to Home Screen</b> for the full-screen Breno experience.</>
        ) : (
          <>Install Breno for a faster, full-screen experience.</>
        )}
      </div>
      {!showIOSHint && (
        <button
          onClick={install}
          className="shrink-0 px-3 py-1.5 rounded-lg bg-paper-0 dark:bg-ink-1000 text-ink-1000 dark:text-paper-0 text-xs font-bold"
        >
          Install
        </button>
      )}
      <button onClick={dismiss} aria-label="Dismiss" className="shrink-0 opacity-70 hover:opacity-100 transition">
        <X size={14} />
      </button>
    </div>
  );
}
export default InstallPrompt;
