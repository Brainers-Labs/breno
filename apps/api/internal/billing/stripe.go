package billing

import (
	"context"
	"fmt"

	"github.com/google/uuid"
	"github.com/stripe/stripe-go/v83"
	"github.com/stripe/stripe-go/v83/checkout/session"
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

// VerifyWebhook validates the Stripe-Signature header and returns the parsed
// event — a webhook body must never be trusted without this.
func (p *StripeProvider) VerifyWebhook(payload []byte, sigHeader string) (stripe.Event, error) {
	return webhook.ConstructEvent(payload, sigHeader, p.webhookSecret)
}
