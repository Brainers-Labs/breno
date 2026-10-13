"use client";

import React, { Suspense, useEffect, useState } from "react";
import { useRouter } from "next/navigation";
import { Menu } from "lucide-react";
import { Sidebar } from "@/components/shell/sidebar";
import { CommandPalette } from "../navigation/command-palette";
import { AddContentModal } from "../cards/add-content-modal";
import { InstallPrompt } from "../pwa/install-prompt";
import { SplashScreen } from "../pwa/splash-screen";
import { VerifyEmailBanner } from "./verify-email-banner";
import { useAuth } from "@/contexts/auth-context";

export interface DashboardLayoutProps {
  title: string;
  children: React.ReactNode;
  /**
   * Rebuilt screens lay out their own centered column (PageContainer);
   * older screens get a padded column from the shell.
   */
  bare?: boolean;
}

// The app shell: fixed left sidebar + a scrolling main column. One product
// (ADR-009): every workspace gets the same shell; admin-only surfaces are
// gated by the API, not by the shell.
export const DashboardLayout: React.FC<DashboardLayoutProps> = ({ title, children, bare }) => {
  const [mobileOpen, setMobileOpen] = useState(false);
  const { loading: authLoading } = useAuth();
  const router = useRouter();

  useEffect(() => {
    if (title) document.title = `${title} · Breno`;
  }, [title]);

  // Older surfaces still dispatch "open-settings"; settings are a page now.
  useEffect(() => {
    const go = () => router.push("/settings");
    window.addEventListener("open-settings", go);
    return () => window.removeEventListener("open-settings", go);
  }, [router]);

  return (
    <div className="app-backdrop flex h-[100dvh] w-full overflow-hidden font-sans text-primary">
      <SplashScreen ready={!authLoading} />
      <CommandPalette />
      <AddContentModal />
      <InstallPrompt />

      <Suspense fallback={<div className="hidden w-[264px] shrink-0 md:block" />}>
        <Sidebar mobileOpen={mobileOpen} onMobileClose={() => setMobileOpen(false)} />
      </Suspense>

      <div className="flex min-w-0 flex-1 flex-col overflow-hidden">
        <div className="flex h-12 shrink-0 items-center gap-2 border-b border-hairline bg-surface/80 px-3 backdrop-blur md:hidden">
          <button
            type="button"
            onClick={() => setMobileOpen(true)}
            aria-label="Open navigation"
            className="flex h-9 w-9 items-center justify-center rounded-lg text-primary hover:bg-surface-subtle"
          >
            <Menu size={18} />
          </button>
          <span className="text-sm font-semibold text-primary">{title}</span>
        </div>
        <VerifyEmailBanner />
        <main className="relative flex-1 overflow-y-auto custom-scrollbar" id="main">
          <div className="app-grid" aria-hidden="true" />
          <div className="relative flex min-h-full flex-col">
            {bare ? children : <div className="mx-auto w-full max-w-[1080px] px-5 pb-16 pt-8 md:px-8">{children}</div>}
          </div>
        </main>
      </div>
    </div>
  );
};
export default DashboardLayout;
