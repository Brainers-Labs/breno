package bootstrap

import (
	"context"
	"log/slog"
	"os"
	"time"

	"company-brain/api/internal/approvals"
	billingPkg "company-brain/api/internal/billing"
	"company-brain/api/internal/cluster"
	"company-brain/api/internal/config"
	platformadminPkg "company-brain/api/internal/platformadmin"
	pushPkg "company-brain/api/internal/push"
	"company-brain/api/internal/security"
	workspacePkg "company-brain/api/internal/workspace"
)

type pushBilling struct {
	pushSvc        *pushPkg.Service
	pushHandler    *pushPkg.Handler
	billingSvc     *billingPkg.Service
	billingHandler *billingPkg.Handler
	platformSvc    *platformadminPkg.Service
}

func initPushBilling(container *Container, cfg *config.Config, log *slog.Logger, workerCtx context.Context, leaderElector *cluster.Leader, credCipher *security.Cipher, workspaceSvc *workspacePkg.Service, approvalSvc *approvals.Service) *pushBilling {
	// Mobile push notifications (Phase 5 remainder): optional, like every
	// other integration in this file — no Apple/Firebase credentials means
	// push stays off, not a startup failure. Reads a .p8 key file and a
	// Firebase service-account JSON file from disk rather than inlining PEM
	// or JSON content in .env (both are multi-line and awkward there).
	pushCfg := pushPkg.Config{
		APNSKeyID:    os.Getenv("APNS_KEY_ID"),
		APNSTeamID:   os.Getenv("APNS_TEAM_ID"),
		APNSBundleID: os.Getenv("APNS_BUNDLE_ID"),
		APNSSandbox:  os.Getenv("APNS_ENVIRONMENT") != "production",
		FCMProjectID: os.Getenv("FCM_PROJECT_ID"),
	}
	if path := os.Getenv("APNS_PRIVATE_KEY_PATH"); path != "" {
		if b, err := os.ReadFile(path); err == nil { // #nosec G703,G304 -- path is operator configuration
			pushCfg.APNSPrivateKeyPEM = b
		} else {
			log.Warn("push: could not read APNS_PRIVATE_KEY_PATH", "path", path, "error", err)
		}
	}
	if path := os.Getenv("FCM_SERVICE_ACCOUNT_JSON_PATH"); path != "" {
		if b, err := os.ReadFile(path); err == nil { // #nosec G703,G304 -- path is operator configuration
			pushCfg.FCMServiceAccountJSON = b
		} else {
			log.Warn("push: could not read FCM_SERVICE_ACCOUNT_JSON_PATH", "path", path, "error", err)
		}
	}
	pushSvc := pushPkg.NewService(container.PG.Pool, pushCfg, log)
	pushHandler := pushPkg.NewHandler(pushSvc)
	approvalSvc.SetNotifier(pushSvc)

	// Coin wallet (ADR-014, Phase 7 billing): Stripe for USD/global, Paystack
	// for NGN/Nigeria — Stripe doesn't reliably process Nigerian cards, which
	// is the whole reason a second rail exists (ADR-014's Nigeria addendum).
	// Both are optional: no keys means that currency's checkout is
	// unavailable, not a startup failure.
	billingSvc := billingPkg.NewService(container.PG.Pool)
	stripeProvider := billingPkg.NewStripeProvider(
		os.Getenv("STRIPE_SECRET_KEY"), os.Getenv("STRIPE_WEBHOOK_SECRET"),
		envOr("BILLING_SUCCESS_URL", "http://localhost:3000/billing?checkout=success"),
		envOr("BILLING_CANCEL_URL", "http://localhost:3000/billing?checkout=cancelled"),
	)
	paystackProvider := billingPkg.NewPaystackProvider(
		os.Getenv("PAYSTACK_SECRET_KEY"),
		envOr("PAYSTACK_CALLBACK_URL", "http://localhost:3000/billing?checkout=paystack"),
	)
	billingHandler := billingPkg.NewHandler(billingSvc, workspaceSvc, stripeProvider, paystackProvider, log)
	go billingSvc.RunAutoTopUp(workerCtx, stripeProvider, leaderElector, cluster.KeyAutoTopUp, 5*time.Minute, log)

	// Internal admin and monitoring portal (ADR-020). Its reads go through a
	// read-only database role that sees metadata and aggregates only; without
	// that role's password, production leaves the portal off rather than
	// letting it read as the API's own role.
	platformSvc := newPlatformAdmin(cfg, container.PG.Pool, credCipher, billingSvc, log)
	if platformSvc != nil {
		go platformSvc.Run(workerCtx)
	}

	return &pushBilling{
		pushSvc: pushSvc, pushHandler: pushHandler,
		billingSvc: billingSvc, billingHandler: billingHandler,
		platformSvc: platformSvc,
	}
}
