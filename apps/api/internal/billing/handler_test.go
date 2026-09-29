package billing

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha512"
	"encoding/hex"
	"encoding/json"
	"net/http/httptest"
	"testing"

	"company-brain/api/internal/shared/types"

	"github.com/google/uuid"
)

type fakeRoles struct{ role string }

func (f fakeRoles) MemberRole(ctx context.Context, userID, workspaceID uuid.UUID) (string, error) {
	return f.role, nil
}

func TestHandlerWallet_Unauthorized(t *testing.T) {
	svc, _, _ := setupWallet(t)
	h := NewHandler(svc, fakeRoles{role: "owner"}, NewStripeProvider("", "", "", ""), NewPaystackProvider("", ""), nil)
	req := httptest.NewRequest("GET", "/billing/wallet", nil)
	w := httptest.NewRecorder()
	h.Wallet(w, req)
	if w.Code != 401 {
		t.Fatalf("expected 401, got %d: %s", w.Code, w.Body.String())
	}
}

func TestHandlerWallet_ReturnsBalanceAndLedger(t *testing.T) {
	svc, _, orgID := setupWallet(t)
	if err := svc.Purchase(context.Background(), orgID, 500, "p1", "stripe", "usd", 500); err != nil {
		t.Fatal(err)
	}
	h := NewHandler(svc, fakeRoles{role: "member"}, NewStripeProvider("", "", "", ""), NewPaystackProvider("", ""), nil)
	req := httptest.NewRequest("GET", "/billing/wallet", nil)
	req = req.WithContext(types.ToContext(req.Context(), &types.RequestContext{Identity: &types.Identity{UserID: uuid.New(), OrganizationID: orgID}}))
	w := httptest.NewRecorder()
	h.Wallet(w, req)
	if w.Code != 200 {
		t.Fatalf("status %d: %s", w.Code, w.Body.String())
	}
	var resp struct {
		Data struct {
			Balance int64         `json:"balance"`
			Ledger  []LedgerEntry `json:"ledger"`
		} `json:"data"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
	if resp.Data.Balance != 500 {
		t.Fatalf("balance = %d", resp.Data.Balance)
	}
	if len(resp.Data.Ledger) != 1 {
		t.Fatalf("expected 1 ledger entry, got %d", len(resp.Data.Ledger))
	}
}

func TestHandlerPacks_OnlyListsConfiguredCurrencies(t *testing.T) {
	svc, _, _ := setupWallet(t)

	h := NewHandler(svc, fakeRoles{}, NewStripeProvider("", "", "", ""), NewPaystackProvider("", ""), nil)
	req := httptest.NewRequest("GET", "/billing/packs", nil)
	w := httptest.NewRecorder()
	h.Packs(w, req)
	var resp struct {
		Data []Pack `json:"data"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
	if len(resp.Data) != 0 {
		t.Fatalf("expected no packs with neither provider configured, got %d", len(resp.Data))
	}

	h2 := NewHandler(svc, fakeRoles{}, NewStripeProvider("sk_test", "", "", ""), NewPaystackProvider("", ""), nil)
	w2 := httptest.NewRecorder()
	h2.Packs(w2, req)
	resp.Data = nil
	if err := json.Unmarshal(w2.Body.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
	if len(resp.Data) != len(USDPacks) {
		t.Fatalf("expected exactly the USD packs with only Stripe configured, got %d", len(resp.Data))
	}
}

func TestHandlerCheckout_RequiresOwnerOrAdmin(t *testing.T) {
	svc, _, orgID := setupWallet(t)
	h := NewHandler(svc, fakeRoles{role: "member"}, NewStripeProvider("sk_test", "whsec", "http://s", "http://c"), NewPaystackProvider("", ""), nil)

	body, _ := json.Marshal(checkoutRequest{PackID: "usd-5"})
	req := httptest.NewRequest("POST", "/billing/checkout", bytes.NewReader(body))
	req = req.WithContext(types.ToContext(req.Context(), &types.RequestContext{Identity: &types.Identity{UserID: uuid.New(), OrganizationID: orgID}}))
	w := httptest.NewRecorder()
	h.Checkout(w, req)
	if w.Code != 403 {
		t.Fatalf("expected 403 for a plain member, got %d: %s", w.Code, w.Body.String())
	}
}

func TestHandlerCheckout_UnknownPack(t *testing.T) {
	svc, _, orgID := setupWallet(t)
	h := NewHandler(svc, fakeRoles{role: "owner"}, NewStripeProvider("sk_test", "whsec", "http://s", "http://c"), NewPaystackProvider("", ""), nil)

	body, _ := json.Marshal(checkoutRequest{PackID: "does-not-exist"})
	req := httptest.NewRequest("POST", "/billing/checkout", bytes.NewReader(body))
	req = req.WithContext(types.ToContext(req.Context(), &types.RequestContext{Identity: &types.Identity{UserID: uuid.New(), OrganizationID: orgID}}))
	w := httptest.NewRecorder()
	h.Checkout(w, req)
	if w.Code != 400 {
		t.Fatalf("expected 400, got %d: %s", w.Code, w.Body.String())
	}
}

func TestHandlerCheckout_UnconfiguredCurrencyRefuses(t *testing.T) {
	svc, _, orgID := setupWallet(t)
	// Stripe not configured; only Paystack — a USD checkout must be refused
	// rather than silently attempted.
	h := NewHandler(svc, fakeRoles{role: "owner"}, NewStripeProvider("", "", "", ""), NewPaystackProvider("sk_paystack", "http://cb"), nil)

	body, _ := json.Marshal(checkoutRequest{PackID: "usd-5"})
	req := httptest.NewRequest("POST", "/billing/checkout", bytes.NewReader(body))
	req = req.WithContext(types.ToContext(req.Context(), &types.RequestContext{Identity: &types.Identity{UserID: uuid.New(), OrganizationID: orgID}}))
	w := httptest.NewRecorder()
	h.Checkout(w, req)
	if w.Code != 503 {
		t.Fatalf("expected 503 PAYMENTS_NOT_CONFIGURED, got %d: %s", w.Code, w.Body.String())
	}
}

func TestHandlerStripeWebhook_RejectsBadSignature(t *testing.T) {
	svc, _, _ := setupWallet(t)
	h := NewHandler(svc, fakeRoles{}, NewStripeProvider("sk_test", "whsec_test", "http://s", "http://c"), NewPaystackProvider("", ""), nil)

	req := httptest.NewRequest("POST", "/billing/webhooks/stripe", bytes.NewReader([]byte(`{"type":"checkout.session.completed"}`)))
	req.Header.Set("Stripe-Signature", "t=1,v1=deadbeef")
	w := httptest.NewRecorder()
	h.StripeWebhook(w, req)
	if w.Code != 400 {
		t.Fatalf("expected 400 for a forged signature, got %d: %s", w.Code, w.Body.String())
	}
}

func TestHandlerPaystackWebhook_RejectsBadSignature(t *testing.T) {
	svc, _, _ := setupWallet(t)
	h := NewHandler(svc, fakeRoles{}, NewStripeProvider("", "", "", ""), NewPaystackProvider("sk_paystack", "http://cb"), nil)

	req := httptest.NewRequest("POST", "/billing/webhooks/paystack", bytes.NewReader([]byte(`{"event":"charge.success"}`)))
	req.Header.Set("x-paystack-signature", "not-a-real-signature")
	w := httptest.NewRecorder()
	h.PaystackWebhook(w, req)
	if w.Code != 400 {
		t.Fatalf("expected 400 for a forged signature, got %d: %s", w.Code, w.Body.String())
	}
}

func TestHandlerPaystackWebhook_CreditsWalletOnChargeSuccess(t *testing.T) {
	svc, _, orgID := setupWallet(t)
	paystack := NewPaystackProvider("sk_paystack", "http://cb")
	h := NewHandler(svc, fakeRoles{}, NewStripeProvider("", "", "", ""), paystack, nil)

	pack, _ := FindPack("ngn-1")
	event := PaystackWebhookEvent{Event: "charge.success"}
	event.Data.Reference = "psk_ref_1"
	event.Data.Status = "success"
	event.Data.Amount = pack.WithVAT()
	event.Data.Currency = "NGN"
	event.Data.Metadata = map[string]string{"org_id": orgID.String(), "pack_id": pack.ID}
	body, _ := json.Marshal(event)

	sig := paystackSignature(t, "sk_paystack", body)
	req := httptest.NewRequest("POST", "/billing/webhooks/paystack", bytes.NewReader(body))
	req.Header.Set("x-paystack-signature", sig)
	w := httptest.NewRecorder()
	h.PaystackWebhook(w, req)
	if w.Code != 200 {
		t.Fatalf("status %d: %s", w.Code, w.Body.String())
	}

	balance, err := svc.Balance(context.Background(), orgID)
	if err != nil {
		t.Fatal(err)
	}
	if balance != pack.Coins {
		t.Fatalf("balance = %d, want %d", balance, pack.Coins)
	}
}

func paystackSignature(t *testing.T, secret string, body []byte) string {
	t.Helper()
	mac := hmac.New(sha512.New, []byte(secret))
	mac.Write(body)
	return hex.EncodeToString(mac.Sum(nil))
}
