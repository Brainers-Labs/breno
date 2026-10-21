"use client";

import Link from "next/link";
import { usePathname } from "next/navigation";
import clsx from "clsx";
import { LogOut, Search } from "lucide-react";
import { Logo } from "@/components/brand";
import { CommandPalette, OPEN_PALETTE_EVENT } from "@/components/command-palette";
import { ACCOUNT_ITEM, ALL_NAV, NAV_GROUPS } from "@/components/nav";
import { ThemeToggle } from "@/components/theme-toggle";

function openPalette() { window.dispatchEvent(new Event(OPEN_PALETTE_EVENT)); }

export function Shell({ admin, children }: { admin: { email: string; role: string }; children: React.ReactNode }) {
  const path = usePathname();
  const active = (h: string) => (h === "/" ? path === "/" : path.startsWith(h));
  const initial = admin.email.slice(0, 1).toUpperCase();
  const current = ALL_NAV.find((i) => active(i.href));

  return (
    <div className="flex min-h-screen gap-3 p-0 md:p-3">
      {/* Desktop: a floating panel, as on the product. */}
      <aside className="panel-firm sticky top-3 hidden h-[calc(100vh-1.5rem)] w-[248px] shrink-0 flex-col md:flex">
        <div className="px-5 pb-4 pt-5">
          <Link href="/" aria-label="Breno Console home" className="flex items-center gap-2.5">
            <Logo size={26} />
            <span className="rounded-md border border-hairline px-1.5 py-0.5 text-[0.6875rem] font-semibold uppercase tracking-[0.06em] text-muted">Console</span>
          </Link>
        </div>

        <div className="px-3 pb-2">
          <button type="button" onClick={openPalette}
            className="flex h-9 w-full items-center gap-2 rounded-xl border border-hairline bg-surface-subtle px-3 text-sm text-muted hover:border-hairline-strong">
            <Search size={14} aria-hidden /> <span className="flex-1 text-left">Jump to…</span> <span className="kbd">Ctrl K</span>
          </button>
        </div>

        <nav className="flex-1 space-y-4 overflow-y-auto px-3 py-2" aria-label="Sections">
          {NAV_GROUPS.map((g) => (
            <div key={g.label}>
              <p className="eyebrow px-3 pb-1.5">{g.label}</p>
              <div className="space-y-0.5">
                {g.items.map(({ href, label, icon: Icon }) => (
                  <Link key={href} href={href} aria-current={active(href) ? "page" : undefined}
                    className={clsx("flex items-center gap-2.5 rounded-xl px-3 py-2 text-sm transition-colors",
                      active(href) ? "bg-action-primary font-medium text-action-primary-text" : "text-secondary hover:bg-surface-subtle hover:text-primary")}>
                    <Icon size={16} strokeWidth={1.75} aria-hidden /> {label}
                  </Link>
                ))}
              </div>
            </div>
          ))}
        </nav>

        <div className="space-y-1 border-t border-hairline p-3">
          <div className="flex items-center gap-1">
            <Link href={ACCOUNT_ITEM.href} aria-current={active(ACCOUNT_ITEM.href) ? "page" : undefined}
              className={clsx("flex min-w-0 flex-1 items-center gap-2.5 rounded-xl p-1.5 hover:bg-surface-subtle", active(ACCOUNT_ITEM.href) && "bg-surface-subtle")}>
              <span className="grid h-8 w-8 shrink-0 place-items-center rounded-[9px] bg-action-primary text-sm font-bold text-action-primary-text" aria-hidden>{initial}</span>
              <span className="min-w-0">
                <span className="block truncate text-sm font-medium">{admin.email}</span>
                <span className="block text-xs capitalize text-muted">{admin.role}</span>
              </span>
            </Link>
            <ThemeToggle />
          </div>
          <form action="/api/auth/logout" method="post">
            <button className="flex w-full items-center gap-2.5 rounded-xl px-3 py-2 text-sm text-secondary hover:bg-surface-subtle hover:text-primary">
              <LogOut size={16} strokeWidth={1.75} aria-hidden /> Sign out
            </button>
          </form>
        </div>
      </aside>

      <div className="min-w-0 flex-1">
        {/* Phone and tablet: brand, jump, theme, then the sections as a scrolling row. */}
        <header className="border-b border-hairline bg-surface md:hidden">
          <div className="flex items-center justify-between gap-2 px-4 py-3">
            <Link href="/" aria-label="Breno Console home" className="flex items-center gap-2.5">
              <Logo size={24} />
              <span className="rounded-md border border-hairline px-1.5 py-0.5 text-[0.6875rem] font-semibold uppercase tracking-[0.06em] text-muted">Console</span>
            </Link>
            <div className="flex items-center gap-1.5">
              <button type="button" onClick={openPalette} aria-label="Jump to a page" className="btn btn-sm w-8 !px-0"><Search size={15} aria-hidden /></button>
              <ThemeToggle />
              <form action="/api/auth/logout" method="post"><button aria-label="Sign out" className="btn btn-sm w-8 !px-0"><LogOut size={15} aria-hidden /></button></form>
            </div>
          </div>
          <nav className="flex gap-1 overflow-x-auto px-3 pb-2" aria-label="Sections">
            {[...ALL_NAV].map(({ href, label }) => (
              <Link key={href} href={href} aria-current={active(href) ? "page" : undefined}
                className={clsx("shrink-0 rounded-lg px-3 py-1.5 text-sm", active(href) ? "bg-action-primary font-medium text-action-primary-text" : "text-secondary")}>{label}</Link>
            ))}
          </nav>
        </header>
        <main className="mx-auto max-w-[1240px] px-4 py-6 md:px-6 md:py-8" data-page={current?.label}>{children}</main>
      </div>

      <CommandPalette />
    </div>
  );
}
