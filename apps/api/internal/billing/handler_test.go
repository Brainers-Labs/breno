package billing

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha512"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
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

func TestHandlerCheckout_SandboxCannotBuy(t *testing.T) {
	svc, pool, orgID := setupWallet(t)
	// Register the workspace as a demo-access sandbox: a throwaway whose
	// wallet is erased on logout. Whatever the rail or role, checkout must be
	// refused — a real payment for coins that are about to be deleted is a
	// loss for the person who paid it.
	tokenHash := "test-hash-" + orgID.String()
	if _, err := pool.Exec(context.Background(),
		`INSERT INTO demo_access_links (token_hash, label, mode, max_uses, expires_at)
		 VALUES ($1, 'billing-test', 'sandbox', 2, now() + interval '1 day')`, tokenHash); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(context.Background(),
		`INSERT INTO demo_sandboxes (link_id, org_id, user_id)
		 SELECT id, $1, $2 FROM demo_access_links WHERE token_hash = $3`,
		orgID, uuid.New(), tokenHash); err != nil {
		t.Fatal(err)
	}

	blocked, err := svc.SandboxBuyBlocked(context.Background(), orgID)
	if err != nil || !blocked {
		t.Fatalf("expected the sandbox registry to block, got %v (%v)", blocked, err)
	}
	clean, err := svc.SandboxBuyBlocked(context.Background(), uuid.New())
	if err != nil || clean {
		t.Fatalf("an unregistered workspace must not be blocked, got %v (%v)", clean, err)
	}

	h := NewHandler(svc, fakeRoles{role: "owner"}, NewStripeProvider("", "", "", ""), NewPaystackProvider("sk_paystack", "http://cb"), nil)
	body, _ := json.Marshal(checkoutRequest{PackID: "ngn-1"})
	req := httptest.NewRequest("POST", "/billing/checkout", bytes.NewReader(body))
	req = req.WithContext(types.ToContext(req.Context(), &types.RequestContext{Identity: &types.Identity{UserID: uuid.New(), OrganizationID: orgID}}))
	w := httptest.NewRecorder()
	h.Checkout(w, req)
	if w.Code != 403 {
		t.Fatalf("expected 403 for a sandbox workspace, got %d: %s", w.Code, w.Body.String())
	}
	if !bytes.Contains(w.Body.Bytes(), []byte("SANDBOX_WORKSPACE")) {
		t.Fatalf("expected SANDBOX_WORKSPACE, got %s", w.Body.String())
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

func paystackWebhook(t *testing.T, h *Handler, orgID uuid.UUID, packID, status, currency string, amount int64, ref string) *httptest.ResponseRecorder {
	t.Helper()
	event := PaystackWebhookEvent{Event: "charge.success"}
	event.Data.Reference, event.Data.Status, event.Data.Amount, event.Data.Currency = ref, status, amount, currency
	event.Data.Metadata = map[string]string{"org_id": orgID.String(), "pack_id": packID}
	body, _ := json.Marshal(event)
	req := httptest.NewRequest("POST", "/billing/webhooks/paystack", bytes.NewReader(body))
	req.Header.Set("x-paystack-signature", paystackSignature(t, "sk_paystack", body))
	w := httptest.NewRecorder()
	h.PaystackWebhook(w, req)
	return w
}

// A correctly signed webhook is still not proof of payment: the amount must be
// exactly the pack's price plus VAT, the status must be success, and the pack
// must be an NGN one. Each of these would otherwise let a tampered pack_id or
// a short payment buy more than it paid for.
func TestHandlerPaystackWebhook_RefusesPaymentsThatDoNotMatchThePack(t *testing.T) {
	svc, _, orgID := setupWallet(t)
	h := NewHandler(svc, fakeRoles{}, NewStripeProvider("", "", "", ""), NewPaystackProvider("sk_paystack", "http://cb"), nil)
	pack, _ := FindPack("ngn-4")

	cases := []struct {
		name, pack, status, currency string
		amount                       int64
	}{
		{"short payment", "ngn-4", "success", "NGN", pack.WithVAT() - 1},
		{"sticker price without VAT", "ngn-4", "success", "NGN", pack.AmountMinor},
		{"pack swapped for a dearer one", "ngn-4", "success", "NGN", func() int64 { p, _ := FindPack("ngn-1"); return p.WithVAT() }()},
		{"not successful", "ngn-4", "failed", "NGN", pack.WithVAT()},
		{"wrong currency", "ngn-4", "success", "USD", pack.WithVAT()},
		{"usd pack through the naira rail", "usd-5", "success", "NGN", 500},
		{"unknown pack", "nope", "success", "NGN", pack.WithVAT()},
	}
	for i, c := range cases {
		w := paystackWebhook(t, h, orgID, c.pack, c.status, c.currency, c.amount, fmt.Sprintf("bad_%d", i))
		if w.Code != 400 {
			t.Errorf("%s: status %d, want 400: %s", c.name, w.Code, w.Body.String())
		}
	}
	if b, _ := svc.Balance(context.Background(), orgID); b != 0 {
		t.Fatalf("balance = %d after refused payments, want 0", b)
	}
}

func TestHandlerPaystackWebhook_RetryCreditsOnce(t *testing.T) {
	svc, _, orgID := setupWallet(t)
	h := NewHandler(svc, fakeRoles{}, NewStripeProvider("", "", "", ""), NewPaystackProvider("sk_paystack", "http://cb"), nil)
	pack, _ := FindPack("ngn-2")
	for i := 0; i < 3; i++ {
		if w := paystackWebhook(t, h, orgID, pack.ID, "success", "NGN", pack.WithVAT(), "same_ref"); w.Code != 200 {
			t.Fatalf("delivery %d: status %d", i, w.Code)
		}
	}
	if b, _ := svc.Balance(context.Background(), orgID); b != pack.Coins {
		t.Fatalf("balance = %d after 3 deliveries, want %d", b, pack.Coins)
	}
}

// With no secret, HMAC("") is computable by anyone, so the webhook must refuse
// rather than accept a signature an attacker can produce.
func TestHandlerWebhooks_RefuseWhenUnconfigured(t *testing.T) {
	svc, _, orgID := setupWallet(t)
	h := NewHandler(svc, fakeRoles{}, NewStripeProvider("", "", "", ""), NewPaystackProvider("", ""), nil)
	pack, _ := FindPack("ngn-1")
	event := PaystackWebhookEvent{Event: "charge.success"}
	event.Data.Reference, event.Data.Status, event.Data.Amount, event.Data.Currency = "r", "success", pack.WithVAT(), "NGN"
	event.Data.Metadata = map[string]string{"org_id": orgID.String(), "pack_id": pack.ID}
	body, _ := json.Marshal(event)
	req := httptest.NewRequest("POST", "/billing/webhooks/paystack", bytes.NewReader(body))
	req.Header.Set("x-paystack-signature", paystackSignature(t, "", body)) // a signature anyone could forge
	w := httptest.NewRecorder()
	h.PaystackWebhook(w, req)
	if w.Code != 503 {
		t.Fatalf("paystack: status %d, want 503", w.Code)
	}
	w = httptest.NewRecorder()
	h.StripeWebhook(w, httptest.NewRequest("POST", "/billing/webhooks/stripe", bytes.NewReader([]byte(`{}`))))
	if w.Code != 503 {
		t.Fatalf("stripe: status %d, want 503", w.Code)
	}
	if b, _ := svc.Balance(context.Background(), orgID); b != 0 {
		t.Fatalf("balance = %d, want 0", b)
	}
}

func verifyServer(t *testing.T, body string) {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer sk_paystack" {
			w.WriteHeader(401)
			return
		}
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(server.Close)
	orig := paystackVerifyURL
	paystackVerifyURL = server.URL + "/transaction/verify/"
	t.Cleanup(func() { paystackVerifyURL = orig })
}

func verifyCall(h *Handler, orgID uuid.UUID, ref string) *httptest.ResponseRecorder {
	req := httptest.NewRequest("GET", "/billing/paystack/verify?reference="+ref, nil)
	req = req.WithContext(types.ToContext(req.Context(), &types.RequestContext{Identity: &types.Identity{UserID: uuid.New(), OrganizationID: orgID}}))
	w := httptest.NewRecorder()
	h.PaystackVerify(w, req)
	return w
}

func TestHandlerPaystackVerify_CreditsOnceAndOnlyForTheOwningWorkspace(t *testing.T) {
	svc, _, orgID := setupWallet(t)
	pack, _ := FindPack("ngn-3")
	verifyServer(t, fmt.Sprintf(`{"status":true,"message":"ok","data":{"reference":"v1","status":"success","amount":%d,"currency":"NGN","metadata":{"org_id":%q,"pack_id":%q}}}`, pack.WithVAT(), orgID, pack.ID))
	h := NewHandler(svc, fakeRoles{}, NewStripeProvider("", "", "", ""), NewPaystackProvider("sk_paystack", "http://cb"), nil)

	// The webhook and the callback both arrive for one payment: one credit.
	if w := paystackWebhook(t, h, orgID, pack.ID, "success", "NGN", pack.WithVAT(), "v1"); w.Code != 200 {
		t.Fatalf("webhook %d", w.Code)
	}
	for i := 0; i < 2; i++ {
		w := verifyCall(h, orgID, "v1")
		if w.Code != 200 || !bytes.Contains(w.Body.Bytes(), []byte(`"credited":true`)) {
			t.Fatalf("verify %d: %d %s", i, w.Code, w.Body.String())
		}
	}
	if b, _ := svc.Balance(context.Background(), orgID); b != pack.Coins {
		t.Fatalf("balance = %d, want %d (credited once)", b, pack.Coins)
	}

	// Another workspace cannot claim this payment.
	if w := verifyCall(h, uuid.New(), "v1"); w.Code != 404 {
		t.Fatalf("other workspace: status %d, want 404", w.Code)
	}
}

func TestHandlerPaystackVerify_PendingPaymentCreditsNothing(t *testing.T) {
	svc, _, orgID := setupWallet(t)
	pack, _ := FindPack("ngn-1")
	verifyServer(t, fmt.Sprintf(`{"status":true,"message":"ok","data":{"reference":"p1","status":"abandoned","amount":%d,"currency":"NGN","metadata":{"org_id":%q,"pack_id":%q}}}`, pack.WithVAT(), orgID, pack.ID))
	h := NewHandler(svc, fakeRoles{}, NewStripeProvider("", "", "", ""), NewPaystackProvider("sk_paystack", "http://cb"), nil)
	w := verifyCall(h, orgID, "p1")
	if w.Code != 200 || !bytes.Contains(w.Body.Bytes(), []byte(`"credited":false`)) {
		t.Fatalf("%d %s", w.Code, w.Body.String())
	}
	if b, _ := svc.Balance(context.Background(), orgID); b != 0 {
		t.Fatalf("balance = %d, want 0", b)
	}
}
