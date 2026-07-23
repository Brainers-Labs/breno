'use client';

import { useEffect, useState } from 'react';
import { IntroCarousel } from './intro-carousel';

export const INTRO_SEEN_KEY = 'arvix-intro-seen';

// Device-level, not account-level: a fresh install or a second device should
// see the pitch again regardless of the account's own history, which is why
// this is a localStorage flag here rather than a user field on the backend.
export function IntroGate({ children }: { children: React.ReactNode }) {
  const [show, setShow] = useState(false);

  useEffect(() => {
    setShow(!localStorage.getItem(INTRO_SEEN_KEY));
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
