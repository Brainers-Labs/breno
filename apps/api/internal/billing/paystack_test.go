package billing

import (
	"context"
	"crypto/hmac"
	"crypto/sha512"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/google/uuid"
)

func TestPaystackCreateCheckoutRequestShape(t *testing.T) {
	var gotPath, gotAuth, gotBody string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		gotAuth = r.Header.Get("Authorization")
		b, _ := io.ReadAll(r.Body)
		gotBody = string(b)
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"status":true,"message":"ok","data":{"authorization_url":"https://checkout.paystack.com/abc","reference":"ref1"}}`))
	}))
	defer server.Close()

	p := NewPaystackProvider("sk_test_123", "http://localhost/callback")
	orig := paystackInitURL
	paystackInitURL = server.URL + "/transaction/initialize"
	defer func() { paystackInitURL = orig }()

	orgID := uuid.New()
	pack, _ := FindPack("ngn-1")
	url, err := p.CreateCheckout(context.Background(), "maya@example.com", orgID, pack)
	if err != nil {
		t.Fatal(err)
	}
	if url != "https://checkout.paystack.com/abc" {
		t.Errorf("url = %q", url)
	}
	if gotPath != "/transaction/initialize" {
		t.Errorf("path = %q", gotPath)
	}
	if gotAuth != "Bearer sk_test_123" {
		t.Errorf("authorization = %q", gotAuth)
	}
	var body map[string]any
	if err := json.Unmarshal([]byte(gotBody), &body); err != nil {
		t.Fatal(err)
	}
	if body["email"] != "maya@example.com" {
		t.Errorf("email = %v", body["email"])
	}
	// The amount charged must be the pack price plus Nigeria's 7.5% VAT, not
	// the bare sticker price — this is the exact number that would be wrong
	// if VAT were silently dropped or double-applied.
	if int64(body["amount"].(float64)) != pack.WithVAT() {
		t.Errorf("amount = %v, want %d", body["amount"], pack.WithVAT())
	}
	meta, _ := body["metadata"].(map[string]any)
	if meta["org_id"] != orgID.String() || meta["pack_id"] != "ngn-1" {
		t.Errorf("metadata = %v", meta)
	}
}

func TestPaystackCreateCheckoutSurfacesFailureStatus(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"status":false,"message":"Invalid key"}`))
	}))
	defer server.Close()

	p := NewPaystackProvider("bad_key", "http://localhost/callback")
	orig := paystackInitURL
	paystackInitURL = server.URL + "/transaction/initialize"
	defer func() { paystackInitURL = orig }()

	pack, _ := FindPack("ngn-1")
	_, err := p.CreateCheckout(context.Background(), "maya@example.com", uuid.New(), pack)
	if err == nil || !strings.Contains(err.Error(), "Invalid key") {
		t.Fatalf("expected the Paystack error message to surface, got %v", err)
	}
}

func TestPaystackWebhookSignatureVerification(t *testing.T) {
	p := NewPaystackProvider("whsec_123", "")
	body := []byte(`{"event":"charge.success","data":{"reference":"ref1"}}`)

	mac := hmac.New(sha512.New, []byte("whsec_123"))
	mac.Write(body)
	valid := hex.EncodeToString(mac.Sum(nil))

	if !p.VerifyWebhookSignature(body, valid) {
		t.Fatal("expected a correctly signed payload to verify")
	}
	if p.VerifyWebhookSignature(body, "not-the-right-signature") {
		t.Fatal("expected a forged signature to fail verification")
	}
	if p.VerifyWebhookSignature([]byte(`{"event":"charge.success","data":{"reference":"tampered"}}`), valid) {
		t.Fatal("expected a tampered body to fail verification against the original signature")
	}
}

func TestPaystackConfigured(t *testing.T) {
	if (&PaystackProvider{}).Configured() {
		t.Fatal("expected an empty secret key to mean not configured")
	}
	if !NewPaystackProvider("sk", "").Configured() {
		t.Fatal("expected a non-empty secret key to mean configured")
	}
}
