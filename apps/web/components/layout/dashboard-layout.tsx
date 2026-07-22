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
import { CreateOrgModal } from "./create-org-modal";
import { OnboardingTour } from "./onboarding-tour";
import { getStoredUser } from "@/lib/auth";

export interface DashboardLayoutProps {
  title: string;
  children: React.ReactNode;
}

export const DashboardLayout: React.FC<DashboardLayoutProps> = ({ title, children }) => {
  // Tri-state, not boolean: `null` means "edition not confirmed yet". The org
  // shell (Sidebar/Header/Footer) must only render once we positively know
  // the account isn't personal — defaulting this to `false` used to render
  // the org dashboard chrome for a frame on every personal-account login and
  // refresh, before this effect flipped it. Treating `null` as personal (not
  // org) means the org shell can only ever appear for a confirmed org account.
  const [isPersonal, setIsPersonal] = useState<boolean | null>(null);
  const [railVisible, setRailVisible] = useState(true);

  useEffect(() => {
    // Mirrors the same read Sidebar does — see its comment on why this is a
    // mount-effect rather than a render-time read (React #6 hydration).
    React.startTransition(() => {
      setIsPersonal(getStoredUser()?.account_type === "personal");
    });
  }, []);

  const showOrgShell = isPersonal === false;

  return (
    <div className="flex h-screen w-screen overflow-hidden bg-background dark:bg-space text-slate-800 dark:text-slate-200 font-sans">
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
      {!showOrgShell && <CreateOrgModal />}

      {/* 1. Collapsible sidebar — personal accounts get the slim Recall-style
          rail instead of the grouped org sidebar (see docs/roadmap/ENHANCING_PERSONAL_EXPERIENCE.md). */}
      {showOrgShell ? (
        <Sidebar />
      ) : (
        <PersonalRail visible={railVisible} />
      )}

      {/* 2. Main Content panel */}
      <div className="flex-1 flex flex-col overflow-hidden">
        {showOrgShell ? (
          <Header title={title} />
        ) : (
          <PersonalTopBar railVisible={railVisible} onToggleRail={() => setRailVisible((v) => !v)} />
        )}

        {/* Dynamic page content wrapper */}
        <main className={`flex-1 overflow-y-auto custom-scrollbar app-backdrop ${!showOrgShell ? "p-4 md:p-8 bg-paper-0 dark:bg-ink-1000" : "p-4 md:p-8"}`}>
          {children}
        </main>

        {/* Footer info links — the personal shell keeps the canvas clean, no footer */}
        {showOrgShell && <Footer />}
      </div>
    </div>
  );
};
export default DashboardLayout;
