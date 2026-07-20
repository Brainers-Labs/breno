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
import { getStoredUser } from "@/lib/auth";

export interface DashboardLayoutProps {
  title: string;
  children: React.ReactNode;
}

export const DashboardLayout: React.FC<DashboardLayoutProps> = ({ title, children }) => {
  const [isPersonal, setIsPersonal] = useState(false);
  const [railVisible, setRailVisible] = useState(true);

  useEffect(() => {
    // Mirrors the same read Sidebar does — see its comment on why this is a
    // mount-effect rather than a render-time read (React #6 hydration).
    React.startTransition(() => {
      setIsPersonal(getStoredUser()?.account_type === "personal");
    });
  }, []);

  return (
    <div className="flex h-screen w-screen overflow-hidden bg-background dark:bg-space text-slate-800 dark:text-slate-200 font-sans">
      {/* Global ⌘K / Ctrl+K search palette stub */}
      <CommandPalette />

      {/* Personal-edition Add Content modal — mirrors the rail/topbar swap:
          org accounts don't get it, they use Capture as a full page. */}
      {isPersonal && <AddContentModal />}
      {isPersonal && <SettingsModal />}
      {isPersonal && <CreateOrgModal />}

      {/* 1. Collapsible sidebar — personal accounts get the slim Recall-style
          rail instead of the grouped org sidebar (see docs/roadmap/ENHANCING_PERSONAL_EXPERIENCE.md). */}
      {isPersonal ? (
        <PersonalRail visible={railVisible} />
      ) : (
        <Sidebar />
      )}

      {/* 2. Main Content panel */}
      <div className="flex-1 flex flex-col overflow-hidden">
        {isPersonal ? (
          <PersonalTopBar railVisible={railVisible} onToggleRail={() => setRailVisible((v) => !v)} />
        ) : (
          <Header title={title} />
        )}

        {/* Dynamic page content wrapper */}
        <main className={`flex-1 overflow-y-auto custom-scrollbar app-backdrop ${isPersonal ? "p-4 md:p-8 bg-paper-0 dark:bg-ink-1000" : "p-4 md:p-8"}`}>
          {children}
        </main>

        {/* Footer info links — the personal shell keeps the canvas clean, no footer */}
        {!isPersonal && <Footer />}
      </div>
    </div>
  );
};
export default DashboardLayout;
