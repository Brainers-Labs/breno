package bootstrap

import (
	"time"

	billingPkg "company-brain/api/internal/billing"
	connIface "company-brain/api/internal/connector/interfaces"
	dochttp "company-brain/api/internal/interfaces/http"
	integrationsPkg "company-brain/api/internal/integrations"
	"company-brain/api/internal/middleware"

	"github.com/go-chi/chi/v5"
)

func registerConnectorWebhookRoutes(r chi.Router, authMiddleware *middleware.AuthMiddleware, rateLimiter *middleware.RateLimiter, connectorHandler *connIface.ConnectorHandler, zoomWebhookHandler *dochttp.ZoomWebhookHandler, whatsappWebhookHandler *dochttp.WhatsAppWebhookHandler, nangoWebhook *integrationsPkg.NangoWebhookHandler, billingHandler *billingPkg.Handler) {
	// Connectors — catalog, CRUD, sync, health, logs, metrics
	r.Group(func(r chi.Router) {
		r.Use(authMiddleware.Authenticate)
		r.Use(rateLimiter.Limit)
		r.Route("/connectors", func(r chi.Router) {
			connectorHandler.RegisterRoutes(r, middleware.RequireManager)
		})
	})

	// OAuth callback — the provider redirects the browser here after
	// consent, carrying no session of ours, only the signed state token
	// minted by Authorize above; identity is recovered from that state,
	// not from auth middleware.
	r.Group(func(r chi.Router) {
		r.Use(rateLimiter.LimitAuth(120, time.Minute))
		r.Get("/connectors/oauth/{provider}/callback", connectorHandler.Callback)
	})

	// Webhooks — unauthenticated but signature-verified and IP-limited
	r.Group(func(r chi.Router) {
		r.Use(rateLimiter.LimitAuth(120, time.Minute))
		r.Post("/webhooks/{provider}", connectorHandler.HandleWebhook)
		// Zoom Cloud Recording (PE Phase F): registered unconditionally so
		// the URL is stable once the founder configures it in the Zoom
		// Marketplace app; inert (503) until ZOOM_* env vars are set.
		r.Post("/integrations/zoom/webhook", zoomWebhookHandler.Webhook)
		// WhatsApp Cloud API (PE Phase G): GET is Meta's one-time verify
		// handshake, POST is every inbound message after. Same
		// registered-but-inert contract as Zoom above.
		r.Get("/integrations/whatsapp/webhook", whatsappWebhookHandler.Verify)
		r.Post("/integrations/whatsapp/webhook", whatsappWebhookHandler.Webhook)
		// Nango auth webhooks (9B): Nango signs every delivery with the
		// environment secret key, so the endpoint is inert until the
		// signature verifies — and inert in the other sense too, if no
		// Nango connection has ever been recorded.
		r.Post("/integrations/nango/webhook", nangoWebhook.Webhook)
		// Stripe/Paystack (ADR-014): registered unconditionally, same
		// registered-but-inert contract as Zoom/WhatsApp above — inert
		// until STRIPE_*/PAYSTACK_* env vars are set, and each verifies
		// its own request signature rather than trusting the caller.
		r.Route("/billing/webhooks", func(r chi.Router) {
			billingHandler.RegisterWebhookRoutes(r)
		})
	})
}
