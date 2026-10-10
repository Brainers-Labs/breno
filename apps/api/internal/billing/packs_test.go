package billing

import "testing"

func TestWithVATAppliesOnlyToNGN(t *testing.T) {
	usd, _ := FindPack("usd-5")
	if usd.WithVAT() != usd.AmountMinor {
		t.Errorf("USD packs must not have VAT added, got %d want %d", usd.WithVAT(), usd.AmountMinor)
	}

	ngn, _ := FindPack("ngn-1")
	want := ngn.AmountMinor + int64(float64(ngn.AmountMinor)*0.075+0.5)
	if ngn.WithVAT() != want {
		t.Errorf("WithVAT() = %d, want %d (sticker price + 7.5%% VAT)", ngn.WithVAT(), want)
	}
	if ngn.WithVAT() <= ngn.AmountMinor {
		t.Fatal("VAT must actually increase the charged amount")
	}
}

func TestFindPackAcrossBothCurrencies(t *testing.T) {
	if _, ok := FindPack("usd-20"); !ok {
		t.Error("expected to find a USD pack")
	}
	if _, ok := FindPack("ngn-2"); !ok {
		t.Error("expected to find an NGN pack")
	}
	if _, ok := FindPack("does-not-exist"); ok {
		t.Error("expected an unknown pack id to not be found")
	}
}

func TestNGNPacksAreDiscountedNotJustConverted(t *testing.T) {
	// The Nigeria addendum's whole point: a Naira pack must not be a raw FX
	// conversion of the matching USD pack. At any plausible naira rate
	// (₦1,300–1,500/$1 through 2026), a straight conversion of the $5 pack
	// would land well above ₦6,000 — this pins that ngn-1 is priced as a
	// genuinely cheaper product, not a currency-converted one.
	usd5, _ := FindPack("usd-5")
	ngn1, _ := FindPack("ngn-1")
	if usd5.Coins != ngn1.Coins {
		t.Fatalf("expected the discounted pack to match usd-5's coin amount for a fair comparison, got %d vs %d", ngn1.Coins, usd5.Coins)
	}
	const plausibleLowRate = 1300                        // naira per dollar
	rawConversion := usd5.AmountMinor * plausibleLowRate // cents * rate ≈ kobo-equivalent order of magnitude
	if ngn1.AmountMinor >= rawConversion {
		t.Errorf("ngn-1 (%d kobo) is not meaningfully discounted vs a raw FX conversion of usd-5 (%d)", ngn1.AmountMinor, rawConversion)
	}
}
