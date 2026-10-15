package bootstrap

import (
	"context"
	"log/slog"
	"net/url"
	"os"
	"time"

	"company-brain/api/internal/billing"
	"company-brain/api/internal/config"
	"company-brain/api/internal/platformadmin"
	"company-brain/api/internal/security"

	"github.com/jackc/pgx/v5/pgxpool"
)

// newPlatformAdmin builds the admin portal's service, or returns nil when it
// cannot be built safely.
//
// The portal reads across workspaces through the read-only role brainers_platform
// (migration 102). In production that role needs its own password
// (PLATFORM_DB_PASSWORD); without it the portal stays off. Outside production
// the API's own pool is used when the password is unset, so a developer's stack
// works without extra setup: the views still limit what is read.
func newPlatformAdmin(cfg *config.Config, main *pgxpool.Pool, cipher *security.Cipher, bill *billing.Service, log *slog.Logger) *platformadmin.Service {
	pw := os.Getenv("PLATFORM_DB_PASSWORD")
	pool := main
	if pw != "" {
		u := url.URL{
			Scheme: "postgres", User: url.UserPassword(envOr("PLATFORM_DB_USER", "brainers_platform"), pw),
			Host: cfg.DB.Host + ":" + cfg.DB.Port, Path: cfg.DB.Name,
			RawQuery: "sslmode=" + sslModeOrDisable(cfg.DB.SSLMode),
		}
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		cfgp, err := pgxpool.ParseConfig(u.String())
		if err == nil {
			cfgp.MaxConns = 4
			var p *pgxpool.Pool
			if p, err = pgxpool.NewWithConfig(ctx, cfgp); err == nil {
				if err = p.Ping(ctx); err == nil {
					pool = p
				} else {
					p.Close()
				}
			}
		}
		if pool == main {
			log.Error("platform admin: could not connect as the platform role; the portal is disabled", slog.Any("error", err))
			return nil
		}
	} else if cfg.App.Env == "production" {
		log.Warn("platform admin: PLATFORM_DB_PASSWORD is not set, so the admin portal is off")
		return nil
	}
	svc := platformadmin.NewService(pool, main, cipher, log)
	svc.SetBilling(bill)
	return svc
}

func sslModeOrDisable(m string) string {
	if m == "" {
		return "disable"
	}
	return m
}
