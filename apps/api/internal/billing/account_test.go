package billing

import (
	"archive/zip"
	"bytes"
	"context"
	"errors"
	"strings"
	"testing"
	"time"
)

func TestInvoicePDFIsAWellFormedPDF(t *testing.T) {
	pdf := InvoicePDF(&Invoice{Number: "BRN-202610-ABCD1234", Date: time.Unix(1_790_000_000, 0), Credits: 2000, Currency: "usd", AmountMinor: 2000, Provider: "stripe"}, "Acme (HQ)")
	s := string(pdf)
	if !strings.HasPrefix(s, "%PDF-1.4") || !strings.HasSuffix(s, "%%EOF\n") {
		t.Fatal("missing PDF header or trailer")
	}
	if !strings.Contains(s, `Acme \(HQ\)`) || !strings.Contains(s, "$20.00") {
		t.Fatal("receipt text missing or unescaped")
	}
}

func TestInvoicesUsageAndAutoTopUpAgainstPostgres(t *testing.T) {
	svc, _, orgID := setupWallet(t)
	ctx := context.Background()
	if err := svc.Purchase(ctx, orgID, 2000, "stripe_evt_inv", "stripe", "usd", 2000); err != nil {
		t.Fatal(err)
	}
	if err := svc.Debit(ctx, orgID, 5, "answer_00000000-0000-0000-0000-000000000001", "answer delivered"); err != nil {
		t.Fatal(err)
	}
	from, to := time.Now().AddDate(0, 0, -1), time.Now().AddDate(0, 0, 1)
	list, err := svc.Invoices(ctx, orgID, from, to)
	if err != nil || len(list) != 1 || list[0].Credits != 2000 {
		t.Fatalf("invoices: %v %+v", err, list)
	}
	data, n, err := svc.InvoicesZip(ctx, orgID, from, to)
	if err != nil || n != 1 {
		t.Fatalf("zip: %v %d", err, n)
	}
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil || len(zr.File) != 1 {
		t.Fatalf("zip contents: %v", err)
	}
	u, err := svc.Usage(ctx, orgID, from, to)
	if err != nil {
		t.Fatal(err)
	}
	if u.Total != 5 || len(u.ByCategory) != 1 || u.ByCategory[0].Label != "Chat answers" {
		t.Fatalf("usage: %+v", u)
	}

	if _, err := svc.SaveAutoTopUp(ctx, orgID, true, 100, "usd-20"); !errors.Is(err, ErrNeedsCard) {
		t.Fatalf("enabling without a card must fail, got %v", err)
	}
	if err := svc.SaveCard(ctx, orgID, "cus_1", "pm_1", "visa •••• 4242"); err != nil {
		t.Fatal(err)
	}
	st, err := svc.SaveAutoTopUp(ctx, orgID, true, 100, "usd-20")
	if err != nil || !st.AutoTopUpEnabled || st.CardLabel == "" {
		t.Fatalf("auto top-up: %v %+v", err, st)
	}
	if _, err := svc.SaveAutoTopUp(ctx, orgID, true, 100, "ngn-1"); !errors.Is(err, ErrUSDOnly) {
		t.Fatal("NGN packs can't auto top-up")
	}
}
