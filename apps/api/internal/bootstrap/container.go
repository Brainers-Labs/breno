package bootstrap

import (
	"fmt"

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

	// 2. Run Database Migrations on Startup
	log.Info("Running PostgreSQL schema migrations...")
	if err := postgres.RunMigrations(pgClient, log); err != nil {
		pgClient.Close()
		return nil, fmt.Errorf("failed to execute postgres database migrations: %w", err)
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
