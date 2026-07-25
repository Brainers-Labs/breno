"use client";

import { useEffect, useState } from "react";
import { motion } from "framer-motion";
import { Check, ArrowRight, ChevronDown } from "lucide-react";
import { Reveal } from "../ui/Reveal";
import { PLANS } from "@/lib/pricing/plans";
import { resolveCurrency, formatLocalPrice, type CurrencyInfo } from "@/lib/pricing/currency";

const EASE = [0.22, 1, 0.36, 1] as const;

// A short manual-override list — geo-detection can be wrong (VPNs, corporate
// proxies), so visitors can always pick their own country instead of trusting
// the auto-detected one silently.
const COUNTRY_OPTIONS: { code: string; label: string }[] = [
  { code: "US", label: "United States (USD)" },
  { code: "GB", label: "United Kingdom (GBP)" },
  { code: "EU", label: "Eurozone (EUR)" },
  { code: "CA", label: "Canada (CAD)" },
  { code: "AU", label: "Australia (AUD)" },
  { code: "IN", label: "India (INR)" },
  { code: "NG", label: "Nigeria (NGN — 23% off)" },
  { code: "ZA", label: "South Africa (ZAR)" },
  { code: "KE", label: "Kenya (KES)" },
  { code: "GH", label: "Ghana (GHS)" },
  { code: "BR", label: "Brazil (BRL)" },
  { code: "AE", label: "UAE (AED)" },
  { code: "SG", label: "Singapore (SGD)" },
  { code: "JP", label: "Japan (JPY)" },
];

export function PricingPlans() {
  const [billing, setBilling] = useState<"monthly" | "annual">("monthly");
  const [currency, setCurrency] = useState<CurrencyInfo>(resolveCurrency("US"));
  const [autoDetected, setAutoDetected] = useState(false);

  useEffect(() => {
    let cancelled = false;
    fetch("/api/geo")
      .then((r) => (r.ok ? r.json() : null))
      .then((info: CurrencyInfo | null) => {
        if (!cancelled && info) {
          setCurrency(info);
          setAutoDetected(true);
        }
      })
      .catch(() => {
        // Keep the USD default — the page must work with no geo data at all.
      });
    return () => {
      cancelled = true;
    };
  }, []);

  return (
    <section className="relative overflow-hidden py-24 sm:py-32">
      <div className="pointer-events-none absolute left-1/2 top-0 h-px w-full max-w-4xl -translate-x-1/2 hairline-gradient" />

      <div className="relative mx-auto max-w-7xl px-6 lg:px-10">
        {/* Billing toggle + currency picker */}
        <Reveal className="flex flex-col items-center gap-4 sm:flex-row sm:justify-center" y={15}>
          <div className="flex items-center gap-1 rounded-full border border-white/10 bg-white/[0.03] p-1">
            {(["monthly", "annual"] as const).map((period) => (
              <button
                key={period}
                onClick={() => setBilling(period)}
                className={`relative rounded-full px-5 py-2 text-xs font-semibold capitalize transition-colors ${
                  billing === period ? "text-white" : "text-text-muted hover:text-white/80"
                }`}
              >
                {billing === period && (
                  <motion.span
                    layoutId="billing-pill"
                    className="absolute inset-0 -z-10 rounded-full bg-gradient-to-r from-violet/80 to-electric/80"
                    transition={{ type: "spring", stiffness: 320, damping: 30 }}
                  />
                )}
                {period === "annual" ? "Annual — save ~20%" : "Monthly"}
              </button>
            ))}
          </div>

          <div className="relative">
            <select
              value={currency.country}
              onChange={(e) => {
                setCurrency(resolveCurrency(e.target.value));
                setAutoDetected(false);
              }}
              className="appearance-none rounded-full border border-white/10 bg-white/[0.03] py-2 pl-4 pr-9 text-xs font-medium text-white/80 outline-none transition-colors hover:border-white/20 focus:border-[#6366F1]/50"
            >
              {COUNTRY_OPTIONS.map((c) => (
                <option key={c.code} value={c.code} className="bg-[#0A0A0F] text-white">
                  {c.label}
                </option>
              ))}
            </select>
            <ChevronDown size={13} className="pointer-events-none absolute right-3.5 top-1/2 -translate-y-1/2 text-text-muted" />
          </div>
        </Reveal>

        {currency.discountPct > 0 && (
          <p className="mt-4 text-center text-xs font-medium text-success">
            🇳🇬 {currency.discountPct}% Nigeria discount applied automatically{autoDetected ? " (detected from your location)" : ""}
          </p>
        )}

        <Reveal className="mt-14" y={40}>
          <div className="grid gap-6 lg:grid-cols-4">
            {PLANS.map((plan, i) => {
              const usd = billing === "monthly" ? plan.monthlyUsd : plan.annualUsd;
              return (
                <motion.div
                  key={plan.id}
                  initial={{ opacity: 0, y: 24, filter: "blur(6px)" }}
                  whileInView={{ opacity: 1, y: 0, filter: "blur(0px)" }}
                  viewport={{ once: true }}
                  transition={{ duration: 0.7, delay: i * 0.1, ease: EASE }}
                  className={`relative flex flex-col rounded-3xl border p-7 transition-all duration-500 hover:-translate-y-1 ${
                    plan.featured
                      ? "border-accent/40 bg-gradient-to-b from-accent/8 to-transparent shadow-[0_0_50px_rgba(59,130,246,0.12)]"
                      : "border-edge glass"
                  }`}
                >
                  {plan.featured && (
                    <div className="absolute -top-3 left-1/2 -translate-x-1/2">
                      <span className="electric-gradient rounded-full px-4 py-1 text-[10px] font-semibold uppercase tracking-[0.15em] text-white">
                        Most Popular
                      </span>
                    </div>
                  )}

                  <h3 className="text-xl font-semibold text-white">{plan.name}</h3>
                  <p className="mt-1 text-sm text-text-muted">{plan.tagline}</p>

                  <div className="mt-5">
                    {usd === null ? (
                      <p className="text-3xl font-bold tracking-tight text-white">Custom</p>
                    ) : usd === 0 ? (
                      <p className="text-3xl font-bold tracking-tight text-white">Free</p>
                    ) : (
                      <p className="flex items-baseline gap-1 text-3xl font-bold tracking-tight text-white">
                        {currency.symbol}
                        {formatLocalPrice(usd, currency)}
                        <span className="text-sm font-medium text-text-muted">/{currency.currencyCode !== "USD" ? "mo" : "user/mo"}</span>
                      </p>
                    )}
                    <p className="mt-1 text-xs text-text-muted">{plan.seatNote}</p>
                  </div>

                  <ul className="mt-6 flex-1 space-y-3">
                    {plan.features.map((f) => (
                      <li key={f} className="flex items-start gap-2.5 text-sm text-text-secondary">
                        <Check size={14} className="mt-0.5 shrink-0 text-success" />
                        {f}
                      </li>
                    ))}
                  </ul>

                  <a
                    href={plan.ctaHref}
                    data-cursor="hover"
                    className={`mt-8 inline-flex items-center justify-center gap-2 rounded-xl py-3 text-sm font-semibold transition-all duration-300 ${
                      plan.featured
                        ? "electric-gradient text-white shadow-[0_0_30px_rgba(61,123,255,0.3)] hover:shadow-[0_0_45px_rgba(61,123,255,0.45)]"
                        : "glass border border-edge text-white hover:border-edge-strong"
                    }`}
                  >
                    {plan.cta}
                    <ArrowRight size={14} />
                  </a>
                </motion.div>
              );
            })}
          </div>
        </Reveal>

        <p className="mt-8 text-center text-xs text-text-muted">
          Prices shown in your local currency are an estimate for convenience — billing is processed in USD.
          {" "}<a href="mailto:sales@arvix.ai" className="underline decoration-white/20 underline-offset-2 hover:text-white">Questions about a plan?</a>
        </p>
      </div>
    </section>
  );
}
