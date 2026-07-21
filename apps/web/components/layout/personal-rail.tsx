"use client";

import Link from "next/link";
import { usePathname } from "next/navigation";
import { LogoMark } from "@/components/brand/Logo";
import { Bot, BookOpenCheck, Download, LayoutGrid, Network, Plus, Settings, Sparkles, User, Video } from "lucide-react";

export interface PersonalRailProps {
  visible: boolean;
}

const TOP_ITEMS = [
  { label: "Library", href: "/library", icon: LayoutGrid },
  { label: "AI Assistant", href: "/assistant", icon: Sparkles },
  { label: "Meetings", href: "/meetings", icon: Video },
  { label: "Agents", href: "/agents", icon: Bot },
  { label: "Knowledge Map", href: "/graph", icon: Network },
  { label: "Review", href: "/review", icon: BookOpenCheck },
];

const BOTTOM_ITEMS = [
  { label: "Portability", href: "/knowledge", icon: Download },
];

// The personal edition rail is always icon-only — unlike the grouped
// org Sidebar, there is no labeled/expanded state to fall back to.
export function PersonalRail({ visible }: PersonalRailProps) {
  const pathname = usePathname();

  return (
    <aside
      className={`h-screen border-r border-ink-150 dark:border-ink-700 bg-paper-0 dark:bg-ink-900 flex flex-col items-center justify-between py-4 z-sidebar transition-all duration-200 overflow-hidden ${
        visible ? "w-16" : "w-0 border-r-0 py-0"
      }`}
    >
      <div className={`flex flex-col items-center gap-1 ${visible ? "" : "opacity-0"}`}>
        <Link href="/library" className="h-9 w-9 flex items-center justify-center mb-3" aria-label="Home">
          <LogoMark size={26} />
        </Link>

        <button
          onClick={() => window.dispatchEvent(new CustomEvent('open-add-content'))}
          aria-label="Add content"
          title="Add content"
          className="h-10 w-10 flex items-center justify-center rounded-full bg-ink-1000 dark:bg-paper-0 text-paper-0 dark:text-ink-1000 hover:opacity-90 transition mb-3"
        >
          <Plus size={18} />
        </button>

        <nav className="flex flex-col items-center gap-1">
          {TOP_ITEMS.map((item) => {
            const Icon = item.icon;
            const isActive = pathname === item.href || pathname.startsWith(item.href + "/");
            return (
              <Link
                key={item.href}
                href={item.href}
                title={item.label}
                aria-label={item.label}
                className={`h-10 w-10 flex items-center justify-center rounded-lg transition ${
                  isActive
                    ? "bg-ink-075 dark:bg-ink-700 text-ink-1000 dark:text-paper-0"
                    : "text-ink-500 hover:bg-ink-075 dark:hover:bg-ink-700 hover:text-ink-1000 dark:hover:text-paper-0"
                }`}
              >
                <Icon size={18} />
              </Link>
            );
          })}
        </nav>
      </div>

      <div className={`flex flex-col items-center gap-1 ${visible ? "" : "opacity-0"}`}>
        {BOTTOM_ITEMS.map((item) => {
          const Icon = item.icon;
          const isActive = pathname === item.href;
          return (
            <Link
              key={item.href}
              href={item.href}
              title={item.label}
              aria-label={item.label}
              className={`h-10 w-10 flex items-center justify-center rounded-lg transition ${
                isActive
                  ? "bg-ink-075 dark:bg-ink-700 text-ink-1000 dark:text-paper-0"
                  : "text-ink-500 hover:bg-ink-075 dark:hover:bg-ink-700 hover:text-ink-1000 dark:hover:text-paper-0"
              }`}
            >
              <Icon size={18} />
            </Link>
          );
        })}
        <button
          onClick={() => window.dispatchEvent(new Event('open-settings'))}
          title="Settings"
          aria-label="Settings"
          className="h-10 w-10 flex items-center justify-center rounded-lg text-ink-500 hover:bg-ink-075 dark:hover:bg-ink-700 hover:text-ink-1000 dark:hover:text-paper-0 transition"
        >
          <Settings size={18} />
        </button>
        <Link
          href="/profile"
          title="Profile"
          aria-label="Profile"
          className="h-9 w-9 flex items-center justify-center rounded-full bg-ink-075 dark:bg-ink-700 text-ink-500 mt-2"
        >
          <User size={16} />
        </Link>
      </div>
    </aside>
  );
}
export default PersonalRail;
