"use client";

import React, { useEffect, useState } from "react";
import { Sidebar } from "./sidebar";
import { Header } from "./header";
import { Footer } from "./footer";
import { PersonalRail } from "./personal-rail";
import { PersonalTopBar } from "./personal-topbar";
import { CommandPalette } from "../navigation/command-palette";
import { AddContentModal } from "../cards/add-content-modal";
import { SettingsModal } from "./settings-modal";
import { OnboardingTour } from "./onboarding-tour";
import { getStoredUser } from "@/lib/auth";
import { useIsMobile } from "@/hooks/use-is-mobile";
import { MobileBottomNav } from "../mobile/mobile-bottom-nav";
import { InstallPrompt } from "../pwa/install-prompt";
import { SplashScreen } from "../pwa/splash-screen";
import { VerifyEmailBanner } from "./verify-email-banner";
import { useAuth } from "@/contexts/auth-context";
import { FloatingVoiceButton } from "../voice/floating-voice-button";

export interface DashboardLayoutProps {
  title: string;
  children: React.ReactNode;
}

export const DashboardLayout: React.FC<DashboardLayoutProps> = ({ title, children }) => {
  // Personal is the default, always — the org shell renders only once we
  // POSITIVELY confirm account_type === "organization". The previous version
  // of this check (`isPersonal === false`, where the fallback was merely
  // "not confirmed personal") flipped to the org shell for personal accounts
  // whenever getStoredUser() was momentarily empty (a cleared/fresh
  // localStorage with an otherwise-valid session, e.g. a fresh PWA install
  // or a cleared cache) — showing the enterprise dashboard to a personal
  // account instead of just staying personal until proven otherwise.
  // Switching to or creating an organization both redirect via
  // window.location.assign (create-org-modal.tsx, org-switcher.tsx), which
  // remounts this component fresh, so a plain mount-effect read is enough —
  // no need to react to account_type changing without a reload.
  const [isOrgAccount, setIsOrgAccount] = useState(false);
  const [railVisible, setRailVisible] = useState(true);
  const isMobile = useIsMobile();
  const { loading: authLoading } = useAuth();

  useEffect(() => {
    // Mirrors the same read Sidebar does — see its comment on why this is a
    // mount-effect rather than a render-time read (React #6 hydration).
    React.startTransition(() => {
      setIsOrgAccount(getStoredUser()?.account_type === "organization");
    });
  }, []);

  const showOrgShell = isOrgAccount;

  // Personal + mobile gets the bottom-nav shell instead of the rail — six
  // rail destinations don't fit a mobile pill, so MobileBottomNav
  // redistributes them (see its own header comment for the split).
  const useMobileShell = !showOrgShell && isMobile;

  return (
    <div className="flex h-[100dvh] w-screen overflow-hidden bg-background dark:bg-space text-slate-800 dark:text-white font-sans">
      {/* Cold-launch boot screen — stands in for iOS's missing native splash
          support, gated on real auth resolution rather than a timer. */}
      <SplashScreen ready={!authLoading} />

      {/* Global ⌘K / Ctrl+K search palette stub */}
      <CommandPalette />

      {/* Post-registration feature tour — both editions, content differs by
          account_type. Gates itself on user.onboarding_completed, so this is
          safe to always mount. */}
      <OnboardingTour />

      {/* Personal-edition Add Content modal — mirrors the rail/topbar swap:
          org accounts don't get it, they use Capture as a full page. */}
      {!showOrgShell && <AddContentModal />}
      {!showOrgShell && <SettingsModal />}
      {!showOrgShell && <InstallPrompt />}

      {/* 1. Collapsible sidebar — personal accounts get the slim Recall-style
          rail instead of the grouped org sidebar (see docs/roadmap/ENHANCING_PERSONAL_EXPERIENCE.md),
          and mobile gets a bottom nav instead of the rail entirely. */}
      {showOrgShell ? (
        <Sidebar />
      ) : !useMobileShell ? (
        <PersonalRail visible={railVisible} />
      ) : null}

      {/* 2. Main Content panel */}
      <div className="flex-1 flex flex-col overflow-hidden">
        <VerifyEmailBanner />
        {showOrgShell ? (
          <Header title={title} />
        ) : (
          <PersonalTopBar
            railVisible={railVisible}
            onToggleRail={() => setRailVisible((v) => !v)}
            hideRailToggle={useMobileShell}
          />
        )}

        {/* Dynamic page content wrapper — extra bottom padding on the mobile
            shell so content never sits behind the floating nav. */}
        <main
          className={`flex-1 overflow-y-auto custom-scrollbar app-backdrop ${
            !showOrgShell ? "p-4 md:p-8 bg-paper-0 dark:bg-ink-1000" : "p-4 md:p-8"
          } ${useMobileShell ? "pb-28" : ""}`}
        >
          {children}
        </main>

        {/* Footer info links — the personal shell keeps the canvas clean, no footer */}
        {showOrgShell && <Footer />}
      </div>

      {useMobileShell && <MobileBottomNav />}

      {/* Floating Voice-first interaction orb */}
      <FloatingVoiceButton />
    </div>
  );
};
export default DashboardLayout;
