package bootstrap

import (
	"context"
	"log/slog"
	"os"
	"time"

	actionsPkg "company-brain/api/internal/actions"
	agentDefsPkg "company-brain/api/internal/agentdefs"
	appProvenance "company-brain/api/internal/application/provenance"
	"company-brain/api/internal/cluster"
	"company-brain/api/internal/config"
	connApp "company-brain/api/internal/connector/application"
	connInfra "company-brain/api/internal/connector/infrastructure"
	nangoPkg "company-brain/api/internal/connector/nango"
	integrationsPkg "company-brain/api/internal/integrations"
	mcpgatewayPkg "company-brain/api/internal/mcpgateway"

	"github.com/google/uuid"
)

type integrationsSubsystem struct {
	integrationsHandler *integrationsPkg.Handler
	nangoWebhook        *integrationsPkg.NangoWebhookHandler
	mcpHandler          *mcpgatewayPkg.Handler
}

func initIntegrationsSubsystem(container *Container, cfg *config.Config, log *slog.Logger, workerCtx context.Context, leaderElector *cluster.Leader, listWorkspaces func(context.Context) ([]uuid.UUID, error), actionsSvc *actionsPkg.Service, agentDefsSvc *agentDefsPkg.Service, connectorEngine *connApp.SyncEngine, provenanceStore *appProvenance.Store, syncQueue *connInfra.PGQueue, connectorRepo *connInfra.PostgresConnectorRepository) *integrationsSubsystem {
	// Connections through self-hosted Nango (ADR-015): auth for 1,000+ APIs,
	// token refresh and the proxy. Actions prefer a workspace's Nango
	// connection over native credentials.
	var integrationsHandler *integrationsPkg.Handler
	var nangoWebhook *integrationsPkg.NangoWebhookHandler
	var mcpHandler *mcpgatewayPkg.Handler
	{
		nangoClient := nangoPkg.New(os.Getenv("NANGO_SERVER_URL"), os.Getenv("NANGO_SECRET_KEY")).WithPublicURL(os.Getenv("NANGO_PUBLIC_SERVER_URL"))
		integrationRepo := integrationsPkg.NewRepository(container.PG.Pool)
		var nangoAPI integrationsPkg.Nango
		if nangoClient != nil {
			nangoAPI = nangoClient
			actionsSvc.SetNango(integrationRepo, nangoClient)
		} else {
			log.Warn("NANGO_SERVER_URL/NANGO_SECRET_KEY unset — third-party connections through Nango are disabled")
		}
		integrationsSvc := integrationsPkg.NewService(nangoAPI, integrationRepo, integrationsPkg.NewPGAudit(container.PG.Pool))
		// Nango connections sync into knowledge through the native provider
		// that knows the API, via Nango's proxy (ADR-015 §3).
		integrationsSvc.SetSyncTrigger(connectorEngine)
		integrationsSvc.SetConnectionItems(provenanceStore)
		if nangoClient != nil {
			connectorEngine.SetProxyBinder(integrationsPkg.NewSyncBinder(integrationRepo, nangoClient))
		}
		integrationsHandler = integrationsPkg.NewHandler(integrationsSvc, func(ctx context.Context, userID, orgID uuid.UUID) (string, string, string) {
			var email, name, orgName string
			_ = container.PG.Pool.QueryRow(ctx, `SELECT COALESCE(u.email, ''), COALESCE(u.name, ''), COALESCE(o.name, '')
			FROM users u, organizations o WHERE u.id = $1 AND o.id = $2`, userID, orgID).Scan(&email, &name, &orgName)
			return email, name, orgName
		})
		// Nango tells us the moment an authorization finishes or a token
		// refresh fails, so a new connection's first sync starts immediately
		// and a broken one is marked Expired without waiting for the hourly
		// reconcile (9B).
		nangoWebhook = integrationsPkg.NewNangoWebhookHandler(log)
		nangoWebhook.SetRouting(syncQueue, connectorRepo, connectorEngine)

		// Governed MCP gateway (ADR-017): remote MCP servers for the long
		// tail of tools. Tools run only once reviewed and enabled, through
		// the same policy → approvals → audit path as every action. Private
		// and local addresses are refused unless explicitly allowed for
		// development (never in production).
		allowPrivate := os.Getenv("MCP_ALLOW_PRIVATE_NETWORKS") == "true" && cfg.App.Env != "production"
		var mcpTokens mcpgatewayPkg.Tokens
		if nangoClient != nil {
			mcpTokens = integrationsPkg.NewTokenSource(integrationRepo, nangoClient)
		}
		mcpSvc := mcpgatewayPkg.NewService(mcpgatewayPkg.NewRepository(container.PG.Pool),
			mcpgatewayPkg.NewClient(mcpgatewayPkg.Options{AllowPrivate: allowPrivate}), mcpTokens, mcpgatewayPkg.NewPGAudit(container.PG.Pool))
		actionsSvc.SetMCP(mcpSvc)
		agentDefsSvc.SetMCP(mcpSvc)
		mcpHandler = mcpgatewayPkg.NewHandler(mcpSvc)

		// Integration maintenance on the leader: reflect connections removed or
		// broken in Nango, and re-check MCP servers so a tool changed since
		// review is switched off without anyone asking. Reduced in 9B to a slow
		// safety net — the intended fast path is a Nango auth webhook — so it
		// runs hourly by default, tunable with INTEGRATIONS_RECONCILE_INTERVAL.
		go func() {
			t := time.NewTicker(envDuration("INTEGRATIONS_RECONCILE_INTERVAL", time.Hour))
			defer t.Stop()
			for {
				select {
				case <-workerCtx.Done():
					return
				case <-t.C:
				}
				leaderElector.DoIfLeader(workerCtx, cluster.KeyIntegrations, func() {
					orgs, err := listWorkspaces(workerCtx)
					if err != nil {
						log.Warn("integration maintenance: list workspaces", "error", err)
						return
					}
					integrationsSvc.ReconcileAll(workerCtx, orgs)
					for _, org := range orgs {
						mcpSvc.RefreshAll(workerCtx, org)
					}
				})
			}
		}()
	}
	return &integrationsSubsystem{
		integrationsHandler: integrationsHandler,
		nangoWebhook:        nangoWebhook,
		mcpHandler:          mcpHandler,
	}
}
