"use client";

import React, { useEffect, useState } from "react";
import { Search, Sparkles, Network, FileText, Keyboard, LayoutGrid, Download, Video, Bot, Brain, Building2, Workflow } from "lucide-react";
import Link from "next/link";
import { getStoredUser, isWorkspaceAdmin } from "@/lib/auth";

export const CommandPalette: React.FC = () => {
  const [isOpen, setIsOpen] = useState(false);
  const [query, setQuery] = useState("");
  const [canManage, setCanManage] = useState(false);

  useEffect(() => {
    React.startTransition(() => {
      setCanManage(isWorkspaceAdmin(getStoredUser()));
    });
  }, []);

  useEffect(() => {
    // Ctrl/⌘+K belongs to the Add Content modal (add-content-modal.tsx); the
    // go-to palette opens on an explicit "open-command-palette" event.
    const open = () => setIsOpen(true);
    const handleKeyDown = (e: KeyboardEvent) => {
      if (e.key === "Escape") setIsOpen(false);
    };
    window.addEventListener("open-command-palette", open);
    window.addEventListener("keydown", handleKeyDown);
    return () => {
      window.removeEventListener("open-command-palette", open);
      window.removeEventListener("keydown", handleKeyDown);
    };
  }, []);

  if (!isOpen) return null;

  // One product: the same destinations in every workspace; workspace
  // administration only for owners and admins.
  const suggestions = [
    { label: "Go to Library", href: "/library", icon: LayoutGrid },
    { label: "Ask Intelligence Layer", href: "/assistant", icon: Sparkles },
    { label: "Memory", href: "/memory", icon: Brain },
    { label: "Add content", href: "/capture", icon: FileText },
    { label: "Meetings", href: "/meetings", icon: Video },
    { label: "Agents", href: "/agents", icon: Bot },
    { label: "Workflows & Approvals", href: "/workflows", icon: Workflow },
    { label: "Explore Knowledge Map", href: "/graph", icon: Network },
    { label: "Portability", href: "/knowledge", icon: Download },
    ...(canManage ? [{ label: "Workspace", href: "/workspace", icon: Building2 }] : []),
  ];

  const filtered = suggestions.filter((item) =>
    item.label.toLowerCase().includes(query.toLowerCase())
  );

  return (
    <div className="fixed inset-0 bg-[#071412]/60 backdrop-blur-sm z-modal flex items-start justify-center pt-24 select-none">
      {/* Modal Box */}
      <div className="bg-white dark:bg-brand-forest border border-[#E5EBE7] dark:border-[rgba(205,237,224,0.10)] w-full max-w-lg rounded-2xl shadow-2xl overflow-hidden animate-fade-in">
        {/* Search input header */}
        <div className="flex items-center gap-3 px-4 border-b border-[#E5EBE7] dark:border-[rgba(205,237,224,0.10)] h-14">
          <Search size={18} className="text-brand-graphite-text dark:text-brand-mist-text" />
          <input
            type="text"
            value={query}
            onChange={(e) => setQuery(e.target.value)}
            placeholder="Type a command or query search..."
            className="flex-1 text-sm bg-transparent border-none outline-none text-[#161B19] dark:text-[#F7F8F4] placeholder-brand-graphite-text dark:placeholder-brand-mist-text"
            autoFocus
          />
          <kbd className="text-[10px] bg-[#F7F8F4] dark:bg-[#071412] border border-[#E5EBE7] dark:border-[rgba(205,237,224,0.12)] px-1.5 py-0.5 rounded text-[#4D5753] dark:text-[#9BA8A3] font-semibold inline-flex items-center gap-0.5">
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
                  className="flex items-center justify-between px-3 py-2.5 rounded-lg hover:bg-[#F7F8F4] dark:hover:bg-[#112F29] text-[#161B19] dark:text-[#F7F8F4] transition-colors duration-150"
                >
                  <div className="flex items-center gap-3">
                    <Icon size={16} className="text-brand-emerald dark:text-brand-mint" />
                    <span className="text-xs font-semibold">{item.label}</span>
                  </div>
                  <kbd className="text-[10px] bg-[#F7F8F4] dark:bg-[#071412] border border-[#E5EBE7] dark:border-[rgba(205,237,224,0.12)] px-1 py-0.5 rounded text-[#4D5753] dark:text-[#9BA8A3]">
                    Enter
                  </kbd>
                </Link>
              );
            })
          ) : (
            <div className="p-8 text-center text-xs text-brand-graphite-text dark:text-brand-mist-text">
              No commands matched "{query}"
            </div>
          )}
        </div>

        {/* Info footer */}
        <div className="border-t border-[#E5EBE7] dark:border-[rgba(205,237,224,0.10)] px-4 py-3 bg-[#F7F8F4] dark:bg-[#071412] flex items-center justify-between text-[10px] text-[#4D5753] dark:text-[#9BA8A3] font-medium">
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
