package bootstrap

import (
	"context"
	"log/slog"
	"os"

	"company-brain/api/internal/ai/llmrouter"
	aiProviders "company-brain/api/internal/ai/providers"
	"company-brain/api/internal/aiaccounts"
	"company-brain/api/internal/application/platform"
	"company-brain/api/internal/application/portability"
	"company-brain/api/internal/application/services"
	"company-brain/api/internal/config"
	"company-brain/api/internal/infrastructure/email"
	dochttp "company-brain/api/internal/interfaces/http"
	"company-brain/api/internal/middleware"
	"company-brain/api/internal/security"
	workspacesecurityPkg "company-brain/api/internal/workspacesecurity"
)

type platformSecurity struct {
	jwtProvider        *security.JWTProvider
	credCipher         *security.Cipher
	authSvc            *platform.AuthService
	userSvc            *platform.UserService
	providerSvc        *platform.ProviderService
	settingsSvc        *platform.SettingsService
	auditSvc           *platform.AuditService
	authMiddleware     *middleware.AuthMiddleware
	rateLimiter        *middleware.RateLimiter
	auditMw            *middleware.AuditMiddleware
	idempotency        *middleware.Idempotency
	invitationSvc      *platform.InvitationService
	portabilitySvc     *portability.Service
	portabilityHandler *dochttp.PortabilityHandler
	authHandler        *dochttp.AuthHandler
	demoAccessSvc      *platform.DemoAccessService
	demoAccessHandler  *dochttp.DemoAccessHandler
	invitationHandler  *dochttp.InvitationHandler
	adminHandler       *dochttp.AdminHandler
	scimHandler        *dochttp.SCIMHandler
	aiAccountsSvc      *aiaccounts.Service
	aiAccountsHandler  *aiaccounts.Handler
	agentModelResolver *llmrouter.Resolver
	receiptMailer      workspacesecurityPkg.ReceiptMailer
}

func initPlatformSecurity(container *Container, cfg *config.Config, log *slog.Logger, frontendURL string, modelProvider aiProviders.ModelProvider, ingestionSvc *services.DocumentIngestionService) *platformSecurity {
	// 12b. Initialize Platform Security & Admin Subsystems
	jwtProvider, err := security.NewJWTProvider(os.Getenv("JWT_SECRET"))
	if err != nil {
		log.Error("Critical: JWT configuration invalid", slog.Any("error", err))
		os.Exit(1)
	}
	hasher := security.NewPasswordHasher()
	authSvc := platform.NewAuthService(container.PG, jwtProvider, hasher)
	userSvc := platform.NewUserService(container.PG, hasher)
	// Cipher for secrets at rest (provider API keys, connector credentials). Nil
	// if no key configured — provider keys can't be stored, and connector
	// credentials fall back to being stored unencrypted.
	credCipher, cipherErr := security.NewCipherFromEnv()
	if cipherErr != nil {
		if config.IsProduction(cfg.App.Env) {
			// LoadConfig already refuses this; never fall back to plaintext
			// credentials in production even if that check is bypassed.
			log.Error("Critical: CREDENTIAL_ENCRYPTION_KEY is required in production", slog.Any("error", cipherErr))
			os.Exit(1)
		}
		credCipher = nil // already warned via cfg.SecurityWarnings
	}
	providerSvc := platform.NewProviderService(container.PG, credCipher)
	settingsSvc := platform.NewSettingsService(container.PG)
	auditSvc := platform.NewAuditService(container.PG)

	// Optional SSO: enable OIDC login when an issuer + client are configured.
	if issuer := os.Getenv("OIDC_ISSUER"); issuer != "" {
		oidcAuth, oidcErr := platform.NewOIDCAuthenticator(context.Background(), issuer, os.Getenv("OIDC_CLIENT_ID"))
		if oidcErr != nil {
			log.Error("Critical: OIDC configuration invalid", slog.Any("error", oidcErr))
			os.Exit(1)
		}
		authSvc.SetOIDCVerifier(oidcAuth)
		authSvc.SetOIDCFrontChannel(oidcAuth.FrontChannel())
		log.Info("SSO enabled via OIDC issuer", slog.String("issuer", issuer))
	}

	// Self-serve "Continue with Google" — independent of enterprise SSO
	// above: hardcoded Google issuer, and (unlike LoginWithOIDC) auto-creates
	// a personal account on a first-time identity.
	if googleClientID := os.Getenv("GOOGLE_CLIENT_ID"); googleClientID != "" {
		googleAuth, googleErr := platform.NewOIDCAuthenticator(context.Background(), "https://accounts.google.com", googleClientID)
		if googleErr != nil {
			log.Error("Google login configuration invalid — disabling", slog.Any("error", googleErr))
		} else {
			authSvc.SetGoogleAuth(googleAuth)
			log.Info("Google login enabled")
		}
	}

	// Self-serve "Continue with GitHub" — classic OAuth2 code exchange
	// (GitHub has no OIDC/id_token flow), same auto-provisioning rule as Google.
	if githubClientID := os.Getenv("GITHUB_CLIENT_ID"); githubClientID != "" {
		githubAuth, githubErr := platform.NewGitHubAuthenticator(githubClientID, os.Getenv("GITHUB_CLIENT_SECRET"))
		if githubErr != nil {
			log.Error("GitHub login configuration invalid — disabling", slog.Any("error", githubErr))
		} else {
			authSvc.SetGitHubAuth(githubAuth)
			log.Info("GitHub login enabled")
		}
	}

	authMiddleware := middleware.NewAuthMiddleware(jwtProvider, container.PG, container.Redis)
	rateLimiter := middleware.NewRateLimiter(container.Redis, log)
	// Audit the state-changing PE surfaces (org, invitations, sharing, MCP tokens,
	// meetings), which mutate tenant state but previously left no trail.
	auditMw := middleware.NewAuditMiddleware(auditSvc)
	idempotency := middleware.NewIdempotency(container.Redis)

	invitationSvc := platform.NewInvitationService(container.PG)

	// Transactional email (Resend): wires verification/welcome, and — as a
	// byproduct — the password-reset and invitation senders, which have had
	// unimplemented interfaces since before this ran (dev-only token logging).
	// The deletion receipt rides on the same client: it is the last message an
	// erased account or workspace receives, and without Resend it is logged.
	var receiptMailer workspacesecurityPkg.ReceiptMailer
	if resendKey := os.Getenv("RESEND_API_KEY"); resendKey != "" {
		emailFrom := os.Getenv("EMAIL_FROM")
		if emailFrom == "" {
			emailFrom = "Breno <onboarding@resend.dev>"
		}
		emailClient := email.NewClient(resendKey, emailFrom, frontendURL)
		authSvc.SetVerificationSender(emailClient)
		authSvc.SetWelcomeSender(emailClient)
		authSvc.SetPasswordResetSender(emailClient)
		invitationSvc.SetSender(emailClient)
		receiptMailer = emailClient
		log.Info("Transactional email enabled via Resend")
	} else {
		log.Warn("RESEND_API_KEY not set — verification/welcome/reset/invitation emails will only be logged, not sent")
	}
	portabilitySvc := portability.NewService(
		container.PG,
		container.RepoRegistry.DocRepo,
		container.RepoRegistry.EvRepo,
		container.RepoRegistry.AIEntityRepo,
		container.RepoRegistry.AIRelationRepo,
		container.RepoRegistry.AIAnalysisRepo,
		services.NewConnectorContentSink(ingestionSvc),
	)

	authHandler := dochttp.NewAuthHandler(authSvc)
	demoAccessSvc := platform.NewDemoAccessService(container.PG, authSvc)
	demoAccessHandler := dochttp.NewDemoAccessHandler(demoAccessSvc)
	invitationHandler := dochttp.NewInvitationHandler(invitationSvc)
	portabilityHandler := dochttp.NewPortabilityHandler(portabilitySvc)
	// Downloads are GETs, which the group's AuditMiddleware skips, so the
	// handler writes those entries itself.
	portabilityHandler.SetAudit(auditSvc)
	// "Download my data" rides on the same compliance queries the admin DSR
	// export uses, so the two answers to "what do you hold about me" agree.
	adminHandler := dochttp.NewAdminHandler(userSvc, providerSvc, settingsSvc, auditSvc)
	// Runtime AI credential manager: lets the Settings AI panel apply a key to
	// the live generation + embedding providers (no restart) and validate keys.
	// cache on registry changes.
	agentModelResolver := llmrouter.NewResolver(container.PG, credCipher, modelProvider)
	// Your AI accounts (087): the workspace's own keys, tried in order before credits.
	aiAccountsSvc := aiaccounts.NewService(container.PG.Pool, credCipher)
	agentModelResolver.SetAccounts(aiAccountsSvc)
	aiAccountsHandler := aiaccounts.NewHandler(aiAccountsSvc)
	// PE audit item 8 ("Model selection"): chat now respects an org's chosen
	// default provider the same way Agent Runtime agents already do, reusing
	// this same resolver rather than a second one.
	scimHandler := dochttp.NewSCIMHandler(userSvc)

	return &platformSecurity{
		jwtProvider: jwtProvider, credCipher: credCipher,
		authSvc: authSvc, userSvc: userSvc, providerSvc: providerSvc,
		settingsSvc: settingsSvc, auditSvc: auditSvc,
		authMiddleware: authMiddleware, rateLimiter: rateLimiter,
		auditMw: auditMw, idempotency: idempotency,
		invitationSvc: invitationSvc, portabilitySvc: portabilitySvc,
		portabilityHandler: portabilityHandler, authHandler: authHandler,
		demoAccessSvc: demoAccessSvc, demoAccessHandler: demoAccessHandler,
		invitationHandler: invitationHandler, adminHandler: adminHandler,
		scimHandler: scimHandler, aiAccountsSvc: aiAccountsSvc,
		aiAccountsHandler: aiAccountsHandler, agentModelResolver: agentModelResolver,
		receiptMailer: receiptMailer,
	}
}
