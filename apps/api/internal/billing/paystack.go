package billing

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha512"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"time"

	"github.com/google/uuid"
)

// PaystackProvider is the NGN/Nigeria rail (ADR-014, Nigeria addendum):
// Stripe doesn't reliably process Nigerian cards, so Nigerian customers need
// a local processor. Paystack has no official Go SDK; its REST API is a
// small, well-documented JSON surface, so this is a thin hand-written client
// rather than an added dependency. Optional: an empty secret key just means
// NGN checkout is unavailable.
type PaystackProvider struct {
	secretKey   string
	callbackURL string
	client      *http.Client
}

func NewPaystackProvider(secretKey, callbackURL string) *PaystackProvider {
	return &PaystackProvider{secretKey: secretKey, callbackURL: callbackURL, client: &http.Client{Timeout: 15 * time.Second}}
}

func (p *PaystackProvider) Configured() bool { return p.secretKey != "" }

// paystackInitURL is overridden in tests to point at a fake server.
var paystackInitURL = "https://api.paystack.co/transaction/initialize"

// paystackVerifyURL is the base of GET /transaction/verify/:reference,
// overridden in tests.
var paystackVerifyURL = "https://api.paystack.co/transaction/verify/"

type paystackInitRequest struct {
	Email       string            `json:"email"`
	Amount      int64             `json:"amount"` // kobo
	Currency    string            `json:"currency"`
	CallbackURL string            `json:"callback_url"`
	Reference   string            `json:"reference"`
	Metadata    map[string]string `json:"metadata"`
}

type paystackInitResponse struct {
	Status  bool   `json:"status"`
	Message string `json:"message"`
	Data    struct {
		AuthorizationURL string `json:"authorization_url"`
		Reference        string `json:"reference"`
	} `json:"data"`
}

// CreateCheckout initializes a Paystack transaction and returns the
// authorization URL the client redirects to. reference is unique per
// attempt (not per pack) — a person who abandons checkout and retries gets
// a fresh reference, which is fine since the wallet credit is keyed to
// Paystack's own reference at webhook time, not this call.
func (p *PaystackProvider) CreateCheckout(ctx context.Context, email string, orgID uuid.UUID, pack Pack) (string, error) {
	reference := fmt.Sprintf("breno_%s_%d", orgID, time.Now().UnixNano())
	body, err := json.Marshal(paystackInitRequest{
		Email: email, Amount: pack.WithVAT(), Currency: "NGN",
		CallbackURL: p.callbackURL, Reference: reference,
		Metadata: map[string]string{"org_id": orgID.String(), "pack_id": pack.ID},
	})
	if err != nil {
		return "", err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, paystackInitURL, bytes.NewReader(body))
	if err != nil {
		return "", err
	}
	req.Header.Set("Authorization", "Bearer "+p.secretKey)
	req.Header.Set("Content-Type", "application/json")

	resp, err := p.client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	respBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", err
	}
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("paystack %d: %s", resp.StatusCode, string(respBody))
	}
	var parsed paystackInitResponse
	if err := json.Unmarshal(respBody, &parsed); err != nil {
		return "", err
	}
	if !parsed.Status {
		return "", errors.New("paystack: " + parsed.Message)
	}
	return parsed.Data.AuthorizationURL, nil
}

// VerifyWebhookSignature checks the x-paystack-signature header: an
// HMAC-SHA512 of the raw request body keyed with the secret key, hex
// encoded — Paystack's documented scheme, and the only thing that proves a
// webhook body actually came from Paystack and wasn't forged.
func (p *PaystackProvider) VerifyWebhookSignature(payload []byte, signature string) bool {
	// An HMAC keyed with "" is computable by anyone, so with no secret
	// configured every signature must be refused, never accepted.
	if p.secretKey == "" {
		return false
	}
	mac := hmac.New(sha512.New, []byte(p.secretKey))
	mac.Write(payload)
	expected := hex.EncodeToString(mac.Sum(nil))
	return hmac.Equal([]byte(expected), []byte(signature))
}

// PaystackWebhookEvent is the subset of Paystack's webhook payload this app
// reads. metadata is echoed back exactly as sent at CreateCheckout time.
type PaystackWebhookEvent struct {
	Event string `json:"event"`
	Data  struct {
		Reference string            `json:"reference"`
		Status    string            `json:"status"`
		Amount    int64             `json:"amount"`
		Currency  string            `json:"currency"`
		Metadata  map[string]string `json:"metadata"`
	} `json:"data"`
}

// PaystackVerification is what Paystack reports for one transaction.
type PaystackVerification struct {
	Reference string
	Status    string // success | failed | abandoned | ...
	Amount    int64  // kobo actually charged
	Currency  string
	Metadata  map[string]string
}

// VerifyTransaction asks Paystack directly what happened to a reference. The
// browser callback (?reference=...) is only a hint, so anything that credits
// coins from it must go through this call, which cannot be forged by the
// person holding the browser.
func (p *PaystackProvider) VerifyTransaction(ctx context.Context, reference string) (PaystackVerification, error) {
	var out PaystackVerification
	if reference == "" {
		return out, errors.New("paystack: reference required")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, paystackVerifyURL+url.PathEscape(reference), nil) // #nosec G704 -- URL is the operator/provider-configured API endpoint; calls are timeout-bounded
	if err != nil {
		return out, err
	}
	req.Header.Set("Authorization", "Bearer "+p.secretKey)
	resp, err := p.client.Do(req) // #nosec G704 -- URL is the operator/provider-configured API endpoint; calls are timeout-bounded
	if err != nil {
		return out, err
	}
	defer resp.Body.Close()
	respBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return out, err
	}
	if resp.StatusCode != http.StatusOK {
		return out, fmt.Errorf("paystack %d: %s", resp.StatusCode, string(respBody))
	}
	var parsed struct {
		Status  bool   `json:"status"`
		Message string `json:"message"`
		Data    struct {
			Reference string            `json:"reference"`
			Status    string            `json:"status"`
			Amount    int64             `json:"amount"`
			Currency  string            `json:"currency"`
			Metadata  map[string]string `json:"metadata"`
		} `json:"data"`
	}
	if err := json.Unmarshal(respBody, &parsed); err != nil {
		return out, err
	}
	if !parsed.Status {
		return out, errors.New("paystack: " + parsed.Message)
	}
	return PaystackVerification{
		Reference: parsed.Data.Reference, Status: parsed.Data.Status, Amount: parsed.Data.Amount,
		Currency: parsed.Data.Currency, Metadata: parsed.Data.Metadata,
	}, nil
}
