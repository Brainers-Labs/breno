"use client";

import React, { Suspense, useEffect, useState } from "react";
import { useRouter } from "next/navigation";
import { Menu } from "lucide-react";
import { Sidebar } from "@/components/shell/sidebar";
import { FloatingBottomNav } from "@/components/shell/floating-bottom-nav";
import { CommandPalette } from "../navigation/command-palette";
import { AddContentModal } from "../cards/add-content-modal";
import { InstallPrompt } from "../pwa/install-prompt";
import { SplashScreen } from "../pwa/splash-screen";
import { VerifyEmailBanner } from "./verify-email-banner";
import { useAuth } from "@/contexts/auth-context";
import { useIsStandalone } from "@/hooks/use-is-standalone";
import { cn } from "@/lib/utils";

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
  const isPWA = useIsStandalone();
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
        <div className={cn("flex h-12 shrink-0 items-center gap-2 border-b border-hairline bg-surface/80 px-3 backdrop-blur md:hidden", isPWA && "hidden")}>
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
          <div className={cn("relative flex min-h-full flex-col", isPWA && "pb-24 md:pb-0")}>
            {bare ? children : <div className={cn("mx-auto w-full max-w-[1080px] px-5 pt-8 md:px-8", isPWA ? "pb-28 md:pb-16" : "pb-16")}>{children}</div>}
          </div>
        </main>
      </div>

      <FloatingBottomNav onOpenSidebar={() => setMobileOpen(true)} />
    </div>
  );
};
export default DashboardLayout;
