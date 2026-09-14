"use client";

import { LogoMark } from "@/components/brand/Logo";
import React, { useState } from "react";
import Link from "next/link";
import { usePathname } from "next/navigation";
import { 
  Activity, 
  ChevronLeft, 
  ChevronRight, 
  FileText, 
  HelpCircle, 
  History, 
  MessageSquare, 
  Network,
  Settings,
  ShieldCheck,
  User,
  Share2,
  BarChart3,
  Bot,
  Brain,
  Cpu,
  Landmark,
  Plug,
  ScrollText,
  Users,
  Workflow,
  Zap,
  Globe,
  Key,
  Puzzle,
  LayoutGrid,
  ClipboardList
} from "lucide-react";
import { getStoredUser } from "@/lib/auth";
import { useTheme } from "@/components/providers/theme-provider";
import { OrgSwitcher } from "@/components/layout/org-switcher";

export const Sidebar: React.FC = () => {
  const pathname = usePathname();
  const [collapsed, setCollapsed] = useState(false);
  const [isAdmin, setIsAdmin] = useState(false);
  const [isPersonal, setIsPersonal] = useState(false);
  const { theme } = useTheme();

  const logoSrc = theme === "dark" ? "/logo-dark.png" : "/logo-light.png";

  React.useEffect(() => {
    // startTransition: sync setState in a mount effect while page content is
    // still streaming makes React discard the server tree (see PR #6).
    const user = getStoredUser();
    React.startTransition(() => {
      // Matched case-insensitively: the backend sends "Admin", so an exact
      // lowercase comparison hides the admin nav from every real admin — the
      // regression admin-nav-smoke exists to catch.
      setIsAdmin(!!user && /admin/i.test(user.role || ""));
      // account_type is the edition signal the middleware and BFF agree on.
      setIsPersonal(user?.account_type === "personal");
    });
  }, []);

  const navGroups: { title: string; items: { label: string; href: string; icon: typeof Activity; tour?: string }[] }[] = [
    {
      title: "Overview",
      // A personal brain has no dashboard: the dashboard is an organization
      // operations view (team activity, decision queue, ingestion hub) that is
      // meaningless for a single mind. Cards — what you saved — is the personal
      // home. Organizations open on the dashboard. The middleware enforces this
      // too, so /dashboard is unreachable in a personal session.
      items: isPersonal
        ? [{ label: "Library", href: "/library", icon: LayoutGrid }]
        : [{ label: "Dashboard", href: "/dashboard", icon: Activity }],
    },
    {
      title: "Knowledge",
      items: [
        { label: "Knowledge Map", href: "/graph", icon: Network, tour: "graph" },
        { label: "Timeline", href: "/timeline", icon: History },
        { label: "Documents", href: "/documents", icon: FileText, tour: "documents" },
        { label: "Capture", href: "/capture", icon: Globe },
        { label: "Meetings", href: "/meetings", icon: ClipboardList },
        { label: "Memory", href: "/memory", icon: Brain },
        { label: "Portability", href: "/knowledge", icon: Share2 },
      ],
    },
    {
      title: "Intelligence & Automations",
      items: [
        { label: "AI Assistant", href: "/assistant", icon: MessageSquare, tour: "assistant" },
        { label: "Agents", href: "/agents", icon: Bot, tour: "agents" },
        { label: "Actions", href: "/actions", icon: Zap },
        { label: "Workflows", href: "/workflows", icon: Workflow },
        { label: "AI Access", href: "/ai-access", icon: Plug },
        ...(!isPersonal ? [{ label: "Trust", href: "/trust", icon: ShieldCheck }] : []),
      ],
    },
    // Admin-only screens (the backend enforces permissions regardless).
    ...(isAdmin && !isPersonal
      ? [
          {
            title: "Administration",
            items: [
              { label: "Governance", href: "/governance", icon: Landmark },
              { label: "Usage", href: "/admin/usage", icon: BarChart3 },
              { label: "Events", href: "/admin/events", icon: Zap },
              { label: "Users", href: "/admin/users", icon: Users, tour: "admin-users" },
              { label: "Providers", href: "/admin/providers", icon: Cpu },
              { label: "Connectors", href: "/admin/connectors", icon: Plug, tour: "connectors" },
              { label: "Audit", href: "/admin/audit", icon: ScrollText },
              { label: "Compliance", href: "/admin/compliance", icon: ShieldCheck },
              { label: "API Keys", href: "/admin/api-keys", icon: Key },
              { label: "Plugins", href: "/admin/plugins", icon: Puzzle },
            ],
          },
        ]
      : []),
    {
      title: "Account",
      items: [
        { label: "Profile", href: "/profile", icon: User },
        ...(!isPersonal ? [{ label: "Settings", href: "/admin/settings", icon: Settings, tour: "settings" }] : []),
      ],
    },
  ];

  return (
    <aside
      className={`h-screen border-r border-slate-200/70 dark:border-white/[0.08] bg-surface dark:bg-av-surface flex flex-col justify-between p-4 transition-all duration-300 relative z-sidebar ${
        // Below lg the sidebar is always an icon rail so page content keeps its
        // width on tablets and phones; above lg it honors the manual collapse.
        collapsed ? "w-20" : "w-20 lg:w-64"
      }`}
    >
      <div className="min-h-0 flex flex-col">
        {/* Logo lockup */}
        <div className={`flex items-center gap-3 mb-7 px-2 ${collapsed ? "justify-center" : "justify-center lg:justify-start"}`}>
          <div className="h-9 w-9 flex-shrink-0 flex items-center justify-center">
            <LogoMark size={30} className="animate-fade-in" />
          </div>
          {!collapsed && (
            <div className="hidden lg:block animate-fade-in select-none">
              <h1 className="font-display text-sm font-extrabold tracking-tight text-slate-900 dark:text-white leading-tight">Breno</h1>
              <span className="text-[11px] font-semibold text-accent dark:text-violet uppercase tracking-widest block mt-0.5">
                Knowledge OS
              </span>
            </div>
          )}
        </div>

        {/* Organization switcher — lists every org the user belongs to. */}
        <div className="mb-4">
          <OrgSwitcher collapsed={collapsed} />
        </div>

        {/* Grouped navigation */}
        <nav className="space-y-5 overflow-y-auto custom-scrollbar flex-1 pr-1">
          {navGroups.map((group) => (
            <div key={group.title} className="space-y-1">
              {!collapsed && <p className="eyebrow px-3 mb-1.5 hidden lg:block">{group.title}</p>}
              {group.items.map((item) => {
                const Icon = item.icon;
                const isActive =
                  pathname === item.href || (item.href !== "/dashboard" && pathname.startsWith(item.href));

                return (
                  <Link
                    key={item.href}
                    href={item.href}
                    title={collapsed ? item.label : undefined}
                    data-tour={item.tour}
                    className={`group relative flex items-center gap-3 px-3 py-2 rounded-md text-xs font-bold transition-all duration-150 select-none ${
                      isActive
                        ? "bg-primary-light dark:bg-electric/15 text-primary dark:text-white"
                        : "text-slate-500 hover:bg-slate-50 hover:text-slate-800 dark:text-av-faint dark:hover:bg-white/[0.05] dark:hover:text-white"
                    } ${collapsed ? "justify-center" : "justify-center lg:justify-start"}`}
                  >
                    {isActive && (
                      <span className="absolute left-0 top-1/2 -translate-y-1/2 h-5 w-1 rounded-r-full bg-primary dark:bg-electric" />
                    )}
                    <Icon size={16} className="flex-shrink-0" />
                    {!collapsed && <span className="truncate hidden lg:inline">{item.label}</span>}
                  </Link>
                );
              })}
            </div>
          ))}
        </nav>
      </div>

      {/* Collapse controls & system details footer */}
      <div>
        {/* The rail is forced below lg, so the manual toggle only applies above it. */}
        <button
          onClick={() => setCollapsed(!collapsed)}
          className="hidden lg:flex absolute -right-3 top-10 h-6 w-6 rounded-full bg-white dark:bg-av-surface-2 border border-slate-200 dark:border-white/[0.08] shadow-sm dark:shadow-none items-center justify-center text-slate-400 dark:text-av-faint hover:text-slate-600 dark:hover:text-white focus:outline-none transition-colors duration-150"
          aria-label={collapsed ? "Expand sidebar" : "Collapse sidebar"}
        >
          {collapsed ? <ChevronRight size={14} /> : <ChevronLeft size={14} />}
        </button>

        <div className={`border-t border-slate-100 dark:border-white/[0.08] pt-4 flex flex-col gap-1.5 text-[11px] text-slate-400 dark:text-av-faint select-none ${
          collapsed ? "items-center" : "items-center lg:items-start"
        }`}>
          <div className="flex items-center gap-2">
            <span className="h-1.5 w-1.5 rounded-full bg-success dark:bg-av-emerald flex-shrink-0"></span>
            {!collapsed && <span className="font-bold hidden lg:inline">v1.0.0 Online</span>}
          </div>
          {!collapsed && <p className="leading-relaxed hidden lg:block">Port 3000</p>}
        </div>
      </div>
    </aside>
  );
};
export default Sidebar;
