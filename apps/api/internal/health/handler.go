package health

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"time"

	driver "github.com/neo4j/neo4j-go-driver/v5/neo4j"
	"company-brain/api/internal/infrastructure/database/neo4j"
	"company-brain/api/internal/infrastructure/database/postgres"
	"company-brain/api/internal/infrastructure/database/redis"
	"company-brain/api/internal/shared/response"
)

type DependencyStatus struct {
	Status  string `json:"status"`
	Latency string `json:"latency"`
	Version string `json:"version,omitempty"`
}

type HealthHandler struct {
	startTime   time.Time
	version     string
	gitCommit   string
	buildTime   string
	environment string
	serviceName string
	pg          *postgres.Client
	neo         *neo4j.Client
	redis       *redis.Client
}

// NewHealthHandler creates an extended healthcheck route handler
func NewHealthHandler(
	version, gitCommit, buildTime, env, service string,
	pg *postgres.Client,
	neo *neo4j.Client,
	rdb *redis.Client,
) *HealthHandler {
	return &HealthHandler{
		startTime:   time.Now(),
		version:     version,
		gitCommit:   gitCommit,
		buildTime:   buildTime,
		environment: env,
		serviceName: service,
		pg:          pg,
		neo:         neo,
		redis:       rdb,
	}
}

// ServeHTTP implements the http.Handler interface and reports detailed health of all dependencies
func (h *HealthHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	status := "healthy"
	dependencies := make(map[string]DependencyStatus)

	// 1. Check PostgreSQL Connection
	if h.pg != nil {
		ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
		defer cancel()
		
		start := time.Now()
		err := h.pg.Ping(ctx)
		duration := time.Since(start)

		if err != nil {
			dependencies["postgres"] = DependencyStatus{
				Status:  "down",
				Latency: duration.String(),
			}
			status = "degraded"
		} else {
			dependencies["postgres"] = DependencyStatus{
				Status:  "up",
				Latency: duration.String(),
				Version: "PostgreSQL 17",
			}
		}
	} else {
		dependencies["postgres"] = DependencyStatus{Status: "down", Latency: "0s"}
	}

	// 2. Check Neo4j Connectivity & GDS Plugin (if deep check requested)
	if h.neo != nil {
		ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
		defer cancel()

		start := time.Now()
		err := h.neo.Ping(ctx)
		duration := time.Since(start)

		if err != nil {
			dependencies["neo4j"] = DependencyStatus{
				Status:  "down",
				Latency: duration.String(),
			}
			status = "degraded"
		} else {
			neoVersion := "Neo4j 5.26"
			// Check if this is a deep health check (contains "/deep")
			if strings.Contains(r.URL.Path, "/deep") {
				session := h.neo.Driver.NewSession(ctx, driver.SessionConfig{AccessMode: driver.AccessModeRead})
				defer session.Close(ctx)

				res, errRun := session.Run(ctx, "RETURN gds.version() AS version", nil)
				if errRun != nil {
					dependencies["neo4j"] = DependencyStatus{
						Status:  "up (GDS missing)",
						Latency: duration.String(),
						Version: neoVersion + " (GDS error: " + errRun.Error() + ")",
					}
					status = "degraded" // degrade status since GDS is required for G4
				} else {
					gdsVersion := "unknown"
					if res.Next(ctx) {
						if v, ok := res.Record().Get("version"); ok {
							if vStr, ok := v.(string); ok {
								gdsVersion = vStr
							}
						}
					}
					dependencies["neo4j"] = DependencyStatus{
						Status:  "up",
						Latency: duration.String(),
						Version: fmt.Sprintf("%s (GDS v%s)", neoVersion, gdsVersion),
					}
				}
			} else {
				dependencies["neo4j"] = DependencyStatus{
					Status:  "up",
					Latency: duration.String(),
					Version: neoVersion,
				}
			}
		}
	} else {
		dependencies["neo4j"] = DependencyStatus{Status: "down", Latency: "0s"}
	}

	// 3. Check Redis Connectivity
	if h.redis != nil {
		ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
		defer cancel()

		start := time.Now()
		err := h.redis.Ping(ctx)
		duration := time.Since(start)

		if err != nil {
			dependencies["redis"] = DependencyStatus{
				Status:  "down",
				Latency: duration.String(),
			}
			status = "degraded"
		} else {
			dependencies["redis"] = DependencyStatus{
				Status:  "up",
				Latency: duration.String(),
				Version: "Redis 7",
			}
		}
	} else {
		dependencies["redis"] = DependencyStatus{Status: "down", Latency: "0s"}
	}

	payload := map[string]interface{}{
		"status":       status,
		"service":      h.serviceName,
		"env":          h.environment,
		"version":      h.version,
		"git_commit":   h.gitCommit,
		"build_time":   h.buildTime,
		"uptime":       time.Since(h.startTime).String(),
		"timestamp":    time.Now().UTC().Format(time.RFC3339),
		"dependencies": dependencies,
	}

	statusCode := http.StatusOK
	if status == "degraded" {
		statusCode = http.StatusServiceUnavailable
	}

	response.JSON(w, statusCode, payload, nil)
}
