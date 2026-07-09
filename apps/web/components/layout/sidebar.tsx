"use client";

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
  Zap
} from "lucide-react";
import { getStoredUser } from "@/lib/auth";

export const Sidebar: React.FC = () => {
  const pathname = usePathname();
  const [collapsed, setCollapsed] = useState(false);
  const [isAdmin, setIsAdmin] = useState(false);

  React.useEffect(() => {
    // startTransition: sync setState in a mount effect while page content is
    // still streaming makes React discard the server tree (see PR #6).
    const user = getStoredUser();
    React.startTransition(() => {
      setIsAdmin(!!user && /admin/i.test(user.role || ""));
    });
  }, []);

  const navItems = [
    { label: "Dashboard", href: "/dashboard", icon: Activity },
    { label: "Knowledge Map", href: "/graph", icon: Network },
    { label: "Timeline", href: "/timeline", icon: History },
    { label: "Documents", href: "/documents", icon: FileText },
    { label: "AI Assistant", href: "/assistant", icon: MessageSquare },
    { label: "Agents", href: "/agents", icon: Bot },
    { label: "Workflows", href: "/workflows", icon: Workflow },
    { label: "Trust", href: "/trust", icon: ShieldCheck },
    { label: "Memory", href: "/memory", icon: Brain },
    // Admin-only screens (the backend enforces permissions regardless).
    ...(isAdmin
      ? [
          { label: "Governance", href: "/governance", icon: Landmark },
          { label: "Usage", href: "/admin/usage", icon: BarChart3 },
          { label: "Events", href: "/admin/events", icon: Zap },
          { label: "Users", href: "/admin/users", icon: Users },
          { label: "Providers", href: "/admin/providers", icon: Cpu },
          { label: "Connectors", href: "/admin/connectors", icon: Plug },
          { label: "Audit", href: "/admin/audit", icon: ScrollText },
        ]
      : []),
    { label: "Profile", href: "/profile", icon: User },
    { label: "Settings", href: "/admin/settings", icon: Settings },
  ];

  return (
    <aside
      className={`h-screen border-r border-neutral-border bg-surface flex flex-col justify-between p-6 transition-all duration-300 relative z-sidebar ${
        collapsed ? "w-20" : "w-64"
      }`}
    >
      <div>
        {/* Logo Console Header */}
        <div className="flex items-center gap-3 mb-8">
          <div className="h-10 w-10 flex-shrink-0 rounded-sm bg-primary flex items-center justify-center text-white shadow-sm">
            <Share2 size={20} />
          </div>
          {!collapsed && (
            <div className="animate-fade-in select-none">
              <h1 className="text-sm font-extrabold tracking-tight text-slate-900 leading-tight">Company Brain</h1>
              <span className="text-[10px] font-semibold text-accent uppercase tracking-widest block mt-0.5">Hackathon MVP</span>
            </div>
          )}
        </div>

        {/* Navigation list */}
        <nav className="space-y-1.5">
          {navItems.map((item) => {
            const Icon = item.icon;
            const isActive = pathname === item.href || (item.href !== "/dashboard" && pathname.startsWith(item.href));
            
            return (
              <Link
                key={item.href}
                href={item.href}
                className={`flex items-center gap-3 px-3 py-2.5 rounded-md text-xs font-bold transition-all duration-150 select-none ${
                  isActive
                    ? "bg-slate-100 text-primary"
                    : "text-slate-500 hover:bg-slate-50 hover:text-slate-800"
                }`}
              >
                <Icon size={16} className="flex-shrink-0" />
                {!collapsed && <span className="truncate">{item.label}</span>}
              </Link>
            );
          })}
        </nav>
      </div>

      {/* Collapse controls & system details footer */}
      <div>
        <button
          onClick={() => setCollapsed(!collapsed)}
          className="absolute -right-3 top-10 h-6 w-6 rounded-full bg-white border border-slate-200 shadow-sm flex items-center justify-center text-slate-400 hover:text-slate-600 focus:outline-none transition-colors duration-150"
          aria-label={collapsed ? "Expand sidebar" : "Collapse sidebar"}
        >
          {collapsed ? <ChevronRight size={14} /> : <ChevronLeft size={14} />}
        </button>

        <div className={`border-t border-slate-100 pt-4 flex flex-col gap-1.5 text-[10px] text-slate-400 select-none ${
          collapsed ? "items-center" : ""
        }`}>
          <div className="flex items-center gap-2">
            <span className="h-1.5 w-1.5 rounded-full bg-success flex-shrink-0"></span>
            {!collapsed && <span className="font-bold">v1.0.0 Online</span>}
          </div>
          {!collapsed && <p className="leading-relaxed">Port 3000</p>}
        </div>
      </div>
    </aside>
  );
};
export default Sidebar;
