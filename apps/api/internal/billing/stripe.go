package billing

import (
	"context"
	"fmt"

	"github.com/google/uuid"
	"github.com/stripe/stripe-go/v83"
	"github.com/stripe/stripe-go/v83/checkout/session"
	"github.com/stripe/stripe-go/v83/customer"
	"github.com/stripe/stripe-go/v83/paymentintent"
	"github.com/stripe/stripe-go/v83/paymentmethod"
	"github.com/stripe/stripe-go/v83/setupintent"
	"github.com/stripe/stripe-go/v83/webhook"
)

// StripeProvider is the USD/global rail (ADR-014's original design) — a
// one-time Checkout Session per purchase, no subscription. Optional: an
// empty secret key just means USD checkout is unavailable, same degrade
// pattern as every other integration in this codebase.
type StripeProvider struct {
	secretKey     string
	webhookSecret string
	successURL    string
	cancelURL     string
}

func NewStripeProvider(secretKey, webhookSecret, successURL, cancelURL string) *StripeProvider {
	return &StripeProvider{secretKey: secretKey, webhookSecret: webhookSecret, successURL: successURL, cancelURL: cancelURL}
}

func (p *StripeProvider) Configured() bool { return p.secretKey != "" }

// CreateCheckout starts a one-time Stripe Checkout session for a pack,
// tagged with the workspace and pack in metadata so the webhook knows what
// to credit without trusting anything else in the payload.
func (p *StripeProvider) CreateCheckout(ctx context.Context, orgID uuid.UUID, pack Pack) (string, error) {
	stripe.Key = p.secretKey
	params := &stripe.CheckoutSessionParams{
		Mode: stripe.String(string(stripe.CheckoutSessionModePayment)),
		LineItems: []*stripe.CheckoutSessionLineItemParams{{
			Quantity: stripe.Int64(1),
			PriceData: &stripe.CheckoutSessionLineItemPriceDataParams{
				Currency:   stripe.String(pack.Currency),
				UnitAmount: stripe.Int64(pack.WithVAT()),
				ProductData: &stripe.CheckoutSessionLineItemPriceDataProductDataParams{
					Name: stripe.String(fmt.Sprintf("%d Breno coins", pack.Coins)),
				},
			},
		}},
		SuccessURL:        stripe.String(p.successURL),
		CancelURL:         stripe.String(p.cancelURL),
		ClientReferenceID: stripe.String(orgID.String()),
		Metadata:          map[string]string{"org_id": orgID.String(), "pack_id": pack.ID},
	}
	params.Context = ctx
	sess, err := session.New(params)
	if err != nil {
		return "", err
	}
	return sess.URL, nil
}

// CreateCardSetup starts a Checkout session in setup mode: the owner saves a
// card for auto top-up (no charge now). A Stripe customer is created for the
// workspace when it has none. The webhook stores the resulting card.
func (p *StripeProvider) CreateCardSetup(ctx context.Context, orgID uuid.UUID, customerID, email string) (url, customer string, err error) {
	stripe.Key = p.secretKey
	if customerID == "" {
		cp := &stripe.CustomerParams{Email: stripe.String(email), Metadata: map[string]string{"org_id": orgID.String()}}
		cp.Context = ctx
		c, err := customerNew(cp)
		if err != nil {
			return "", "", err
		}
		customerID = c.ID
	}
	params := &stripe.CheckoutSessionParams{
		Mode:               stripe.String(string(stripe.CheckoutSessionModeSetup)),
		Customer:           stripe.String(customerID),
		Currency:           stripe.String("usd"),
		PaymentMethodTypes: stripe.StringSlice([]string{"card"}),
		SuccessURL:         stripe.String(p.successURL),
		CancelURL:          stripe.String(p.cancelURL),
		ClientReferenceID:  stripe.String(orgID.String()),
		Metadata:           map[string]string{"org_id": orgID.String(), "purpose": "auto_topup_card"},
	}
	params.Context = ctx
	sess, err := session.New(params)
	if err != nil {
		return "", "", err
	}
	return sess.URL, customerID, nil
}

// CardFromSetupIntent resolves the card saved by a setup session.
func (p *StripeProvider) CardFromSetupIntent(ctx context.Context, setupIntentID string) (paymentMethodID, label string, err error) {
	stripe.Key = p.secretKey
	sp := &stripe.SetupIntentParams{}
	sp.Context = ctx
	si, err := setupintent.Get(setupIntentID, sp)
	if err != nil || si.PaymentMethod == nil {
		return "", "", fmt.Errorf("setup intent has no payment method: %v", err)
	}
	pp := &stripe.PaymentMethodParams{}
	pp.Context = ctx
	pm, err := paymentmethod.Get(si.PaymentMethod.ID, pp)
	if err != nil {
		return si.PaymentMethod.ID, "Saved card", nil
	}
	if pm.Card != nil {
		label = fmt.Sprintf("%s •••• %s", pm.Card.Brand, pm.Card.Last4)
	}
	return pm.ID, label, nil
}

// ChargeOffSession charges a saved card for a pack without the owner
// present. Coins are credited by the payment_intent.succeeded webhook, never
// here, so a charge is credited exactly once.
func (p *StripeProvider) ChargeOffSession(ctx context.Context, orgID uuid.UUID, customerID, paymentMethodID string, pack Pack, idempotencyKey string) (string, error) {
	stripe.Key = p.secretKey
	params := &stripe.PaymentIntentParams{
		Amount:        stripe.Int64(pack.WithVAT()),
		Currency:      stripe.String(pack.Currency),
		Customer:      stripe.String(customerID),
		PaymentMethod: stripe.String(paymentMethodID),
		OffSession:    stripe.Bool(true),
		Confirm:       stripe.Bool(true),
		Description:   stripe.String(fmt.Sprintf("Breno auto top-up: %d credits", pack.Coins)),
		Metadata:      map[string]string{"org_id": orgID.String(), "pack_id": pack.ID, "purpose": "auto_topup"},
	}
	params.Context = ctx
	params.SetIdempotencyKey(idempotencyKey)
	pi, err := paymentintent.New(params)
	if err != nil {
		return "", err
	}
	return pi.ID, nil
}

// customerNew is a seam over customer.New.
var customerNew = customer.New

// VerifyWebhook validates the Stripe-Signature header and returns the parsed
// event — a webhook body must never be trusted without this.
func (p *StripeProvider) VerifyWebhook(payload []byte, sigHeader string) (stripe.Event, error) {
	return webhook.ConstructEvent(payload, sigHeader, p.webhookSecret)
}
