package bootstrap

import (
	"database/sql"
	"fmt"
	"log/slog"
	"time"

	"company-brain/api/internal/config"
	"company-brain/api/internal/logger"
	_ "github.com/lib/pq"
)

// Container holds global dependency fields wired on startup
type Container struct {
	Config *config.Config
	DB     *sql.DB
}

// NewContainer initializes and maps all backend dependencies
func NewContainer(cfg *config.Config) (*Container, error) {
	log := logger.Log()
	
	// 1. Initialize PostgreSQL Connection Pool
	connStr := fmt.Sprintf("host=%s port=%s user=%s password=%s dbname=%s sslmode=disable",
		cfg.DB.Host, cfg.DB.Port, cfg.DB.User, cfg.DB.Password, cfg.DB.Name)
		
	log.Info("Initializing PostgreSQL connection pool...", slog.String("host", cfg.DB.Host))
	db, err := sql.Open("postgres", connStr)
	if err != nil {
		return nil, fmt.Errorf("failed to open database pool: %w", err)
	}

	// Set connection pool parameters
	db.SetMaxOpenConns(25)
	db.SetMaxIdleConns(5)
	db.SetConnMaxLifetime(5 * time.Minute)

	// Validate connectivity
	if err := db.Ping(); err != nil {
		log.Warn("Failed to establish active postgres ping. Database might be booting.", slog.Any("error", err))
	} else {
		log.Info("PostgreSQL connection pool verified successfully.")
	}

	container := &Container{
		Config: cfg,
		DB:     db,
	}

	return container, nil
}

// Close releases connection pool handles
func (c *Container) Close() {
	log := logger.Log()
	if c.DB != nil {
		log.Info("Closing PostgreSQL connection pool...")
		_ = c.DB.Close()
	}
}
