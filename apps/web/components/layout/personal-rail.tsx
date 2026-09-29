"use client";

import Link from "next/link";
import { usePathname } from "next/navigation";
import { useCallback, useEffect, useState } from "react";
import { LogoMark } from "@/components/brand/Logo";
import {
  CalendarClock,
  GraduationCap,
  Bot,
  BookOpenCheck,
  Brain,
  Building2,
  ChevronsLeft,
  ChevronsRight,
  Download,
  LayoutGrid,
  MessageSquare,
  Network,
  Plus,
  Settings,
  SquarePen,
  Sparkles,
  User,
  Video,
  ShieldCheck,
  Workflow,
} from "lucide-react";
import { getStoredUser, isWorkspaceAdmin } from "@/lib/auth";

export interface PersonalRailProps {
  visible: boolean;
}

interface Conversation {
  id: string;
  title: string;
  message_count: number;
  last_activity: string;
}

const TOP_ITEMS = [
  { label: "Library", href: "/library", icon: LayoutGrid, tour: "library" },
  { label: "Intelligence Layer", href: "/assistant", icon: Sparkles, tour: "assistant" },
  { label: "Memory", href: "/memory", icon: Brain, tour: "memory" },
  { label: "Approvals", href: "/approvals", icon: ShieldCheck, tour: "approvals" },
  { label: "Meetings", href: "/meetings", icon: Video, tour: "meetings" },
  { label: "Agents", href: "/agents", icon: Bot, tour: "agents" },
  { label: "Workflows", href: "/workflows", icon: Workflow, tour: "workflows" },
  { label: "Routines", href: "/routines", icon: CalendarClock, tour: "routines" },
  { label: "Skills", href: "/skills", icon: GraduationCap, tour: "skills" },
  { label: "Knowledge Map", href: "/graph", icon: Network, tour: "graph" },
  { label: "Review", href: "/review", icon: BookOpenCheck, tour: "review" },
];

const BOTTOM_ITEMS = [
  { label: "Portability", href: "/knowledge", icon: Download, tour: "portability" },
];

// Owners and admins manage the workspace (members, integrations, audit…)
// from one hub instead of a long admin menu.
const WORKSPACE_ITEM = { label: "Workspace", href: "/workspace", icon: Building2, tour: "workspace" };

const EXPANDED_KEY = "breno-rail-expanded";

function timeAgo(iso: string): string {
  const seconds = Math.floor((Date.now() - new Date(iso).getTime()) / 1000);
  if (seconds < 60) return "now";
  const minutes = Math.floor(seconds / 60);
  if (minutes < 60) return `${minutes}m`;
  const hours = Math.floor(minutes / 60);
  if (hours < 24) return `${hours}h`;
  return `${Math.floor(hours / 24)}d`;
}

// Collapsed (icon-only, the historical default) and expanded (labeled, with
// a chat-history list) are a separate axis from `visible` — visible controls
// whether the rail shows at all, expanded controls how wide/detailed it is
// once shown. Persisted so a user's preference survives a reload.
export function PersonalRail({ visible }: PersonalRailProps) {
  const pathname = usePathname();
  const [expanded, setExpanded] = useState(false);
  const [conversations, setConversations] = useState<Conversation[]>([]);
  const [canManage, setCanManage] = useState(false);

  useEffect(() => {
    setExpanded(localStorage.getItem(EXPANDED_KEY) === "1");
    // Read after mount: localStorage isn't available during SSR.
    setCanManage(isWorkspaceAdmin(getStoredUser()));
  }, []);

  const toggleExpanded = useCallback(() => {
    setExpanded((prev) => {
      const next = !prev;
      localStorage.setItem(EXPANDED_KEY, next ? "1" : "0");
      return next;
    });
  }, []);

  const loadConversations = useCallback(() => {
    fetch("/api/search/conversations?limit=30")
      .then((r) => r.json())
      .then((d) => setConversations(Array.isArray(d.data) ? d.data : []))
      .catch(() => {});
  }, []);

  useEffect(() => {
    if (!expanded) return;
    loadConversations();
  }, [expanded, loadConversations]);

  // A message just sent on the Assistant page changes the active
  // conversation's recency/title — refresh the list next time it's visible
  // rather than polling continuously for a rarely-changing sidebar.
  useEffect(() => {
    if (!expanded) return;
    const onFocus = () => loadConversations();
    window.addEventListener("focus", onFocus);
    return () => window.removeEventListener("focus", onFocus);
  }, [expanded, loadConversations]);

  const activeConversationId = pathname === "/assistant" ? new URLSearchParams(typeof window !== "undefined" ? window.location.search : "").get("conversation") : null;

  return (
    <aside
      className={`h-screen border-r border-ink-150 dark:border-ink-700 bg-paper-0 dark:bg-ink-900 flex flex-col z-sidebar transition-all duration-200 overflow-hidden ${
        !visible ? "w-0 border-r-0 py-0" : expanded ? "w-64 py-4" : "w-16 py-4"
      }`}
    >
      <div className={`flex flex-col gap-1 px-3 ${visible ? "" : "opacity-0"} ${expanded ? "items-stretch" : "items-center"}`}>
        <div className={`flex items-center mb-3 ${expanded ? "justify-between" : "justify-center"}`}>
          <Link href="/library" className="h-8 w-8 flex items-center justify-center shrink-0" aria-label="Home">
            <LogoMark size={20} />
          </Link>
          {expanded && (
            <button
              onClick={toggleExpanded}
              aria-label="Collapse sidebar"
              title="Collapse sidebar"
              className="h-8 w-8 flex items-center justify-center rounded-lg text-ink-500 hover:bg-ink-075 dark:hover:bg-ink-700 transition"
            >
              <ChevronsLeft size={16} />
            </button>
          )}
        </div>

        <button
          onClick={() => window.dispatchEvent(new CustomEvent("open-add-content"))}
          aria-label="Add content"
          title="Add content"
          data-tour="add-content"
          className={`flex items-center gap-2 h-9 rounded-full bg-ink-1000 dark:bg-paper-0 text-paper-0 dark:text-ink-1000 hover:opacity-90 transition mb-3 shrink-0 ${
            expanded ? "px-3.5 justify-start" : "w-9 justify-center"
          }`}
        >
          <Plus size={16} className="shrink-0" />
          {expanded && <span className="text-sm font-semibold">Add content</span>}
        </button>

        <nav className={`flex flex-col gap-1 ${expanded ? "items-stretch" : "items-center"}`}>
          {TOP_ITEMS.map((item) => {
            const Icon = item.icon;
            const isActive = pathname === item.href || pathname.startsWith(item.href + "/");
            return (
              <Link
                key={item.href}
                href={item.href}
                title={item.label}
                aria-label={item.label}
                data-tour={item.tour}
                className={`flex items-center gap-3 h-10 rounded-lg transition shrink-0 ${expanded ? "px-3" : "w-10 justify-center"} ${
                  isActive
                    ? "bg-ink-075 dark:bg-ink-700 text-ink-1000 dark:text-paper-0"
                    : "text-ink-500 hover:bg-ink-075 dark:hover:bg-ink-700 hover:text-ink-1000 dark:hover:text-paper-0"
                }`}
              >
                <Icon size={18} className="shrink-0" />
                {expanded && <span className="text-sm font-medium truncate">{item.label}</span>}
              </Link>
            );
          })}
        </nav>
      </div>

      {/* Chat history — only meaningful once there's room to show titles;
          collapsed mode stays exactly the icon rail it always was. */}
      {expanded && visible && (
        <div className="flex-1 min-h-0 flex flex-col mt-4 px-3">
          <div className="flex items-center justify-between px-1 mb-1.5 shrink-0">
            <span className="text-[10px] font-bold uppercase tracking-wider text-ink-500">Chats</span>
            <Link
              href="/assistant"
              aria-label="New chat"
              title="New chat"
              className="h-6 w-6 flex items-center justify-center rounded-md text-ink-500 hover:bg-ink-075 dark:hover:bg-ink-700 hover:text-ink-1000 dark:hover:text-paper-0 transition"
            >
              <SquarePen size={13} />
            </Link>
          </div>
          <div className="flex-1 min-h-0 overflow-y-auto custom-scrollbar space-y-0.5 pb-2">
            {conversations.length === 0 ? (
              <p className="px-2 py-3 text-xs text-ink-500">No chats yet.</p>
            ) : (
              conversations.map((c) => (
                <Link
                  key={c.id}
                  href={`/assistant?conversation=${c.id}`}
                  className={`flex items-start gap-2 px-2 py-2 rounded-lg transition ${
                    activeConversationId === c.id
                      ? "bg-ink-075 dark:bg-ink-700 text-ink-1000 dark:text-paper-0"
                      : "text-ink-500 hover:bg-ink-075 dark:hover:bg-ink-700 hover:text-ink-1000 dark:hover:text-paper-0"
                  }`}
                >
                  <MessageSquare size={13} className="shrink-0 mt-0.5" />
                  <div className="min-w-0 flex-1">
                    <p className="text-xs font-medium truncate leading-snug">{c.title}</p>
                    <p className="text-[10px] text-ink-500">{timeAgo(c.last_activity)} ago</p>
                  </div>
                </Link>
              ))
            )}
          </div>
        </div>
      )}

      <div className={`flex flex-col gap-1 px-3 mt-auto pt-3 ${visible ? "" : "opacity-0"} ${expanded ? "items-stretch" : "items-center"}`}>
        {!expanded && (
          <button
            onClick={toggleExpanded}
            aria-label="Expand sidebar"
            title="Expand sidebar"
            className="h-10 w-10 flex items-center justify-center rounded-lg text-ink-500 hover:bg-ink-075 dark:hover:bg-ink-700 hover:text-ink-1000 dark:hover:text-paper-0 transition shrink-0"
          >
            <ChevronsRight size={16} />
          </button>
        )}
        {[...(canManage ? [WORKSPACE_ITEM] : []), ...BOTTOM_ITEMS].map((item) => {
          const Icon = item.icon;
          const isActive = pathname === item.href || pathname.startsWith(item.href + "/");
          return (
            <Link
              key={item.href}
              href={item.href}
              title={item.label}
              aria-label={item.label}
              data-tour={item.tour}
              className={`flex items-center gap-3 h-10 rounded-lg transition shrink-0 ${expanded ? "px-3" : "w-10 justify-center"} ${
                isActive
                  ? "bg-ink-075 dark:bg-ink-700 text-ink-1000 dark:text-paper-0"
                  : "text-ink-500 hover:bg-ink-075 dark:hover:bg-ink-700 hover:text-ink-1000 dark:hover:text-paper-0"
              }`}
            >
              <Icon size={18} className="shrink-0" />
              {expanded && <span className="text-sm font-medium truncate">{item.label}</span>}
            </Link>
          );
        })}
        <button
          onClick={() => window.dispatchEvent(new Event("open-settings"))}
          title="Settings"
          aria-label="Settings"
          data-tour="settings"
          className={`flex items-center gap-3 h-10 rounded-lg text-ink-500 hover:bg-ink-075 dark:hover:bg-ink-700 hover:text-ink-1000 dark:hover:text-paper-0 transition shrink-0 ${
            expanded ? "px-3" : "w-10 justify-center"
          }`}
        >
          <Settings size={18} className="shrink-0" />
          {expanded && <span className="text-sm font-medium">Settings</span>}
        </button>
        <Link
          href="/profile"
          title="Profile"
          aria-label="Profile"
          className={`flex items-center gap-3 h-10 rounded-lg text-ink-500 hover:bg-ink-075 dark:hover:bg-ink-700 hover:text-ink-1000 dark:hover:text-paper-0 transition mt-1 shrink-0 ${
            expanded ? "px-3" : "w-10 justify-center"
          }`}
        >
          <span className="h-6 w-6 flex items-center justify-center rounded-full bg-ink-075 dark:bg-ink-700 shrink-0">
            <User size={13} />
          </span>
          {expanded && <span className="text-sm font-medium">Profile</span>}
        </Link>
      </div>
    </aside>
  );
}
export default PersonalRail;
