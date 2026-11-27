package bootstrap

import (
	"context"
	"log/slog"
	"os"

	appGraph "company-brain/api/internal/application/graph"
	appProvenance "company-brain/api/internal/application/provenance"
	"company-brain/api/internal/application/services"
	connApp "company-brain/api/internal/connector/application"
	connInfra "company-brain/api/internal/connector/infrastructure"
	connIface "company-brain/api/internal/connector/interfaces"
	connOAuth "company-brain/api/internal/connector/oauth"
	"company-brain/api/internal/connector/providers"
	connSched "company-brain/api/internal/connector/scheduler"
	connWebhooks "company-brain/api/internal/connector/webhooks"
	"company-brain/api/internal/domain/repositories"
	domainSearch "company-brain/api/internal/domain/search"
	dochttp "company-brain/api/internal/interfaces/http"
	"company-brain/api/internal/metering"
	"company-brain/api/internal/security"
)

type connectorFramework struct {
	connectorRepo      *connInfra.PostgresConnectorRepository
	connectorRegistry  *connApp.ConnectorRegistry
	connectorEngine    *connApp.SyncEngine
	syncWorkers        *connApp.WorkerPool
	connectorScheduler *connSched.Scheduler
	connectorHandler   *connIface.ConnectorHandler
	syncQueue          *connInfra.PGQueue
	apiBaseURL         string
	cancelWorker       context.CancelFunc
	entityResolver     *appGraph.EntityResolver
}

func initConnectorFramework(container *Container, log *slog.Logger, meterSvc *metering.Service, ingestionSvc *services.DocumentIngestionService, provenanceStore *appProvenance.Store, credCipher *security.Cipher, aiPipeline *services.AIPipelineService, aiWorker *services.AIWorkerService, workerCtx context.Context, graphHandler *dochttp.GraphHandler, repos *repositories.Registry, embedder domainSearch.EmbeddingProvider, frontendURL string) *connectorFramework {
	var cancelWorker context.CancelFunc
	// 12c. Initialize Connector Framework
	connectorRepo := connInfra.NewPostgresConnectorRepository(container.PG.Pool)
	if credCipher != nil {
		connectorRepo.SetCredentialCipher(credCipher)
	}
	connectorRegistry := connApp.NewConnectorRegistry()
	connectorBus := connApp.NewEventBus()

	// Register all provider adapters (providers.All is the one list the
	// catalog-honesty tests also walk).
	for _, newProvider := range providers.All() {
		connectorRegistry.RegisterFactory(newProvider)
	}

	connectorEngine := connApp.NewSyncEngine(connectorRegistry, connectorRepo, connectorBus, log)
	connectorEngine.SetMeter(meterSvc)
	// Feed synced connector content into the ingestion pipeline — this is the
	// Provider → Normalization → AcquisitionRequest → pipeline path; without
	// it, synced items are counted and dropped.
	connectorSink := services.NewConnectorContentSink(ingestionSvc)
	connectorSink.SetProvenanceStore(provenanceStore)
	connectorEngine.SetContentSink(connectorSink)

	// Canonical entity resolution (035): stage 12 maps mentions onto canonical
	// identities (exact → alias → trigram; ambiguous pairs go to the human
	// merge queue) so the graph stops fragmenting into surface forms.
	entityResolver := appGraph.NewEntityResolver(container.PG, log)
	aiPipeline.SetEntityResolver(entityResolver)

	// 11'. Start the AI worker pool now that the pipeline is fully wired.
	cancelWorker = aiWorker.Start(workerCtx)

	// Temporal point-in-time queries (036) read the Postgres edge store.
	graphHandler.SetRelationshipRepo(repos.AIRelationRepo)
	graphHandler.SetMergeService(appGraph.NewMergeService(container.PG, log))
	// P4.5: co-occurrence relationship proposals + embedding merge candidates.
	graphHandler.SetDiscoveryService(appGraph.NewDiscoveryService(container.PG, embedder, log))
	// Durable sync queue (092): every replica runs the scheduler (enqueue is
	// idempotent and serialized in the database, so no leader is needed) and
	// a bounded worker pool that claims jobs under a lease.
	syncCfg := loadSyncSettings(log)
	syncQueue := connInfra.NewPGQueue(container.PG.Pool, syncCfg.queue)
	connectorEngine.SetQueue(syncQueue)
	connectorEngine.SetRouteRecorder(syncQueue)
	connectorEngine.SetMaxBatches(syncCfg.maxBatches)

	// Per-provider request budgets (9A): keep the sync path inside each
	// provider's published API limit rather than learning about it from a 429.
	// Redis is required — a per-process bucket would hand every replica its own
	// full budget, which is the limit this exists to enforce — so without one
	// the engine syncs unbudgeted and says so once.
	if syncCfg.budgetEnabled {
		if container.Redis == nil || container.Redis.Client == nil {
			log.Warn("SYNC_REQUEST_BUDGET is on but there is no Redis; provider request budgets are disabled")
		} else if budget, err := connectorBudget(connectorRegistry, container.Redis.Client, syncCfg, log); err != nil {
			// Not fatal: an unbudgeted sync path still works, it just finds out
			// about a provider's limit the way it used to. Refusing to boot
			// over it would turn a wiring problem into an outage.
			log.Error("could not wire the connector request budget; provider request rates are unbounded",
				slog.Any("error", err))
		} else {
			connectorEngine.SetRequestBudget(budget)
		}
	}
	syncWorkers := connApp.NewWorkerPool(connectorEngine, syncQueue, syncCfg.pool, log)
	connectorScheduler := connSched.NewScheduler(syncQueue, syncCfg.sched, log)
	connectorScheduler.OnEnqueued(syncWorkers.Wake)
	connectorEngine.SetOnEnqueue(syncWorkers.Wake)
	webhookCtl := connWebhooks.NewWebhookController(connectorRegistry, connectorRepo, connectorBus, log)
	webhookCtl.SetSyncRouting(syncQueue, connectorEngine, syncCfg.debounce, syncWorkers.Wake)
	// Slack's message_deleted / message_changed events name one message each;
	// they are applied to that item directly rather than queued as a sync.
	webhookCtl.SetItemApplier(connectorEngine)
	connectorHandler := connIface.NewConnectorHandler(connectorRepo, connectorEngine, connectorRegistry, webhookCtl, log)
	connectorHandler.SetConnectionItems(provenanceStore)

	// "Login with X" OAuth for connectors that support it (GitHub, Slack,
	// the Microsoft family, Salesforce). apiBaseURL must match this
	// deployment's public origin — it's baked into every provider's
	// callback URL and must exactly match what's registered in that
	// provider's own OAuth app settings.
	apiBaseURL := os.Getenv("API_BASE_URL")
	if apiBaseURL == "" {
		apiBaseURL = "http://localhost:8080"
	}
	if oauthStateSigner, err := connOAuth.NewStateSigner(os.Getenv("JWT_SECRET")); err != nil {
		log.Warn("connector OAuth disabled: could not create state signer", "error", err)
	} else {
		connectorHandler.SetOAuth(connOAuth.NewRegistry(apiBaseURL), oauthStateSigner, frontendURL)
	}

	return &connectorFramework{
		connectorRepo: connectorRepo, connectorRegistry: connectorRegistry,
		connectorEngine: connectorEngine, syncWorkers: syncWorkers,
		connectorScheduler: connectorScheduler, connectorHandler: connectorHandler,
		syncQueue: syncQueue, apiBaseURL: apiBaseURL, cancelWorker: cancelWorker, entityResolver: entityResolver,
	}
}
