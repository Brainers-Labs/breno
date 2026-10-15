package billing

// Pack is a purchasable coin bundle. 1 coin = US$0.01 (ADR-014); USD packs
// go through Stripe, the NGN pack through Paystack — Stripe doesn't reliably
// process Nigerian cards, which is the whole reason a second rail exists
// (ADR-014, Nigeria addendum).
type Pack struct {
	ID       string `json:"id"`
	Coins    int64  `json:"coins"`
	Currency string `json:"currency"` // usd | ngn
	// AmountMinor is the sticker price before tax, in the currency's minor
	// unit (cents for usd, kobo for ngn) — see WithVAT for what's actually
	// charged.
	AmountMinor int64 `json:"amount_minor"`
}

// USDPacks mirror ADR-014's linear $5/$20/$50/$100 packs (500/2000/5000/
// 10000 coins at 1 coin = $0.01).
var USDPacks = []Pack{
	{ID: "usd-5", Coins: 500, Currency: "usd", AmountMinor: 500},
	{ID: "usd-20", Coins: 2000, Currency: "usd", AmountMinor: 2000},
	{ID: "usd-50", Coins: 5000, Currency: "usd", AmountMinor: 5000},
	{ID: "usd-100", Coins: 10000, Currency: "usd", AmountMinor: 10000},
}

// NGNPacks are priced at Nigeria's PPP-adjusted "Tier 3" discount (~50%
// off, the norm cited across SaaS PPP-pricing research for Nigeria) rather
// than a raw FX conversion of the USD packs — a straight conversion of $5 at
// ~₦1,400/$1 lands near ₦7,000; these price it as a genuinely cheaper local
// product instead, the way ChatGPT Go undercuts ChatGPT Plus rather than
// just converting its price. VAT is not baked in here — see WithVAT.
var NGNPacks = []Pack{
	{ID: "ngn-1", Coins: 500, Currency: "ngn", AmountMinor: 450_000},     // ₦4,500
	{ID: "ngn-2", Coins: 2000, Currency: "ngn", AmountMinor: 1_600_000},  // ₦16,000
	{ID: "ngn-3", Coins: 5000, Currency: "ngn", AmountMinor: 3_800_000},  // ₦38,000
	{ID: "ngn-4", Coins: 10000, Currency: "ngn", AmountMinor: 7_200_000}, // ₦72,000
}

// NigeriaVATRate is Nigeria's VAT rate on non-resident digital services
// (SaaS named explicitly), enforced by the NRS from 2026-01-01 — the same
// rate OpenAI now adds to Nigerian ChatGPT invoices. Applies only to NGN/
// Paystack checkouts; USD/Stripe packs are unaffected.
const NigeriaVATRate = 0.075

// WithVAT is what a pack actually charges, in its currency's minor unit —
// the sticker price plus VAT for NGN packs (shown as its own line at
// checkout, never silently folded in), unchanged for USD packs.
func (p Pack) WithVAT() int64 {
	if p.Currency != "ngn" {
		return p.AmountMinor
	}
	return p.AmountMinor + int64(float64(p.AmountMinor)*NigeriaVATRate+0.5)
}

// FindPack looks up a pack by ID across both currencies.
func FindPack(id string) (Pack, bool) {
	for _, p := range USDPacks {
		if p.ID == id {
			return p, true
		}
	}
	for _, p := range NGNPacks {
		if p.ID == id {
			return p, true
		}
	}
	return Pack{}, false
}
