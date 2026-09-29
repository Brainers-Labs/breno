export interface PricingPlan {
  /** Matches the workspace plan stored by the API (migration 075). */
  id: "solo" | "team" | "organization" | "enterprise";
  name: string;
  tagline: string;
  /** Per-seat USD price, monthly billing. null = custom/contact sales. */
  monthlyUsd: number | null;
  /** Per-seat USD price, billed annually (shown as an effective monthly rate). */
  annualUsd: number | null;
  seatNote: string;
  cta: string;
  ctaHref: string;
  featured: boolean;
  features: string[];
}

// One product, one ladder (Breno Master Documentation, ADR-009): a workspace
// starts Solo and grows into a Team and an Organization. Each tier inherits
// everything below it. Prices are unchanged from the previous Individual /
// Team / Business / Enterprise ladder and remain a hypothesis to validate
// (Master Documentation §15 — willingness to pay is unvalidated). Only list
// what the product actually does today.
export const PLANS: PricingPlan[] = [
  {
    id: "solo",
    name: "Solo",
    tagline: "Breno knows you.",
    monthlyUsd: 0,
    annualUsd: 0,
    seatNote: "free",
    cta: "Get started",
    ctaHref: "/register?plan=solo",
    featured: false,
    features: [
      "Library, capture and meetings",
      "Persistent memory — private to you until you share it",
      "Answers grounded in your own knowledge, with sources",
      "Commitments, reminders and a daily briefing",
      "MCP access — use your memory from Claude, Cursor and other clients",
      "Invite people whenever you're ready",
    ],
  },
  {
    id: "team",
    name: "Team",
    tagline: "Breno knows your work.",
    monthlyUsd: 19,
    annualUsd: 15,
    seatNote: "per user / month",
    cta: "Start a team",
    ctaHref: "/register?plan=team",
    featured: false,
    features: [
      "Everything in Solo, shared across your workspace",
      "Shared workspace memory alongside private memory",
      "Roles: owner, admin, member, viewer",
      "Agents, workflows and human-approved actions",
      "Connectors (Slack, Google Drive, Notion and more)",
      "Audit log",
    ],
  },
  {
    id: "organization",
    name: "Organization",
    tagline: "Breno knows how your organization works.",
    monthlyUsd: 45,
    annualUsd: 37,
    seatNote: "per user / month",
    cta: "Start an organization",
    ctaHref: "/register?plan=organization",
    featured: true,
    features: [
      "Everything in Team",
      "Sensitivity labels and governance policies",
      "Single sign-on (OIDC) and SCIM provisioning",
      "Audit export and compliance tools (export, erase)",
      "API keys and plugins",
      "Priority support",
    ],
  },
  {
    id: "enterprise",
    name: "Enterprise",
    tagline: "For regulated and large deployments.",
    monthlyUsd: null,
    annualUsd: null,
    seatNote: "custom pricing",
    cta: "Contact sales",
    ctaHref: "mailto:sales@breno.ai",
    featured: false,
    features: [
      "Everything in Organization",
      "Private cloud or on-premises deployment options",
      "Dedicated support and SLA",
      "Custom integrations and contract terms",
    ],
  },
];
