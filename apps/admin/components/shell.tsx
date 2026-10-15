"use client";

import Link from "next/link";
import { usePathname } from "next/navigation";
import clsx from "clsx";
import { Activity, Building2, CreditCard, Inbox, LogOut, PlugZap, ScrollText, ShieldAlert, TrendingUp, Users, UserCog } from "lucide-react";

const NAV = [
  { href: "/", label: "Overview", icon: Activity },
  { href: "/workspaces", label: "Workspaces", icon: Building2 },
  { href: "/users", label: "Users", icon: Users },
  { href: "/billing", label: "Billing", icon: CreditCard },
  { href: "/ingestion", label: "Ingestion", icon: PlugZap },
  { href: "/usage", label: "Usage", icon: TrendingUp },
  { href: "/security", label: "Security", icon: ShieldAlert },
  { href: "/inbox", label: "Inbox", icon: Inbox },
  { href: "/audit", label: "Admin audit", icon: ScrollText },
];

export function Shell({ admin, children }: { admin: { email: string; role: string }; children: React.ReactNode }) {
  const path = usePathname();
  const active = (h: string) => (h === "/" ? path === "/" : path.startsWith(h));
  return (
    <div className="flex min-h-screen">
      <aside className="sticky top-0 hidden h-screen w-60 shrink-0 flex-col border-r border-hairline bg-surface md:flex">
        <div className="px-5 py-5">
          <p className="text-base font-semibold tracking-tight">Breno Console</p>
          <p className="text-xs text-muted">Internal · not for customers</p>
        </div>
        <nav className="flex-1 space-y-0.5 px-3" aria-label="Sections">
          {NAV.map(({ href, label, icon: Icon }) => (
            <Link key={href} href={href} aria-current={active(href) ? "page" : undefined}
              className={clsx("flex items-center gap-2.5 rounded-md px-3 py-2 text-sm transition", active(href) ? "bg-surface-subtle font-medium text-primary" : "text-secondary hover:bg-surface-subtle hover:text-primary")}>
              <Icon size={16} aria-hidden /> {label}
            </Link>
          ))}
        </nav>
        <div className="border-t border-hairline p-3">
          <Link href="/account" className="flex items-center gap-2 rounded-md px-3 py-2 text-sm text-secondary hover:bg-surface-subtle hover:text-primary">
            <UserCog size={16} aria-hidden />
            <span className="min-w-0">
              <span className="block truncate text-primary">{admin.email}</span>
              <span className="block text-xs text-muted">{admin.role}</span>
            </span>
          </Link>
          <form action="/api/auth/logout" method="post">
            <button className="mt-1 flex w-full items-center gap-2 rounded-md px-3 py-2 text-sm text-secondary hover:bg-surface-subtle hover:text-primary">
              <LogOut size={16} aria-hidden /> Sign out
            </button>
          </form>
        </div>
      </aside>
      <div className="min-w-0 flex-1">
        <nav className="flex gap-1 overflow-x-auto border-b border-hairline bg-surface px-3 py-2 md:hidden" aria-label="Sections">
          {NAV.map(({ href, label }) => (
            <Link key={href} href={href} className={clsx("shrink-0 rounded-md px-3 py-1.5 text-sm", active(href) ? "bg-surface-subtle font-medium" : "text-secondary")}>{label}</Link>
          ))}
        </nav>
        <main className="mx-auto max-w-[1180px] px-5 py-7 md:px-8">{children}</main>
      </div>
    </div>
  );
}
