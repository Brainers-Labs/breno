export interface PricingPlan {
  id: "individual" | "team" | "business" | "enterprise";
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

// Gating logic (the "math"): each tier inherits everything above it and adds
// the features below. Individual is single-player and free because it has no
// team-coordination surface at all (no dashboard, no roles — see PRODUCT.md).
// Team unlocks the org shell. Business adds the controls a growing org's IT/
// security function actually asks for (SSO, full audit, API access, custom
// connectors). Enterprise is everything Business has plus deployment control
// and contractual guarantees only a dedicated infra/support org can offer.
export const PLANS: PricingPlan[] = [
  {
    id: "individual",
    name: "Individual",
    tagline: "A second brain for one person.",
    monthlyUsd: 0,
    annualUsd: 0,
    seatNote: "free forever",
    cta: "Get Started",
    ctaHref: "/register",
    featured: false,
    features: [
      "Personal Library, Capture & Meetings",
      "Six-layer Memory (working, long-term, decision & more)",
      "AI Assistant grounded in your own knowledge",
      "Augmented browsing — live web search when your own knowledge isn't enough",
      "MCP AI Access — connect Claude, Cursor & other clients",
      "Up to 500 documents",
      "Community support",
    ],
  },
  {
    id: "team",
    name: "Team",
    tagline: "Bring your whole team's knowledge together.",
    monthlyUsd: 19,
    annualUsd: 15,
    seatNote: "per user / month",
    cta: "Start Team trial",
    ctaHref: "/register",
    featured: false,
    features: [
      "Everything in Individual, for the whole org",
      "Organization Dashboard, Decision Queue & Activity Feed",
      "Agents & Workflows",
      "Standard connectors (Slack, Drive, Notion & more)",
      "Basic roles (Admin / Member)",
      "Audit log — 30-day retention",
      "Email support",
    ],
  },
  {
    id: "business",
    name: "Business",
    tagline: "Governance and scale for growing organizations.",
    monthlyUsd: 45,
    annualUsd: 37,
    seatNote: "per user / month",
    cta: "Start Business trial",
    ctaHref: "/register",
    featured: true,
    features: [
      "Everything in Team",
      "Single sign-on (SAML / OIDC)",
      "Custom roles & fine-grained permissions",
      "Full audit trail, unlimited retention + CSV export",
      "API keys & programmatic access",
      "Plugin Platform — custom connectors, BYOM",
      "Priority support",
    ],
  },
  {
    id: "enterprise",
    name: "Enterprise",
    tagline: "For regulated industries and global deployments.",
    monthlyUsd: null,
    annualUsd: null,
    seatNote: "custom pricing",
    cta: "Contact Sales",
    ctaHref: "mailto:sales@arvix.ai",
    featured: false,
    features: [
      "Everything in Business",
      "On-premises / private cloud deployment",
      "Dedicated support & SLA guarantee",
      "Compliance certification (SOC 2, HIPAA on request)",
      "Custom integrations & contract terms",
      "Unlimited usage",
    ],
  },
];
