package neo4j

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"company-brain/api/internal/config"
	"github.com/neo4j/neo4j-go-driver/v5/neo4j"
)

type Client struct {
	Driver neo4j.DriverWithContext
	log    *slog.Logger
}

func NewClient(cfg *config.Config, log *slog.Logger) (*Client, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	driver, err := neo4j.NewDriverWithContext(
		cfg.Neo4j.URI,
		neo4j.BasicAuth(cfg.Neo4j.User, cfg.Neo4j.Password, ""),
	)
	if err != nil {
		return nil, fmt.Errorf("failed to initialize neo4j driver: %w", err)
	}

	// Verify connectivity by running a lightweight query verification
	err = driver.VerifyConnectivity(ctx)
	if err != nil {
		driver.Close(ctx) // #nosec G104 -- best-effort cleanup after the primary error
		return nil, fmt.Errorf("failed to verify neo4j connectivity: %w", err)
	}

	log.Info("Successfully established Neo4j connection pool",
		slog.String("uri", cfg.Neo4j.URI),
		slog.String("user", cfg.Neo4j.User),
	)

	return &Client{
		Driver: driver,
		log:    log,
	}, nil
}

func (c *Client) Close() {
	if c.Driver != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		c.log.Info("Shutting down Neo4j connection pool gracefully")
		_ = c.Driver.Close(ctx)
	}
}

func (c *Client) Ping(ctx context.Context) error {
	if c.Driver == nil {
		return fmt.Errorf("neo4j driver not initialized")
	}
	return c.Driver.VerifyConnectivity(ctx)
}
