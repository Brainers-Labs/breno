package billing

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"

	"company-brain/api/internal/governance/actionpolicy"
	"company-brain/api/internal/shared/response"
	"company-brain/api/internal/shared/types"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

// Roles resolves a member's role for the "only owners/admins can buy coins"
// gate — spending the workspace's money is an administrative act, same
// reasoning agentdefs already uses for granting an agent authority.
type Roles interface {
	MemberRole(ctx context.Context, userID, workspaceID uuid.UUID) (string, error)
}

type Handler struct {
	wallet   *Service
	roles    Roles
	stripe   *StripeProvider
	paystack *PaystackProvider
	log      *slog.Logger
}

func NewHandler(wallet *Service, roles Roles, stripe *StripeProvider, paystack *PaystackProvider, log *slog.Logger) *Handler {
	if log == nil {
		log = slog.Default()
	}
	return &Handler{wallet: wallet, roles: roles, stripe: stripe, paystack: paystack, log: log}
}

// RegisterRoutes wires the authenticated, workspace-scoped endpoints
// (wallet, packs, checkout) — mount under an Authenticate-guarded group.
func (h *Handler) RegisterRoutes(r chi.Router) {
	r.Get("/wallet", h.Wallet)
	r.Get("/packs", h.Packs)
	r.Post("/checkout", h.Checkout)
	r.Get("/paystack/verify", h.PaystackVerify)
	r.Get("/settings", h.Settings)
	r.Put("/auto-topup", h.SaveAutoTopUp)
	r.Post("/card/setup", h.CardSetup)
	r.Delete("/card", h.RemoveCard)
	r.Get("/invoices", h.Invoices)
	r.Get("/invoices/export", h.ExportInvoices)
	r.Get("/invoices/{id}/pdf", h.InvoicePDFHandler)
	r.Get("/usage", h.UsageHandler)
}

// RegisterWebhookRoutes wires the provider callback endpoints — these carry
// no user session (Stripe/Paystack call them directly), so they must be
// mounted OUTSIDE any Authenticate-guarded group. Each verifies its own
// cryptographic signature instead.
func (h *Handler) RegisterWebhookRoutes(r chi.Router) {
	r.Post("/stripe", h.StripeWebhook)
	r.Post("/paystack", h.PaystackWebhook)
}

func identity(r *http.Request) (*types.Identity, bool) {
	reqCtx := types.FromContext(r.Context())
	if reqCtx == nil || reqCtx.Identity == nil {
		return nil, false
	}
	return reqCtx.Identity, true
}

func (h *Handler) Wallet(w http.ResponseWriter, r *http.Request) {
	id, ok := identity(r)
	if !ok {
		response.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "authenticated user required", nil)
		return
	}
	balance, err := h.wallet.Balance(r.Context(), id.OrganizationID)
	if err != nil {
		response.Error(w, http.StatusInternalServerError, "INTERNAL_ERROR", err.Error(), nil)
		return
	}
	ledger, err := h.wallet.Ledger(r.Context(), id.OrganizationID, 50)
	if err != nil {
		response.Error(w, http.StatusInternalServerError, "INTERNAL_ERROR", err.Error(), nil)
		return
	}
	response.JSON(w, http.StatusOK, map[string]any{"balance": balance, "ledger": ledger}, nil)
}

// Packs lists only the packs a client can actually buy right now — a
// currency with no configured provider is left out rather than shown and
// then failing at checkout.
func (h *Handler) Packs(w http.ResponseWriter, r *http.Request) {
	packs := []Pack{}
	if h.stripe != nil && h.stripe.Configured() {
		packs = append(packs, USDPacks...)
	}
	if h.paystack != nil && h.paystack.Configured() {
		packs = append(packs, NGNPacks...)
	}
	response.JSON(w, http.StatusOK, packs, nil)
}

type checkoutRequest struct {
	PackID string `json:"pack_id"`
}

func (h *Handler) Checkout(w http.ResponseWriter, r *http.Request) {
	id, ok := identity(r)
	if !ok {
		response.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "authenticated user required", nil)
		return
	}
	role, err := h.roles.MemberRole(r.Context(), id.UserID, id.OrganizationID)
	if err != nil {
		response.Error(w, http.StatusInternalServerError, "INTERNAL_ERROR", err.Error(), nil)
		return
	}
	// Billing changes are always owner-only (the team permission matrix).
	if role != actionpolicy.RoleOwner {
		response.Error(w, http.StatusForbidden, "FORBIDDEN", "only the workspace owner can buy credits", nil)
		return
	}
	var req checkoutRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.Error(w, http.StatusBadRequest, "BAD_REQUEST", err.Error(), nil)
		return
	}
	pack, ok := FindPack(req.PackID)
	if !ok {
		response.Error(w, http.StatusBadRequest, "INVALID_PACK", "unknown pack_id", nil)
		return
	}
	// Never take money into a workspace that is guaranteed to be erased. A
	// demo-access sandbox belongs to a throwaway visitor whose data — coins
	// included — is wiped on logout, so a purchase there would be a real
	// payment for coins that are destroyed minutes later. Refuse it with an
	// honest message instead (and let the sign-up path sell to a person who
	// is here to stay).
	sandbox, err := h.wallet.SandboxBuyBlocked(r.Context(), id.OrganizationID)
	if err != nil {
		response.Error(w, http.StatusInternalServerError, "INTERNAL_ERROR", err.Error(), nil)
		return
	}
	if sandbox {
		response.Error(w, http.StatusForbidden, "SANDBOX_WORKSPACE", "This is a demo sandbox. Everything in it, coins included, is erased when you log out, so purchases are not available here. Sign up with your own workspace to buy coins.", nil)
		return
	}

	var checkoutURL string
	switch pack.Currency {
	case "usd":
		if h.stripe == nil || !h.stripe.Configured() {
			response.Error(w, http.StatusServiceUnavailable, "PAYMENTS_NOT_CONFIGURED", "USD payments aren't configured yet", nil)
			return
		}
		checkoutURL, err = h.stripe.CreateCheckout(r.Context(), id.OrganizationID, pack)
	case "ngn":
		if h.paystack == nil || !h.paystack.Configured() {
			response.Error(w, http.StatusServiceUnavailable, "PAYMENTS_NOT_CONFIGURED", "NGN payments aren't configured yet", nil)
			return
		}
		var email string
		email, err = h.wallet.UserEmail(r.Context(), id.UserID)
		if err == nil {
			checkoutURL, err = h.paystack.CreateCheckout(r.Context(), email, id.OrganizationID, pack)
		}
	default:
		response.Error(w, http.StatusBadRequest, "INVALID_PACK", "unsupported currency", nil)
		return
	}
	if err != nil {
		response.Error(w, http.StatusInternalServerError, "INTERNAL_ERROR", err.Error(), nil)
		return
	}
	response.JSON(w, http.StatusOK, map[string]any{"checkout_url": checkoutURL}, nil)
}

// StripeWebhook credits the wallet on checkout.session.completed. Every
// other event type is acknowledged and ignored — Stripe retries on
// anything but a 2xx, so "not the event we care about" must still return
// 200, or Stripe would hammer this endpoint forever for events it will
// never care about.
func (h *Handler) StripeWebhook(w http.ResponseWriter, r *http.Request) {
	if h.stripe == nil || !h.stripe.Configured() || h.stripe.webhookSecret == "" {
		response.Error(w, http.StatusServiceUnavailable, "PAYMENTS_NOT_CONFIGURED", "USD payments aren't configured", nil)
		return
	}
	body, err := io.ReadAll(r.Body)
	if err != nil {
		response.Error(w, http.StatusBadRequest, "BAD_REQUEST", "cannot read body", nil)
		return
	}
	event, err := h.stripe.VerifyWebhook(body, r.Header.Get("Stripe-Signature"))
	if err != nil {
		h.log.Warn("billing: stripe webhook signature failed", "error", err)
		response.Error(w, http.StatusBadRequest, "INVALID_SIGNATURE", "webhook signature verification failed", nil)
		return
	}
	if event.Type == "payment_intent.succeeded" {
		// Auto top-up charges (one-time checkout purchases arrive as
		// checkout.session.completed and carry no "purpose").
		var pi struct {
			ID       string            `json:"id"`
			Amount   int64             `json:"amount"`
			Currency string            `json:"currency"`
			Metadata map[string]string `json:"metadata"`
		}
		if err := json.Unmarshal(event.Data.Raw, &pi); err != nil || pi.Metadata["purpose"] != "auto_topup" {
			response.JSON(w, http.StatusOK, map[string]any{"ignored": true}, nil)
			return
		}
		orgID, parseErr := uuid.Parse(pi.Metadata["org_id"])
		pack, foundPack := FindPack(pi.Metadata["pack_id"])
		if parseErr != nil || !foundPack {
			response.Error(w, http.StatusBadRequest, "BAD_REQUEST", "missing or invalid payment metadata", nil)
			return
		}
		if err := h.wallet.Purchase(r.Context(), orgID, pack.Coins, "stripe_pi_"+pi.ID, "stripe", pi.Currency, pi.Amount); err != nil {
			response.Error(w, http.StatusInternalServerError, "INTERNAL_ERROR", err.Error(), nil)
			return
		}
		response.JSON(w, http.StatusOK, map[string]any{"received": true}, nil)
		return
	}
	if event.Type != "checkout.session.completed" {
		response.JSON(w, http.StatusOK, map[string]any{"ignored": true}, nil)
		return
	}
	var sess struct {
		Mode        string            `json:"mode"`
		Customer    string            `json:"customer"`
		SetupIntent string            `json:"setup_intent"`
		Metadata    map[string]string `json:"metadata"`
		Currency    string            `json:"currency"`
		AmountTotal int64             `json:"amount_total"`
	}
	if err := json.Unmarshal(event.Data.Raw, &sess); err != nil {
		response.Error(w, http.StatusBadRequest, "BAD_REQUEST", err.Error(), nil)
		return
	}
	if sess.Mode == "setup" {
		orgID, err := uuid.Parse(sess.Metadata["org_id"])
		if err != nil || sess.SetupIntent == "" {
			response.Error(w, http.StatusBadRequest, "BAD_REQUEST", "missing setup metadata", nil)
			return
		}
		pm, label, err := h.stripe.CardFromSetupIntent(r.Context(), sess.SetupIntent)
		if err != nil {
			response.Error(w, http.StatusBadGateway, "STRIPE_ERROR", err.Error(), nil)
			return
		}
		if err := h.wallet.SaveCard(r.Context(), orgID, sess.Customer, pm, label); err != nil {
			response.Error(w, http.StatusInternalServerError, "INTERNAL_ERROR", err.Error(), nil)
			return
		}
		response.JSON(w, http.StatusOK, map[string]any{"received": true}, nil)
		return
	}
	orgID, parseErr := uuid.Parse(sess.Metadata["org_id"])
	pack, foundPack := FindPack(sess.Metadata["pack_id"])
	if parseErr != nil || !foundPack {
		response.Error(w, http.StatusBadRequest, "BAD_REQUEST", "missing or invalid checkout metadata", nil)
		return
	}
	if err := h.wallet.Purchase(r.Context(), orgID, pack.Coins, "stripe_"+event.ID, "stripe", sess.Currency, sess.AmountTotal); err != nil {
		response.Error(w, http.StatusInternalServerError, "INTERNAL_ERROR", err.Error(), nil)
		return
	}
	response.JSON(w, http.StatusOK, map[string]any{"received": true}, nil)
}

// PaystackWebhook credits the wallet on charge.success, verified the same
// way (own signature check, ignore-and-200 for other event types).
func (h *Handler) PaystackWebhook(w http.ResponseWriter, r *http.Request) {
	if h.paystack == nil || !h.paystack.Configured() {
		response.Error(w, http.StatusServiceUnavailable, "PAYMENTS_NOT_CONFIGURED", "NGN payments aren't configured", nil)
		return
	}
	body, err := io.ReadAll(r.Body)
	if err != nil {
		response.Error(w, http.StatusBadRequest, "BAD_REQUEST", "cannot read body", nil)
		return
	}
	if !h.paystack.VerifyWebhookSignature(body, r.Header.Get("x-paystack-signature")) {
		h.log.Warn("billing: paystack webhook signature failed")
		response.Error(w, http.StatusBadRequest, "INVALID_SIGNATURE", "webhook signature verification failed", nil)
		return
	}
	var event PaystackWebhookEvent
	if err := json.Unmarshal(body, &event); err != nil {
		response.Error(w, http.StatusBadRequest, "BAD_REQUEST", err.Error(), nil)
		return
	}
	if event.Event != "charge.success" {
		response.JSON(w, http.StatusOK, map[string]any{"ignored": true}, nil)
		return
	}
	if _, err := h.creditPaystack(r.Context(), event.Data.Reference, event.Data.Status, event.Data.Currency, event.Data.Amount, event.Data.Metadata); err != nil {
		h.log.Warn("billing: paystack webhook not credited", "reference", event.Data.Reference, "error", err)
		status := http.StatusInternalServerError
		code := "INTERNAL_ERROR"
		if errors.Is(err, errPaystackRejected) {
			// A 4xx stops Paystack retrying a payment that can never be valid.
			status, code = http.StatusBadRequest, "BAD_REQUEST"
		}
		response.Error(w, status, code, err.Error(), nil)
		return
	}
	response.JSON(w, http.StatusOK, map[string]any{"received": true}, nil)
}

var errPaystackRejected = errors.New("paystack payment rejected")

// creditPaystack is the one place a Paystack payment becomes coins, shared by
// the webhook and the browser-callback verification. It credits only a
// successful NGN payment whose charged amount is exactly the pack's price
// plus VAT, so a tampered pack_id or a short payment can never buy more than
// it paid for. The ledger key is "paystack_"+reference, so both paths
// arriving for the same payment credit it once.
func (h *Handler) creditPaystack(ctx context.Context, reference, status, currency string, amount int64, meta map[string]string) (Pack, error) {
	var pack Pack
	orgID, parseErr := uuid.Parse(meta["org_id"])
	pack, foundPack := FindPack(meta["pack_id"])
	switch {
	case reference == "":
		return pack, fmt.Errorf("%w: missing reference", errPaystackRejected)
	case status != "success":
		return pack, fmt.Errorf("%w: status %q", errPaystackRejected, status)
	case parseErr != nil || !foundPack || pack.Currency != "ngn":
		return pack, fmt.Errorf("%w: missing or invalid checkout metadata", errPaystackRejected)
	case currency != "NGN" || amount != pack.WithVAT():
		return pack, fmt.Errorf("%w: charged %d %s, expected %d NGN", errPaystackRejected, amount, currency, pack.WithVAT())
	}
	return pack, h.wallet.Purchase(ctx, orgID, pack.Coins, "paystack_"+reference, "paystack", currency, amount)
}

// PaystackVerify is called by the app when the person returns from Paystack
// (?reference=...). It asks Paystack what happened, never trusting the
// browser, and credits through the same path as the webhook, so it is safe
// when the webhook has already landed and is what makes checkout work where
// no webhook can reach the API (local development). Only the workspace that
// started the payment can claim it.
func (h *Handler) PaystackVerify(w http.ResponseWriter, r *http.Request) {
	id, ok := identity(r)
	if !ok {
		response.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "authenticated user required", nil)
		return
	}
	if h.paystack == nil || !h.paystack.Configured() {
		response.Error(w, http.StatusServiceUnavailable, "PAYMENTS_NOT_CONFIGURED", "NGN payments aren't configured yet", nil)
		return
	}
	reference := r.URL.Query().Get("reference")
	v, err := h.paystack.VerifyTransaction(r.Context(), reference)
	if err != nil {
		response.Error(w, http.StatusBadGateway, "PAYSTACK_ERROR", "could not confirm the payment with Paystack", nil)
		return
	}
	if v.Metadata["org_id"] != id.OrganizationID.String() {
		response.Error(w, http.StatusNotFound, "NOT_FOUND", "no such payment for this workspace", nil)
		return
	}
	if v.Status != "success" {
		// Still pending, abandoned or failed: not an error, just not coins yet.
		response.JSON(w, http.StatusOK, map[string]any{"status": v.Status, "credited": false}, nil)
		return
	}
	pack, err := h.creditPaystack(r.Context(), v.Reference, v.Status, v.Currency, v.Amount, v.Metadata)
	if err != nil {
		h.log.Warn("billing: paystack verify not credited", "reference", reference, "error", err)
		response.Error(w, http.StatusUnprocessableEntity, "PAYMENT_REJECTED", "this payment does not match a coin pack", nil)
		return
	}
	response.JSON(w, http.StatusOK, map[string]any{"status": "success", "credited": true, "coins": pack.Coins}, nil)
}
