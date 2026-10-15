import type { Metadata } from "next";

import PricingMotion from "@/components/pricing/PricingMotion";
import PackPicker, { type PackView } from "@/components/pricing/PackPicker";
import SectionNav from "@/components/pricing/SectionNav";
import WaveRibbon from "@/components/pricing/WaveRibbon";
import { APP_URL, CONTACT_EMAIL } from "@/lib/site";
import "@/components/pricing/pricing.css";

export const metadata: Metadata = {
  title: "Pricing",
  description:
    "Breno is paid for with coins, not a subscription or a seat. Packs in naira through Paystack, what each operation spends, and everything that stays free.",
};

/**
 * `/pricing`.
 *
 * Every number here is the one the billing code charges
 * (`apps/api/internal/billing/packs.go` for the packs and the VAT rule,
 * `apps/api/internal/application/platform/platform_service.go` for the starter
 * grant), so the page cannot promise a price the product will not take. VAT is
 * computed here the way `Pack.WithVAT` computes it: 7.5%, rounded to the
 * nearest kobo, naira rail only.
 *
 * The layout follows the pattern of a payments company's pricing page: a title,
 * two cards floating over a moving ribbon (the standard price, and the arrangements
 * that are not a price list), a pill that jumps between sections, the packs, a
 * grid of what is included, and the questions. It is built in this site's own
 * tokens and gradient. There are no customer logos, quotes or certifications,
 * because the repository backs none of them.
 */

/**
 * Dollar packs are bought through Stripe. Until Stripe is configured on the API
 * the billing page lists naira packs only, so the public page offers only those
 * too. Set NEXT_PUBLIC_USD_PACKS=1 on the landing project when Stripe goes live.
 */
const SHOW_USD = process.env.NEXT_PUBLIC_USD_PACKS === "1";

const VAT = 0.075;
const withVat = (minor: number) => minor + Math.round(minor * VAT);

const NGN: PackView[] = [
  { id: "ngn-1", coins: 500, amountMinor: 450_000 },
  { id: "ngn-2", coins: 2_000, amountMinor: 1_600_000 },
  { id: "ngn-3", coins: 5_000, amountMinor: 3_800_000 },
  { id: "ngn-4", coins: 10_000, amountMinor: 7_200_000 },
].map((p) => ({ ...p, chargedMinor: withVat(p.amountMinor) }));

const USD: PackView[] = [
  { id: "usd-5", coins: 500, amountMinor: 500 },
  { id: "usd-20", coins: 2_000, amountMinor: 2_000 },
  { id: "usd-50", coins: 5_000, amountMinor: 5_000 },
  { id: "usd-100", coins: 10_000, amountMinor: 10_000 },
].map((p) => ({ ...p, chargedMinor: p.amountMinor }));

const RATES = [
  { what: "Reading, searching and viewing", cost: "Free", note: "Using what you already own is never charged." },
  { what: "Asking a question", cost: "1 coin", note: "Plus the model's cost above a threshold." },
  { what: "Adding a document", cost: "1 coin / page", note: "Per page started." },
  { what: "Anything else that calls a model", cost: "Cost + margin", note: "Shown before it runs." },
];

const NAV = [
  { id: "packs", label: "Coin packs" },
  { id: "spend", label: "What coins buy" },
  { id: "included", label: "Included" },
  { id: "faq", label: "FAQs" },
];

const Arrow = () => (
  <svg viewBox="0 0 16 16" width="12" height="12" fill="none" stroke="currentColor" strokeWidth="1.8" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true">
    <path d="m6 3 5 5-5 5" />
  </svg>
);

const Tick = () => (
  <svg viewBox="0 0 16 16" width="16" height="16" aria-hidden="true">
    <circle cx="8" cy="8" r="8" fill="currentColor" opacity="0.14" />
    <path d="m4.8 8.3 2.1 2.1 4.3-4.8" fill="none" stroke="currentColor" strokeWidth="1.6" strokeLinecap="round" strokeLinejoin="round" />
  </svg>
);

/** A small gradient tile carrying a line icon, for the "included" grid. */
const Icon = ({ children, tone }: { children: React.ReactNode; tone: "a" | "b" | "c" }) => (
  <span className={`pr-icon pr-icon--${tone}`} aria-hidden="true">
    <svg viewBox="0 0 24 24" width="22" height="22" fill="none" stroke="currentColor" strokeWidth="1.7" strokeLinecap="round" strokeLinejoin="round">
      {children}
    </svg>
  </span>
);

const INCLUDED: { title: string; tone: "a" | "b" | "c"; icon: React.ReactNode; items: string[] }[] = [
  {
    title: "Capture from anywhere",
    tone: "a",
    icon: <path d="M12 4v10m0 0-4-4m4 4 4-4M5 19h14" />,
    items: ["Files, notes, links, voice and photos", "Import from Obsidian and Notion", "Connect the tools you already use", "Meetings turned into minutes"],
  },
  {
    title: "Answers with sources",
    tone: "b",
    icon: <path d="M5 6h14M5 12h9M5 18h6M17 14l2 2 3-4" />,
    items: ["Numbered citations you can open", "Says so when the evidence is missing", "Search across everything you keep", "Reading and searching stay free"],
  },
  {
    title: "Decisions on the record",
    tone: "c",
    icon: <path d="M4 5h16v10H9l-5 4V5Zm5 4h6" />,
    items: ["Who decided, when, and why", "The decision tied to what it rested on", "The graph as it stood on any date"],
  },
  {
    title: "Access you can prove",
    tone: "a",
    icon: <path d="M12 3 5 6v5c0 4.4 2.9 8.3 7 10 4.1-1.7 7-5.6 7-10V6l-7-3Zm-2.5 9 2 2 3.5-4" />,
    items: ["One rule governs every read", "No model ever decides access", "An audit trail the database keeps append-only"],
  },
  {
    title: "Take it with you",
    tone: "b",
    icon: <path d="M12 20V10m0 0-4 4m4-4 4 4M5 5h14" />,
    items: ["Export everything as an open archive", "Import it back, or into another tool", "Self-host on your own infrastructure", "Your knowledge stays with you"],
  },
  {
    title: "A wallet, not a meter",
    tone: "c",
    icon: <path d="M4 7h15a1 1 0 0 1 1 1v10a1 1 0 0 1-1 1H5a1 1 0 0 1-1-1V7Zm0 0 2-3h10v3m4 6h-3" />,
    items: ["100 coins on every new workspace", "Coins never expire", "Balance, ledger and usage in one place", "Invoices and receipts"],
  },
  {
    title: "Pay the way you pay",
    tone: "a",
    icon: <path d="M3 8h18M3 8v9a1 1 0 0 0 1 1h16a1 1 0 0 0 1-1V8M3 8l2-3h14l2 3M7 14h4" />,
    items: ["Naira through Paystack", ...(SHOW_USD ? ["Dollars by card"] : []), "VAT shown as its own line", "Refunds where the law requires"],
  },
  {
    title: "Teams",
    tone: "b",
    icon: <path d="M8 11a3 3 0 1 0 0-6 3 3 0 0 0 0 6Zm8 0a3 3 0 1 0 0-6 3 3 0 0 0 0 6ZM2 19c.5-3 3-5 6-5s5.5 2 6 5m2-5c2.7 0 5 1.8 6 5" />,
    items: ["Every member draws on one workspace wallet", "No seats to count or reassign", "Only the owner can buy coins"],
  },
];

const FAQ = [
  {
    q: "Is there a free plan?",
    a: "There is a free grant rather than a free tier: 100 coins when a workspace is created, with no card and no expiry. After that, reading, searching and viewing stay free, so a workspace that only reads what it already holds costs nothing.",
  },
  {
    q: "What happens when the coins run out?",
    a: "The operations that cost something stop, with a clear message and a link to top up. Everything free keeps working. A request the wallet cannot cover is refused before it starts, so nothing is charged retroactively.",
  },
  {
    q: "Why is naira priced differently from dollars?",
    a: "International card processing for Nigerian cards is unreliable, so naira has its own rail, Paystack, and its own price. A straight conversion of US$5 lands near ₦7,000; the naira packs are priced as a cheaper product instead. VAT of 7.5% is added as its own line at checkout, on the naira rail only.",
  },
  {
    q: "Can I self-host instead?",
    a: "Yes. Breno can run on your own infrastructure, and an instance you operate pays only for the model provider it is configured with, or nothing at all with a model on your own hardware.",
  },
  {
    q: "Can prices change?",
    a: "Yes, and the rate card is expected to be tuned once there is real cost data behind it. A change applies to what you buy or spend after it takes effect. Coins already in a wallet keep the value they were bought at.",
  },
  {
    q: "Can coins be refunded?",
    a: "Coins are a prepaid credit for using the service, not a currency or a deposit, and they do not move between workspaces. Purchases are refundable where the law requires it and where the coins have not been spent. See the terms, or write to us.",
  },
];

export default function PricingPage() {
  return (
    <div className="pr" data-motion="pre">
      <PricingMotion />
      <noscript>
        <style>{".pr [data-rv]{opacity:1!important;transform:none!important;filter:none!important}"}</style>
      </noscript>
      {/* ---- hero: the title, and two cards floating over a moving ribbon ---- */}
      <section className="pr-hero">
        <div className="pr-hero__wave" aria-hidden="true">
          <WaveRibbon />
        </div>
        <div className="pr-wrap">
          <h1 className="pr-title" data-rv="up">
            Pricing built for teams
            <br />
            of every size.
          </h1>

          <div className="pr-cards" data-rv-group>
            <article className="pr-card pr-card--std" data-rv="up" data-scrub>
              <div className="pr-card__copy">
                <h2>Standard</h2>
                <p>
                  Pay with coins, only for what costs something to run. No seats, no subscription, no setup fee.
                  Coins never expire.
                </p>
                <a className="pr-btn pr-btn--solid" href={`${APP_URL}/register`}>
                  Get started <Arrow />
                </a>
              </div>
              <div className="pr-card__rate">
                <p className="pr-card__big">100 coins free</p>
                <p className="pr-card__small">on every new workspace,</p>
                <p className="pr-card__small">then from ₦4,500 for 500 coins</p>
              </div>
            </article>

            <article className="pr-card pr-card--custom" data-theme="dark" data-rv="up" data-scrub>
              <div className="pr-card__copy">
                <h2>Teams and self-hosting</h2>
                <p>Run Breno on your own infrastructure, or tell us what your team needs and we will say what is possible.</p>
                <a className="pr-btn pr-btn--cyan" href="/contact">
                  Contact us <Arrow />
                </a>
              </div>
              <ul className="pr-tiles">
                <li>Self-hosted</li>
                <li>Invoices and receipts</li>
                <li>Export everything</li>
                <li>Security questions</li>
              </ul>
            </article>
          </div>
        </div>
      </section>

      <div className="pr-pillbar">
        <SectionNav items={NAV} />
      </div>

      {/* ---- packs ---- */}
      <section className="pr-sec" id="packs" style={{ paddingTop: "clamp(88px, 10vw, 128px)" }}>
        <div className="pr-wrap">
          <h2 className="pr-h2" data-rv="up">Coin packs</h2>
          <p className="pr-sub" data-rv="up">Buy what you need and spend it down. One coin is one US cent; a question costs one coin.</p>
          <PackPicker ngn={NGN} usd={USD} appUrl={APP_URL} showUsd={SHOW_USD} />
        </div>
      </section>

      {/* ---- what a coin buys ---- */}
      <section className="pr-sec pr-sec--tint" id="spend">
        <div className="pr-wrap">
          <h2 className="pr-h2" data-rv="up">What coins buy</h2>
          <p className="pr-sub" data-rv="up">
            Reading is free. Only the work that spends a model call is charged, and the wallet is checked before it runs.
          </p>
          <ul className="pr-rates" data-rv-group>
            {RATES.map((r) => (
              <li key={r.what} data-rv="up">
                <p className="pr-rates__what">{r.what}</p>
                <p className="pr-rates__cost">{r.cost}</p>
                <p className="pr-rates__note">{r.note}</p>
              </li>
            ))}
          </ul>
        </div>
      </section>

      {/* ---- included ---- */}
      <section className="pr-sec" id="included">
        <div className="pr-wrap">
          <h2 className="pr-h2" data-rv="up">Included in every workspace:</h2>
          <div className="pr-grid" data-rv-group>
            {INCLUDED.map((g) => (
              <section className="pr-group" key={g.title} data-rv="up" data-scrub>
                <Icon tone={g.tone}>{g.icon}</Icon>
                <h3>{g.title}</h3>
                <ul>
                  {g.items.map((it) => (
                    <li key={it}>
                      <Tick />
                      <span>{it}</span>
                    </li>
                  ))}
                </ul>
              </section>
            ))}
          </div>
        </div>
      </section>

      {/* ---- faq ---- */}
      <section className="pr-sec pr-sec--tint" id="faq">
        <div className="pr-wrap pr-faq">
          <h2 className="pr-h2" data-rv="up">Questions</h2>
          <div className="pr-faq__list" data-rv="up">
            {FAQ.map((f) => (
              <details key={f.q}>
                <summary>{f.q}</summary>
                <p>{f.a}</p>
              </details>
            ))}
          </div>
        </div>
      </section>

      <section className="pr-end">
        <div className="pr-wrap">
          <h2 className="pr-h2" data-rv="up">Start with 100 coins on us.</h2>
          <div className="pr-end__actions">
            <a className="pr-btn pr-btn--solid" href={`${APP_URL}/register`}>
              Create your account <Arrow />
            </a>
            <a className="pr-btn pr-btn--link" href={`mailto:${CONTACT_EMAIL}`}>
              {CONTACT_EMAIL} <Arrow />
            </a>
          </div>
        </div>
      </section>
    </div>
  );
}
