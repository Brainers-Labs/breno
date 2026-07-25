// Static, periodically-updated USD conversion table for *display only* — the
// actual charge always runs in USD through the payment processor. This is a
// deliberate tradeoff: a live FX API would need a paid key we don't have and
// a request-time network dependency on the pricing page; a small hardcoded
// table is good enough for "here's roughly what that costs where you are."
export interface CurrencyInfo {
  country: string;
  currencyCode: string;
  symbol: string;
  rate: number; // 1 USD = `rate` units of this currency
  /** Percentage knocked off the converted price for this country, if any. */
  discountPct: number;
}

const DEFAULT_CURRENCY: CurrencyInfo = {
  country: "US",
  currencyCode: "USD",
  symbol: "$",
  rate: 1,
  discountPct: 0,
};

// Approximate rates — update periodically. Countries not listed fall back to USD.
const TABLE: Record<string, Omit<CurrencyInfo, "country">> = {
  US: { currencyCode: "USD", symbol: "$", rate: 1, discountPct: 0 },
  GB: { currencyCode: "GBP", symbol: "£", rate: 0.79, discountPct: 0 },
  EU: { currencyCode: "EUR", symbol: "€", rate: 0.92, discountPct: 0 },
  DE: { currencyCode: "EUR", symbol: "€", rate: 0.92, discountPct: 0 },
  FR: { currencyCode: "EUR", symbol: "€", rate: 0.92, discountPct: 0 },
  ES: { currencyCode: "EUR", symbol: "€", rate: 0.92, discountPct: 0 },
  IT: { currencyCode: "EUR", symbol: "€", rate: 0.92, discountPct: 0 },
  NL: { currencyCode: "EUR", symbol: "€", rate: 0.92, discountPct: 0 },
  IE: { currencyCode: "EUR", symbol: "€", rate: 0.92, discountPct: 0 },
  CA: { currencyCode: "CAD", symbol: "CA$", rate: 1.37, discountPct: 0 },
  AU: { currencyCode: "AUD", symbol: "AU$", rate: 1.52, discountPct: 0 },
  NZ: { currencyCode: "NZD", symbol: "NZ$", rate: 1.65, discountPct: 0 },
  IN: { currencyCode: "INR", symbol: "₹", rate: 87, discountPct: 0 },
  ZA: { currencyCode: "ZAR", symbol: "R", rate: 18.3, discountPct: 0 },
  KE: { currencyCode: "KES", symbol: "KSh", rate: 129, discountPct: 0 },
  GH: { currencyCode: "GHS", symbol: "GH₵", rate: 15.6, discountPct: 0 },
  EG: { currencyCode: "EGP", symbol: "E£", rate: 49, discountPct: 0 },
  BR: { currencyCode: "BRL", symbol: "R$", rate: 5.7, discountPct: 0 },
  MX: { currencyCode: "MXN", symbol: "MX$", rate: 18.9, discountPct: 0 },
  AE: { currencyCode: "AED", symbol: "AED", rate: 3.67, discountPct: 0 },
  SA: { currencyCode: "SAR", symbol: "SAR", rate: 3.75, discountPct: 0 },
  SG: { currencyCode: "SGD", symbol: "S$", rate: 1.34, discountPct: 0 },
  JP: { currencyCode: "JPY", symbol: "¥", rate: 155, discountPct: 0 },
  // Special case, explicitly requested: 23% off the NGN-converted price.
  NG: { currencyCode: "NGN", symbol: "₦", rate: 1540, discountPct: 23 },
};

const EU_COUNTRIES = new Set([
  "DE", "FR", "ES", "IT", "NL", "IE", "PT", "BE", "AT", "FI", "GR", "LU",
]);

export function resolveCurrency(rawCountry: string | null | undefined): CurrencyInfo {
  const country = (rawCountry || "US").toUpperCase();
  const key = EU_COUNTRIES.has(country) ? country : country;
  const entry = TABLE[key];
  if (!entry) return { ...DEFAULT_CURRENCY, country };
  return { ...entry, country };
}

/** Converts a USD amount and applies any country-specific discount, formatted for display. */
export function formatLocalPrice(usd: number, info: CurrencyInfo): string {
  if (usd === 0) return "0";
  const discounted = usd * (1 - info.discountPct / 100);
  const converted = discounted * info.rate;
  // Currencies with large unit counts read better rounded to a clean step.
  const step = info.rate >= 50 ? 100 : info.rate >= 5 ? 10 : 1;
  const rounded = Math.round(converted / step) * step;
  return rounded.toLocaleString("en-US");
}
