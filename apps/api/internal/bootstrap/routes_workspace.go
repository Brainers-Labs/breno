package bootstrap

import (
	"net/http"

	dochttp "company-brain/api/internal/interfaces/http"
	"company-brain/api/internal/middleware"

	"github.com/go-chi/chi/v5"
)

func registerWorkspaceRoutes(r chi.Router, authMiddleware *middleware.AuthMiddleware, auditMw *middleware.AuditMiddleware, rateLimiter *middleware.RateLimiter, securityHandler, artifactsHandler, brandsHandler, brainsHandler, aiAccountsHandler, billingHandler routeRegistrar, requests, team func(chi.Router), invitationHandler *dochttp.InvitationHandler, overview http.HandlerFunc, portabilityHandler *dochttp.PortabilityHandler, meetingHandler *dochttp.MeetingHandler, zoomWebhookHandler *dochttp.ZoomWebhookHandler, whatsappLinkHandler *dochttp.WhatsAppLinkHandler, notificationHandler *dochttp.NotificationHandler, voiceHandler *dochttp.VoiceHandler, photoHandler *dochttp.PhotoHandler, reminderHandler *dochttp.ReminderHandler) {
	// Workspace surfaces (087): security settings, …
	r.Group(func(r chi.Router) {
		r.Use(authMiddleware.Authenticate)
		r.Use(auditMw.For("security"))
		r.Route("/security", securityHandler.RegisterRoutes)
		r.Route("/artifacts", artifactsHandler.RegisterRoutes)
		r.Route("/brands", brandsHandler.RegisterRoutes)
		r.Route("/business-brains", brainsHandler.RegisterRoutes)
		r.Route("/ai-accounts", aiAccountsHandler.RegisterRoutes)
		r.Route("/requests", requests)
		r.Route("/team", team)
	})

	// Coin wallet (ADR-014, Phase 7 billing).
	r.Group(func(r chi.Router) {
		r.Use(authMiddleware.Authenticate)
		r.Route("/billing", func(r chi.Router) {
			billingHandler.RegisterRoutes(r)
		})
	})

	// Invitation acceptance by token — any authenticated user. The token, not
	// the session's org, identifies the target org (accepting/joining is
	// inherently cross-org), so these are not org-scoped by the session.
	r.Group(func(r chi.Router) {
		r.Use(authMiddleware.Authenticate)
		r.Use(auditMw.For("invitation"))
		r.Route("/invitations", func(r chi.Router) {
			r.Get("/{token}", invitationHandler.PreviewInvitation)
			r.Post("/{token}/accept", invitationHandler.AcceptInvitation)
			r.Post("/{token}/request", invitationHandler.RequestToJoin)
		})
	})

	// Knowledge portability — export the org's knowledge to a bundle, import a
	// bundle back, or share documents into another org the caller belongs to.
	r.Group(func(r chi.Router) {
		r.Use(authMiddleware.Authenticate)
		r.Use(auditMw.For("knowledge"))
		r.Route("/knowledge", func(r chi.Router) {
			r.Get("/overview", overview)
			portabilityHandler.RegisterRoutes(r)
		})
	})

	// Meeting minutes — create from a transcript or an audio upload, list,
	// read, and tick off action items.
	r.Group(func(r chi.Router) {
		r.Use(authMiddleware.Authenticate)
		r.Use(auditMw.For("meeting"))
		r.Route("/meetings", func(r chi.Router) {
			r.Get("/", meetingHandler.ListMeetings)
			r.Post("/", meetingHandler.CreateMeeting)
			r.Get("/zoom-status", zoomWebhookHandler.Status)
			r.Get("/prep", meetingHandler.GetMeetingPrep)
			r.Get("/{id}", meetingHandler.GetMeeting)
			r.Post("/{id}/analysis", meetingHandler.StartAnalysis)
			r.Get("/{id}/analysis", meetingHandler.GetAnalysis)
			r.Get("/{id}/analysis/export.csv", meetingHandler.ExportAnalysisCSV)
			r.Patch("/{id}/action-items/{itemID}", meetingHandler.UpdateActionItem)
		})
	})

	// WhatsApp account linking (PE Phase G) — authenticated: request a
	// code, check whether the org's number is verified yet.
	r.Group(func(r chi.Router) {
		r.Use(authMiddleware.Authenticate)
		r.Route("/whatsapp", func(r chi.Router) {
			r.Post("/link", whatsappLinkHandler.RequestLink)
			r.Get("/link", whatsappLinkHandler.Status)
		})
	})

	// In-app notifications inbox — available to every account type, org
	// and personal alike (scoped to the requesting user, not anything
	// organization-specific).
	r.Group(func(r chi.Router) {
		r.Use(authMiddleware.Authenticate)
		r.Route("/notifications", func(r chi.Router) {
			r.Get("/", notificationHandler.List)
			r.Post("/{id}/read", notificationHandler.MarkRead)
			r.Post("/read-all", notificationHandler.MarkAllRead)
		})
	})

	// Push-to-talk voice notes for the mobile apps: audio in, text out.
	r.Group(func(r chi.Router) {
		r.Use(authMiddleware.Authenticate)
		r.Use(rateLimiter.Limit)
		r.Route("/voice", func(r chi.Router) {
			r.Post("/transcribe", voiceHandler.Transcribe)
		})
		r.Route("/photo", func(r chi.Router) {
			r.Post("/describe", photoHandler.Describe)
		})
	})

	// Reminders direct CRUD
	r.Group(func(r chi.Router) {
		r.Use(authMiddleware.Authenticate)
		r.Route("/reminders", func(r chi.Router) {
			r.Post("/", reminderHandler.Create)
			r.Get("/pending", reminderHandler.ListPending)
			r.Delete("/{id}", reminderHandler.Cancel)
			r.Patch("/{id}", reminderHandler.Reschedule)
		})
	})

}
