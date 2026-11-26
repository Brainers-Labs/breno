package bootstrap

import (
	"time"

	dochttp "company-brain/api/internal/interfaces/http"
	"company-brain/api/internal/middleware"
	workspacePkg "company-brain/api/internal/workspace"

	"github.com/go-chi/chi/v5"
)

func registerAuthOrgRoutes(r chi.Router, rateLimiter *middleware.RateLimiter, authHandler *dochttp.AuthHandler, demoAccessHandler *dochttp.DemoAccessHandler, authMiddleware *middleware.AuthMiddleware, auditMw *middleware.AuditMiddleware, invitationHandler *dochttp.InvitationHandler, workspaceHandler *workspacePkg.Handler) {
	// Auth endpoints — IP-limited pre-auth to block credential brute force
	r.Route("/auth", func(r chi.Router) {
		r.Group(func(r chi.Router) {
			r.Use(rateLimiter.LimitAuth(10, time.Minute))
			r.Post("/login", authHandler.Login)
			r.Post("/mfa/verify", authHandler.VerifyMFA)
			r.Post("/demo-access", demoAccessHandler.Redeem)
			r.Post("/register", authHandler.Register)
			r.Post("/forgot-password", authHandler.ForgotPassword)
			r.Post("/reset-password", authHandler.ResetPassword)
			r.Post("/refresh", authHandler.Refresh)
			r.Post("/oidc/login", authHandler.LoginOIDC)
			r.Get("/oidc/config", authHandler.OIDCConfig)
			r.Post("/verify-email", authHandler.VerifyEmail)
			r.Post("/google/login", authHandler.GoogleLogin)
			r.Get("/google/config", authHandler.GoogleConfig)
			r.Post("/github/login", authHandler.GitHubLogin)
			r.Get("/github/config", authHandler.GitHubConfig)
		})
		r.Group(func(r chi.Router) {
			r.Use(authMiddleware.Authenticate)
			r.Post("/logout", authHandler.Logout)
			r.Post("/resend-verification", authHandler.ResendVerification)
			// Switching orgs re-mints the session; any authenticated member may.
			r.With(auditMw.For("session")).Post("/switch-org", authHandler.SwitchOrganization)
		})
	})

	// Organizations the caller belongs to: list + create-and-switch-into.
	// Any authenticated user (personal included — this is their upgrade path).
	r.Group(func(r chi.Router) {
		r.Use(authMiddleware.Authenticate)
		r.Use(auditMw.For("organization"))
		r.Route("/organizations", func(r chi.Router) {
			r.Get("/", authHandler.ListOrganizations)
			r.Post("/", authHandler.CreateOrganization)
			// Invitation management is org-admin only (users RBAC). List is
			// read; create/approve/revoke are writes.
			r.With(authMiddleware.RequirePermission("users", "read")).
				Get("/invitations", invitationHandler.ListInvitations)
			r.Group(func(r chi.Router) {
				r.Use(authMiddleware.RequirePermission("users", "write"))
				r.Post("/invitations", invitationHandler.CreateInvitation)
				r.Post("/invitations/{id}/approve", invitationHandler.ApproveRequest)
				r.Delete("/invitations/{id}", invitationHandler.RevokeInvitation)
			})
		})
	})

	// Workspaces — vocabulary alias over organizations (arch §7.3).
	// Frontend uses /workspaces going forward; /organizations remains compat.
	r.Group(func(r chi.Router) {
		r.Use(authMiddleware.Authenticate)
		r.Use(auditMw.For("organization"))
		r.Route("/workspaces", func(r chi.Router) {
			r.Get("/", workspaceHandler.ListWorkspaces)
			r.Get("/{id}", workspaceHandler.GetWorkspace)
		})
	})

}
