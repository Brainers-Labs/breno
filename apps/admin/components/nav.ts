import { Activity, Building2, CreditCard, Inbox, PlugZap, ScrollText, ShieldAlert, TrendingUp, UserCog, Users } from "lucide-react";
import type { LucideIcon } from "lucide-react";

export type NavItem = { href: string; label: string; icon: LucideIcon; hint: string };

// One list for the sidebar and the jump palette, so they never disagree.
export const NAV_GROUPS: { label: string; items: NavItem[] }[] = [
  {
    label: "Monitor",
    items: [
      { href: "/", label: "Overview", icon: Activity, hint: "Health, traffic, alerts and queues" },
      { href: "/usage", label: "Usage", icon: TrendingUp, hint: "Sign-ups, questions, tokens and top workspaces" },
      { href: "/ingestion", label: "Ingestion", icon: PlugZap, hint: "Sources, syncs, stuck documents and dead letters" },
    ],
  },
  {
    label: "Customers",
    items: [
      { href: "/workspaces", label: "Workspaces", icon: Building2, hint: "Every workspace, its size and activity" },
      { href: "/users", label: "Users", icon: Users, hint: "Accounts, verification and two-factor" },
      { href: "/billing", label: "Billing", icon: CreditCard, hint: "Revenue, coins and the ledger" },
    ],
  },
  {
    label: "Safety and support",
    items: [
      { href: "/security", label: "Security", icon: ShieldAlert, hint: "Failed sign-ins and repeat offenders" },
      { href: "/inbox", label: "Inbox", icon: Inbox, hint: "Messages from the website contact form" },
      { href: "/audit", label: "Admin audit", icon: ScrollText, hint: "Everything every administrator did" },
    ],
  },
];

export const ACCOUNT_ITEM: NavItem = { href: "/account", label: "Your account", icon: UserCog, hint: "Password and two-factor" };

export const ALL_NAV: NavItem[] = [...NAV_GROUPS.flatMap((g) => g.items), ACCOUNT_ITEM];
