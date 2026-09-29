"use client";

import React, { useState } from "react";
import { PersonalRail } from "./personal-rail";
import { PersonalTopBar } from "./personal-topbar";
import { CommandPalette } from "../navigation/command-palette";
import { AddContentModal } from "../cards/add-content-modal";
import { SettingsModal } from "./settings-modal";
import { OnboardingTour } from "./onboarding-tour";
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

export const DashboardLayout: React.FC<DashboardLayoutProps> = ({ title: _title, children }) => {
  // One product (Master Documentation ADR-009): every workspace — solo, team
  // or organization — gets the same minimal shell. What differs is the
  // member's role (admin surfaces are revealed in the rail by role), never an
  // edition.
  const [railVisible, setRailVisible] = useState(true);
  const isMobile = useIsMobile();
  const { loading: authLoading } = useAuth();

  return (
    <div className="flex h-[100dvh] w-screen overflow-hidden bg-brand-ivory dark:bg-brand-deep text-brand-graphite dark:text-brand-ivory font-sans">
      {/* Cold-launch boot screen — stands in for iOS's missing native splash
          support, gated on real auth resolution rather than a timer. */}
      <SplashScreen ready={!authLoading} />

      {/* Global ⌘K / Ctrl+K search palette */}
      <CommandPalette />

      {/* Post-registration feature tour. Gates itself on
          user.onboarding_completed, so this is safe to always mount. */}
      <OnboardingTour />

      <AddContentModal />
      <SettingsModal />
      <InstallPrompt />

      {/* Slim rail on desktop; the bottom nav replaces it on mobile. */}
      {!isMobile && <PersonalRail visible={railVisible} />}

      <div className="flex-1 flex flex-col overflow-hidden">
        <VerifyEmailBanner />
        <PersonalTopBar
          railVisible={railVisible}
          onToggleRail={() => setRailVisible((v) => !v)}
          hideRailToggle={isMobile}
        />

        {/* Extra bottom padding on mobile so content never sits behind the
            floating nav. */}
        <main
          className={`flex-1 overflow-y-auto custom-scrollbar app-backdrop p-4 md:p-8 bg-brand-ivory dark:bg-brand-deep ${
            isMobile ? "pb-28" : ""
          }`}
        >
          {children}
        </main>
      </div>

      {isMobile && <MobileBottomNav />}

      {/* Floating Voice-first interaction orb */}
      <FloatingVoiceButton />
    </div>
  );
};
export default DashboardLayout;
