"use client";

import Link from "next/link";
import { usePathname, useRouter, useSearchParams } from "next/navigation";
import { useRef, useState, useEffect } from "react";
import {
  Building2,
  ChevronLeft,
  ChevronRight,
  Filter,
  LogOut,
  Network,
  PanelLeft,
  PenSquare,
  Plus,
  Search,
  Sparkles,
} from "lucide-react";
import { useAuth } from "@/contexts/auth-context";
import { WorkspaceSwitcher } from "./workspace-switcher";

export interface PersonalTopBarProps {
  railVisible: boolean;
  onToggleRail: () => void;
}

export function PersonalTopBar({ railVisible, onToggleRail }: PersonalTopBarProps) {
  const router = useRouter();
  const pathname = usePathname();
  const searchParams = useSearchParams();
  const { user, logout } = useAuth();
  const [menuOpen, setMenuOpen] = useState(false);
  const menuRef = useRef<HTMLDivElement>(null);
  const searchRef = useRef<HTMLInputElement>(null);
  const onLibrary = pathname === "/library";
  const [query, setQuery] = useState(onLibrary ? searchParams.get("q") ?? "" : "");

  useEffect(() => {
    const onClick = (e: MouseEvent) => {
      if (menuRef.current && !menuRef.current.contains(e.target as Node)) setMenuOpen(false);
    };
    document.addEventListener("mousedown", onClick);
    return () => document.removeEventListener("mousedown", onClick);
  }, []);

  // Leaving the Library drops the query text rather than showing it stale on
  // a page it does nothing on.
  useEffect(() => {
    if (!onLibrary) setQuery("");
  }, [onLibrary]);

  useEffect(() => {
    const onShortcut = (e: KeyboardEvent) => {
      if ((e.metaKey || e.ctrlKey) && e.key === "/") {
        e.preventDefault();
        searchRef.current?.focus();
      }
    };
    window.addEventListener("keydown", onShortcut);
    return () => window.removeEventListener("keydown", onShortcut);
  }, []);

  const handleSearchChange = (value: string) => {
    setQuery(value);
    if (onLibrary) {
      const qs = value ? `?q=${encodeURIComponent(value)}` : "";
      router.replace(`/library${qs}`, { scroll: false });
    }
  };

  const handleSearchKeyDown = (e: React.KeyboardEvent<HTMLInputElement>) => {
    if (e.key === "Enter" && !onLibrary) {
      router.push(`/library${query ? `?q=${encodeURIComponent(query)}` : ""}`);
    }
  };

  return (
    <header className="h-16 bg-paper-0 dark:bg-ink-900 border-b border-ink-150 dark:border-ink-700 px-4 md:px-6 flex items-center gap-3 select-none z-header">
      <button
        onClick={onToggleRail}
        aria-label={railVisible ? "Hide panel" : "Show panel"}
        title={railVisible ? "Hide panel" : "Show panel"}
        className="h-8 w-8 flex items-center justify-center rounded-md text-ink-500 hover:bg-ink-075 dark:hover:bg-ink-700 transition"
      >
        <PanelLeft size={16} />
      </button>

      <div className="hidden sm:flex items-center gap-0.5">
        <button
          onClick={() => router.back()}
          aria-label="Back"
          className="h-8 w-8 flex items-center justify-center rounded-full text-ink-500 hover:bg-ink-075 dark:hover:bg-ink-700 transition"
        >
          <ChevronLeft size={15} />
        </button>
        <button
          onClick={() => router.forward()}
          aria-label="Forward"
          className="h-8 w-8 flex items-center justify-center rounded-full text-ink-500 hover:bg-ink-075 dark:hover:bg-ink-700 transition"
        >
          <ChevronRight size={15} />
        </button>
      </div>

      <WorkspaceSwitcher />

      <div className="flex items-center gap-2 h-9 px-3 rounded-lg bg-ink-075 dark:bg-ink-700/60 text-ink-500 text-sm min-w-0 w-48 md:w-72 focus-within:ring-1 focus-within:ring-ink-500 transition">
        <Search size={14} className="shrink-0" />
        <input
          ref={searchRef}
          type="text"
          value={query}
          onChange={(e) => handleSearchChange(e.target.value)}
          onKeyDown={handleSearchKeyDown}
          placeholder="Search your knowledge base"
          className="flex-1 min-w-0 bg-transparent outline-none placeholder:text-ink-500 text-ink-1000 dark:text-paper-0"
        />
        <kbd className="shrink-0 text-[10px] font-semibold px-1.5 py-0.5 rounded bg-paper-0 dark:bg-ink-900 border border-ink-150 dark:border-ink-700 text-ink-500">
          Ctrl+/
        </kbd>
      </div>

      <Link
        href="/assistant"
        className="hidden md:flex items-center gap-1.5 h-9 px-3 rounded-lg text-ink-700 dark:text-ink-150 text-sm font-semibold hover:bg-ink-075 dark:hover:bg-ink-700 transition"
      >
        <Sparkles size={14} className="text-violet" /> Ask Chat
      </Link>

      <div className="flex-1" />

      <button
        aria-label="Filter"
        title="Filter"
        className="h-8 w-8 hidden sm:flex items-center justify-center rounded-full text-ink-500 hover:bg-ink-075 dark:hover:bg-ink-700 transition"
      >
        <Filter size={15} />
      </button>
      <Link
        href="/graph"
        aria-label="Connections"
        title="Connections"
        className="h-8 w-8 hidden sm:flex items-center justify-center rounded-full text-ink-500 hover:bg-ink-075 dark:hover:bg-ink-700 transition"
      >
        <Network size={15} />
      </Link>
      <button
        onClick={() => window.dispatchEvent(new CustomEvent('open-add-content', { detail: { type: 'note' } }))}
        aria-label="Write a note"
        title="Write a note"
        className="h-8 w-8 hidden sm:flex items-center justify-center rounded-full text-ink-500 hover:bg-ink-075 dark:hover:bg-ink-700 transition"
      >
        <PenSquare size={15} />
      </button>

      <button
        onClick={() => window.dispatchEvent(new Event('open-create-org'))}
        aria-label="Create organization"
        title="Create organization"
        className="flex items-center gap-1.5 h-9 px-3 rounded-lg border border-ink-150 dark:border-ink-700 text-ink-700 dark:text-ink-150 text-sm font-semibold hover:border-ink-500 transition"
      >
        <Building2 size={15} />
        <span className="hidden lg:inline">Create organization</span>
      </button>

      <button
        onClick={() => window.dispatchEvent(new CustomEvent('open-add-content'))}
        className="flex items-center gap-1.5 h-9 px-4 rounded-lg bg-ink-1000 dark:bg-paper-0 text-paper-0 dark:text-ink-1000 text-sm font-bold hover:opacity-90 transition"
      >
        <Plus size={15} /> Add
        <kbd className="hidden lg:inline text-[10px] font-semibold px-1 py-0.5 rounded bg-paper-0/20 dark:bg-ink-1000/10">Ctrl+K</kbd>
      </button>

      <div className="relative" ref={menuRef}>
        <button
          onClick={() => setMenuOpen((v) => !v)}
          className="h-9 w-9 rounded-full bg-ink-075 dark:bg-ink-700 flex items-center justify-center text-xs font-bold text-ink-700 dark:text-ink-150"
        >
          {(user?.name || "U").slice(0, 1).toUpperCase()}
        </button>
        {menuOpen && (
          <div className="absolute right-0 top-11 w-48 bg-paper-0 dark:bg-ink-900 border border-ink-150 dark:border-ink-700 rounded-xl shadow-lg py-1.5 z-modal">
            <div className="px-4 py-2 border-b border-ink-075 dark:border-ink-700">
              <p className="text-xs font-semibold text-ink-1000 dark:text-paper-0 truncate">{user?.name || "You"}</p>
              <p className="text-[10px] text-ink-500 truncate">{user?.email || ""}</p>
            </div>
            <button
              onClick={() => { setMenuOpen(false); window.dispatchEvent(new Event('open-settings')); }}
              className="block w-full text-left px-4 py-2 text-xs text-ink-700 dark:text-ink-150 hover:bg-ink-075 dark:hover:bg-ink-700 transition"
            >
              Profile & Settings
            </button>
            <button
              onClick={() => { setMenuOpen(false); window.dispatchEvent(new Event('open-create-org')); }}
              className="flex items-center gap-2 w-full px-4 py-2 text-xs text-ink-700 dark:text-ink-150 hover:bg-ink-075 dark:hover:bg-ink-700 transition"
            >
              <Building2 size={13} /> Create organization
            </button>
            <button
              onClick={() => { setMenuOpen(false); logout(); }}
              className="flex items-center gap-2 w-full px-4 py-2 text-xs text-error hover:bg-ink-075 dark:hover:bg-ink-700 transition"
            >
              <LogOut size={13} /> Sign Out
            </button>
          </div>
        )}
      </div>
    </header>
  );
}
export default PersonalTopBar;
