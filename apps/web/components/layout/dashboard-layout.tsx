import React from "react";
import { Sidebar } from "./sidebar";
import { Header } from "./header";
import { Footer } from "./footer";
import { CommandPalette } from "../navigation/command-palette";

export interface DashboardLayoutProps {
  title: string;
  children: React.ReactNode;
}

export const DashboardLayout: React.FC<DashboardLayoutProps> = ({ title, children }) => {
  return (
    <div className="flex h-screen w-screen overflow-hidden bg-background dark:bg-slate-950 text-slate-800 dark:text-slate-200 font-sans">
      {/* Global ⌘K / Ctrl+K search palette stub */}
      <CommandPalette />

      {/* 1. Collapsible sidebar */}
      <Sidebar />

      {/* 2. Main Content panel */}
      <div className="flex-1 flex flex-col overflow-hidden">
        {/* Top Header info bar */}
        <Header title={title} />

        {/* Dynamic page content wrapper */}
        <main className="flex-1 overflow-y-auto p-4 md:p-8 custom-scrollbar app-backdrop">
          {children}
        </main>

        {/* Footer info links */}
        <Footer />
      </div>
    </div>
  );
};
export default DashboardLayout;
