'use client';

import { useEffect, useState } from 'react';
import { IntroCarousel } from './intro-carousel';
import { isStandalone } from '@/hooks/use-is-standalone';

export const INTRO_SEEN_KEY = 'breno-intro-seen';

// Device-level, not account-level: a fresh install or a second device should
// see the pitch again regardless of the account's own history, which is why
// this is a localStorage flag here rather than a user field on the backend.
//
// PWA-only, not "any small screen": this carousel exists to onboard someone
// who just installed the app to their home screen, the same job a native
// app's first-launch tour does. A desktop or mobile-browser-tab visitor
// hitting /login directly isn't in that flow — showing it there was
// swallowing the login page behind an unwanted slideshow.
export function IntroGate({ children }: { children: React.ReactNode }) {
  const [show, setShow] = useState(false);

  useEffect(() => {
    setShow(isStandalone() && !localStorage.getItem(INTRO_SEEN_KEY));
  }, []);

  const finish = () => {
    localStorage.setItem(INTRO_SEEN_KEY, '1');
    setShow(false);
  };

  // children (the login/register form) always render underneath — same
  // "content underneath is always rendered" shape as Preloader/SplashScreen,
  // so there's never a blank flash while localStorage is checked, just the
  // carousel lifting off it once JS determines it should show.
  return (
    <>
      {show && <IntroCarousel onDone={finish} />}
      {children}
    </>
  );
}
export default IntroGate;
