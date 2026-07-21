"use client";

import React, { useEffect, useState } from "react";
import { Search, Sparkles, Network, FileText, Keyboard, Command, LayoutGrid, Download, Video, Bot } from "lucide-react";
import Link from "next/link";
import { getStoredUser } from "@/lib/auth";

export const CommandPalette: React.FC = () => {
  const [isOpen, setIsOpen] = useState(false);
  const [query, setQuery] = useState("");
  const [isPersonal, setIsPersonal] = useState(false);

  useEffect(() => {
    React.startTransition(() => {
      setIsPersonal(getStoredUser()?.account_type === "personal");
    });
  }, []);

  useEffect(() => {
    // Personal accounts bind Ctrl+K to the Add Content modal instead (see
    // add-content-modal.tsx) — the generic go-to-page palette isn't useful
    // when the whole nav is three items.
    if (isPersonal) return;
    const handleKeyDown = (e: KeyboardEvent) => {
      if ((e.metaKey || e.ctrlKey) && e.key.toLowerCase() === "k") {
        e.preventDefault();
        setIsOpen((prev) => !prev);
      }
      if (e.key === "Escape") {
        setIsOpen(false);
      }
    };
    window.addEventListener("keydown", handleKeyDown);
    return () => window.removeEventListener("keydown", handleKeyDown);
  }, [isPersonal]);

  if (!isOpen) return null;

  const suggestions = isPersonal
    ? [
        { label: "Go to Library", href: "/library", icon: LayoutGrid },
        { label: "Add content", href: "/capture", icon: FileText },
        { label: "Meetings", href: "/meetings", icon: Video },
        { label: "Agents", href: "/agents", icon: Bot },
        { label: "Explore Knowledge Map", href: "/graph", icon: Network },
        { label: "Ask AI Assistant", href: "/assistant", icon: Sparkles },
        { label: "Portability", href: "/knowledge", icon: Download },
      ]
    : [
        { label: "Go to Dashboard", href: "/dashboard", icon: Command },
        { label: "Explore Knowledge Map", href: "/graph", icon: Network },
        { label: "Memory", href: "/memory", icon: Network },
        { label: "Agents", href: "/agents", icon: Network },
        { label: "Workflows & Approvals", href: "/workflows", icon: Network },
        { label: "Trust & Contested Facts", href: "/trust", icon: Network },
        { label: "Governance", href: "/governance", icon: Network },
        { label: "Connectors", href: "/admin/connectors", icon: Network },
        { label: "AI Providers", href: "/admin/providers", icon: Network },
        { label: "Search Documents", href: "/documents", icon: FileText },
        { label: "Ask AI Assistant", href: "/assistant", icon: Sparkles },
      ];

  const filtered = suggestions.filter((item) =>
    item.label.toLowerCase().includes(query.toLowerCase())
  );

  return (
    <div className="fixed inset-0 bg-slate-900/40 backdrop-blur-sm z-modal flex items-start justify-center pt-24 select-none">
      {/* Modal Box */}
      <div className="bg-surface border border-neutral-border w-full max-w-lg rounded-lg shadow-2xl overflow-hidden animate-fade-in">
        {/* Search input header */}
        <div className="flex items-center gap-3 px-4 border-b border-slate-100 h-14">
          <Search size={18} className="text-slate-400" />
          <input
            type="text"
            value={query}
            onChange={(e) => setQuery(e.target.value)}
            placeholder="Type a command or query search..."
            className="flex-1 text-sm bg-transparent border-none outline-none text-slate-800 placeholder-slate-400"
            autoFocus
          />
          <kbd className="text-[10px] bg-slate-100 border border-slate-200 px-1.5 py-0.5 rounded text-slate-400 font-semibold inline-flex items-center gap-0.5">
            ESC
          </kbd>
        </div>

        {/* Suggestion list */}
        <div className="p-2 max-h-72 overflow-y-auto">
          {filtered.length > 0 ? (
            filtered.map((item, idx) => {
              const Icon = item.icon;
              return (
                <Link
                  key={idx}
                  href={item.href}
                  onClick={() => setIsOpen(false)}
                  className="flex items-center justify-between px-3 py-2.5 rounded-btn hover:bg-slate-50 text-slate-700 hover:text-slate-900 transition-colors duration-150"
                >
                  <div className="flex items-center gap-3">
                    <Icon size={16} className="text-slate-400" />
                    <span className="text-xs font-semibold">{item.label}</span>
                  </div>
                  <kbd className="text-[10px] bg-slate-100 border border-slate-200 px-1 py-0.5 rounded text-slate-400">
                    Enter
                  </kbd>
                </Link>
              );
            })
          ) : (
            <div className="p-8 text-center text-xs text-slate-400">
              No commands matched "{query}"
            </div>
          )}
        </div>

        {/* Info footer */}
        <div className="border-t border-slate-100 px-4 py-3 bg-slate-50 flex items-center justify-between text-[10px] text-slate-400 font-medium">
          <div className="flex items-center gap-1.5">
            <Keyboard size={12} />
            <span>Use arrow keys to navigate</span>
          </div>
          <span>⌘K / Ctrl+K to toggle</span>
        </div>
      </div>
    </div>
  );
};
export default CommandPalette;
