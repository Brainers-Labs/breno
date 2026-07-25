'use client';

import React, { useState, useRef, useEffect } from "react";
import { Database, Network, Server, User, LogOut, Settings, ChevronDown, Sun, Moon } from "lucide-react";
import { useAuth } from "@/contexts/auth-context";
import { useTheme } from "@/components/providers/theme-provider";
import { NotificationBell } from "./notification-bell";
import Link from "next/link";

export interface HeaderProps {
  title: string;
}

export const Header: React.FC<HeaderProps> = ({ title }) => {
  const { user, logout } = useAuth();
  const { theme, toggleTheme } = useTheme();
  const [menuOpen, setMenuOpen] = useState(false);
  const menuRef = useRef<HTMLDivElement>(null);

  useEffect(() => {
    const handleClickOutside = (e: MouseEvent) => {
      if (menuRef.current && !menuRef.current.contains(e.target as Node)) {
        setMenuOpen(false);
      }
    };
    document.addEventListener('mousedown', handleClickOutside);
    return () => document.removeEventListener('mousedown', handleClickOutside);
  }, []);

  return (
    <header className="h-20 bg-surface dark:bg-av-surface/90 dark:backdrop-blur-xl border-b border-neutral-border dark:border-white/[0.08] px-4 md:px-8 flex items-center justify-between select-none z-header">
      {/* 1. Breadcrumbs / Title */}
      <div className="flex items-center gap-2">
        <span className="text-xs font-semibold text-slate-400 dark:text-av-faint">Home</span>
        <span className="text-xs text-slate-300 dark:text-white/20">/</span>
        <span className="font-display text-xs font-bold text-primary dark:text-electric capitalize">{title}</span>
      </div>

      {/* 2. Platform Status Indicators & Controls */}
      <div className="flex items-center gap-6">
        <div className="hidden lg:flex items-center gap-4 text-xs font-semibold text-slate-600 dark:text-av-mist">
          <div className="flex items-center gap-2 px-3 py-1.5 rounded-sm bg-slate-50 dark:bg-white/[0.04] border border-slate-200 dark:border-white/[0.08]">
            <Server size={13} className="text-slate-400 dark:text-av-faint" />
            <span>API:</span>
            <span className="text-success dark:text-av-emerald uppercase">Online</span>
          </div>
          <div className="flex items-center gap-2 px-3 py-1.5 rounded-sm bg-slate-50 dark:bg-white/[0.04] border border-slate-200 dark:border-white/[0.08]">
            <Database size={13} className="text-slate-400 dark:text-av-faint" />
            <span>PG:</span>
            <span className="text-success dark:text-av-emerald uppercase">Online</span>
          </div>
          <div className="flex items-center gap-2 px-3 py-1.5 rounded-sm bg-slate-50 dark:bg-white/[0.04] border border-slate-200 dark:border-white/[0.08]">
            <Network size={13} className="text-slate-400 dark:text-av-faint" />
            <span>Graph:</span>
            <span className="text-success dark:text-av-emerald uppercase">Online</span>
          </div>
        </div>

        <NotificationBell />

        {/* Theme toggle */}
        <button
          onClick={toggleTheme}
          aria-label={theme === "dark" ? "Switch to light mode" : "Switch to dark mode"}
          className="h-9 w-9 flex items-center justify-center rounded-full bg-slate-100 dark:bg-white/[0.04] border border-slate-200 dark:border-white/[0.08] text-slate-500 dark:text-av-mist hover:bg-slate-200 dark:hover:bg-white/[0.08] transition-colors duration-150 cursor-pointer"
        >
          {theme === "dark" ? <Sun size={15} /> : <Moon size={15} />}
        </button>

        {/* User menu dropdown */}
        <div className="relative" ref={menuRef}>
          <button
            onClick={() => setMenuOpen(!menuOpen)}
            className="flex items-center gap-2 h-9 px-2 rounded-full bg-slate-100 dark:bg-white/[0.04] border border-slate-200 dark:border-white/[0.08] hover:bg-slate-200 dark:hover:bg-white/[0.08] transition-colors duration-150 cursor-pointer"
          >
            <div className="h-7 w-7 rounded-full bg-indigo-100 dark:bg-electric/15 flex items-center justify-center text-indigo-600 dark:text-electric">
              <User size={14} />
            </div>
            <span className="text-xs font-semibold text-slate-700 dark:text-white max-w-24 truncate hidden md:block">
              {user?.name || 'User'}
            </span>
            <ChevronDown size={12} className="text-slate-400 dark:text-av-faint hidden md:block" />
          </button>

          {menuOpen && (
            <div className="absolute right-0 top-12 w-48 bg-white dark:bg-av-surface-2 dark:backdrop-blur-xl border border-slate-200 dark:border-white/[0.08] rounded-xl shadow-lg dark:shadow-[0_4px_16px_rgba(0,0,0,0.35)] py-1.5 z-50">
              <div className="px-4 py-2 border-b border-slate-100 dark:border-white/[0.08]">
                <p className="text-xs font-semibold text-slate-800 dark:text-white truncate">{user?.name || 'User'}</p>
                <p className="text-[11px] text-slate-500 dark:text-av-faint truncate">{user?.email || ''}</p>
              </div>
              <Link
                href="/profile"
                onClick={() => setMenuOpen(false)}
                className="flex items-center gap-2 px-4 py-2 text-xs text-slate-600 dark:text-av-mist hover:bg-slate-50 dark:hover:bg-white/[0.06] transition"
              >
                <User size={14} />
                Profile
              </Link>
              <Link
                href="/admin/settings"
                onClick={() => setMenuOpen(false)}
                className="flex items-center gap-2 px-4 py-2 text-xs text-slate-600 dark:text-av-mist hover:bg-slate-50 dark:hover:bg-white/[0.06] transition"
              >
                <Settings size={14} />
                Settings
              </Link>
              <div className="border-t border-slate-100 dark:border-white/[0.08] mt-1 pt-1">
                <button
                  onClick={() => { setMenuOpen(false); logout(); }}
                  className="flex items-center gap-2 px-4 py-2 text-xs text-rose-600 dark:text-red-400 hover:bg-rose-50 dark:hover:bg-red-500/10 transition w-full"
                >
                  <LogOut size={14} />
                  Sign Out
                </button>
              </div>
            </div>
          )}
        </div>
      </div>
    </header>
  );
};
