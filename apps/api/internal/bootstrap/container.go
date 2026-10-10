package bootstrap

import (
	"context"
	"fmt"
	"log/slog"
	"strings"

	"company-brain/api/internal/config"
	"company-brain/api/internal/domain/repositories"
	"company-brain/api/internal/infrastructure/database/neo4j"
	"company-brain/api/internal/infrastructure/database/postgres"
	"company-brain/api/internal/infrastructure/database/redis"
	postgresSearch "company-brain/api/internal/infrastructure/search"
	"company-brain/api/internal/logger"
)

// Container holds global dependency fields wired on startup
type Container struct {
	Config       *config.Config
	PG           *postgres.Client
	Neo4j        *neo4j.Client
	Redis        *redis.Client
	RepoRegistry *repositories.Registry
}

// NewContainer initializes and maps all backend database and repository dependencies
func NewContainer(cfg *config.Config) (*Container, error) {
	log := logger.Log()

	// 1. Initialize PostgreSQL Client Connection Pool
	pgClient, err := postgres.NewClient(cfg, log)
	if err != nil {
		return nil, fmt.Errorf("failed to connect to postgres: %w", err)
	}

	// 2. Schema. In development the API applies migrations itself — one command
	// to get a working database. Everywhere else they are a pre-deploy step
	// (`cmd/migrate`), and the API only verifies that it is not about to serve
	// traffic on a schema it was not built against: production refuses to
	// start, because a running API whose queries reference a column that does
	// not exist fails every request that touches it.
	if cfg.DB.MigrateOnStart {
		log.Info("Running PostgreSQL schema migrations...")
		if err := postgres.RunMigrations(pgClient, log); err != nil {
			pgClient.Close()
			return nil, fmt.Errorf("failed to execute postgres database migrations: %w", err)
		}
	} else if pending, err := postgres.PendingMigrations(context.Background(), pgClient); err != nil {
		pgClient.Close()
		return nil, fmt.Errorf("could not verify the database schema: %w", err)
	} else if len(pending) > 0 {
		const detail = "run `migrate` (apps/api/cmd/migrate) as the migration role before deploying this build"
		if config.IsProduction(cfg.App.Env) {
			pgClient.Close()
			return nil, fmt.Errorf("%w: %d pending (%s); %s",
				postgres.ErrSchemaBehind, len(pending), strings.Join(pending, ", "), detail)
		}
		log.Warn("database schema is behind this build; the API will start anyway because APP_ENV is not production",
			slog.Int("pending", len(pending)), slog.String("files", strings.Join(pending, ", ")))
	}

	// 3. Initialize Neo4j Client Connection Manager
	neoClient, err := neo4j.NewClient(cfg, log)
	if err != nil {
		pgClient.Close()
		return nil, fmt.Errorf("failed to connect to neo4j: %w", err)
	}

	// 4. Initialize Redis Client Connection Manager
	redisClient, err := redis.NewClient(cfg, log)
	if err != nil {
		pgClient.Close()
		neoClient.Close()
		return nil, fmt.Errorf("failed to connect to redis: %w", err)
	}

	// 5. Instantiate Repositories mapping interface segregation rules
	orgRepo := postgres.NewOrganizationRepository(pgClient)
	docRepo := postgres.NewDocumentRepository(pgClient)
	evRepo := postgres.NewEvidenceRepository(pgClient)
	configRepo := postgres.NewConfigurationRepository(pgClient)
	jobRepo := postgres.NewProcessingJobRepository(pgClient)
	graphRepo := neo4j.NewKnowledgeGraphRepository(neoClient)
	cacheRepo := redis.NewCacheRepository(redisClient)
	aiEntityRepo := postgres.NewAIEntityRepository(pgClient)
	aiRelationRepo := postgres.NewAIRelationshipRepository(pgClient)
	aiAnalysisRepo := postgres.NewAIAnalysisResultRepository(pgClient)
	searchRepo := postgresSearch.NewPostgresSearchRepository(pgClient)

	// 6. Bind into centralized Repository Registry to simplify DI constructor noise
	repoRegistry := &repositories.Registry{
		OrgRepo:        orgRepo,
		DocRepo:        docRepo,
		EvRepo:         evRepo,
		JobRepo:        jobRepo,
		GraphRepo:      graphRepo,
		CacheRepo:      cacheRepo,
		ConfigRepo:     configRepo,
		AIEntityRepo:   aiEntityRepo,
		AIRelationRepo: aiRelationRepo,
		AIAnalysisRepo: aiAnalysisRepo,
		SearchRepo:     searchRepo,
	}

	container := &Container{
		Config:       cfg,
		PG:           pgClient,
		Neo4j:        neoClient,
		Redis:        redisClient,
		RepoRegistry: repoRegistry,
	}

	log.Info("Dependency Injection Container initialized successfully")
	return container, nil
}

// Close releases connection pool handles across all datastores
func (c *Container) Close() {
	log := logger.Log()

	if c.Redis != nil {
		log.Info("Releasing Redis connection resources...")
		c.Redis.Close()
	}

	if c.Neo4j != nil {
		log.Info("Releasing Neo4j connection resources...")
		c.Neo4j.Close()
	}

	if c.PG != nil {
		log.Info("Releasing PostgreSQL connection resources...")
		c.PG.Close()
	}
}
