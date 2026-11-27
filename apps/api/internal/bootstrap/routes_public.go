package bootstrap

import (
	"log/slog"
	"time"

	aiProviders "company-brain/api/internal/ai/providers"
	"company-brain/api/internal/askbreno"
	artifactsPkg "company-brain/api/internal/artifacts"
	"company-brain/api/internal/config"
	"company-brain/api/internal/health"
	dochttp "company-brain/api/internal/interfaces/http"
	"company-brain/api/internal/middleware"
	"company-brain/api/internal/observability/metrics"
	platformadminPkg "company-brain/api/internal/platformadmin"

	"github.com/go-chi/chi/v5"
)

func registerPublicRoutes(r chi.Router, authMiddleware *middleware.AuthMiddleware, rateLimiter *middleware.RateLimiter, cfg *config.Config, container *Container, log *slog.Logger, modelProvider aiProviders.ModelProvider, platformSvc *platformadminPkg.Service, quizHandler *dochttp.QuizHandler, documentHandler *dochttp.DocumentHandler, artifactsHandler *artifactsPkg.Handler) {
	// Health
	healthHandler := health.NewHealthHandler(
		cfg.Build.Version, cfg.Build.GitCommit,
		cfg.Build.BuildTime, cfg.App.Env,
		cfg.Build.Service,
		container.PG, container.Neo4j, container.Redis,
	)
	r.Method("GET", "/health/live", healthHandler)
	r.Method("GET", "/health/ready", healthHandler)

	// Prometheus scrape endpoint — private-network only, keep off ingress
	r.Method("GET", "/metrics", metrics.Handler())

	// The portal and the website's contact form. Both are outside the tenant
	// session middleware: administrators have their own sessions (platformadmin),
	// and the contact form is public and rate-limited.
	// "Ask Breno": answers questions about the product from its own documentation.
	// Public and rate-limited per address, with a daily budget so it cannot run up
	// the model bill; it sees no workspace data. The administrator copy (the same
	// service, plus the portal's own guide) sits behind the portal's session.
	var askSvc *askbreno.Service
	if svc, err := askbreno.New(askModel(modelProvider), askDailyCap()); err != nil {
		log.Error("Ask Breno knowledge failed to load", slog.Any("error", err))
	} else {
		askSvc = svc
		r.With(rateLimiter.LimitAuth(30, time.Hour)).Method("POST", "/public/ask-breno", askSvc.Handler(askbreno.Public))
	}
	if platformSvc != nil {
		platformSvc.Health = healthHandler
		pah := platformadminPkg.NewHandler(platformSvc, rateLimiter.LimitAuth(20, 10*time.Minute))
		if askSvc != nil {
			pah.SetAsker(askSvc.Handler(askbreno.Admin))
		}
		r.Route("/platform-admin", pah.Routes)
		r.With(rateLimiter.LimitAuth(5, time.Hour)).Post("/contact", pah.PublicContact)
	}
	r.Group(func(r chi.Router) {
		r.Use(authMiddleware.Authenticate)
		r.Use(authMiddleware.RequirePermission("system", "manage"))
		r.Method("GET", "/health/deep", healthHandler)
	})

	// Public quiz-taking ("Share Challenge") — no auth: the unguessable share
	// token in migration 055 is the entire access control. Rate-limited like
	// the pre-auth routes so a token can't be brute-forced or scraped.
	r.Group(func(r chi.Router) {
		r.Use(rateLimiter.LimitAuth(30, time.Minute))
		r.Get("/quiz/shared/{token}", quizHandler.GetSharedQuiz)
		r.Get("/documents/shared/{token}", documentHandler.GetSharedDocument)
		r.Get("/artifacts/shared/{token}", artifactsHandler.Shared)
	})

}
