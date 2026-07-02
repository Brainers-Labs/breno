package health

import (
	"context"
	"database/sql"
	"net"
	"net/http"
	"time"

	"company-brain/api/internal/shared/response"
)

type HealthHandler struct {
	startTime    time.Time
	version      string
	gitCommit    string
	buildTime    string
	environment  string
	serviceName  string
	pgDB         *sql.DB
	redisHost    string
	redisPort    string
	neoURI       string
}

// NewHealthHandler creates a healthcheck route handler
func NewHealthHandler(
	version, gitCommit, buildTime, env, service string,
	pgDB *sql.DB,
	redisHost, redisPort, neoURI string,
) *HealthHandler {
	return &HealthHandler{
		startTime:   time.Now(),
		version:     version,
		gitCommit:   gitCommit,
		buildTime:   buildTime,
		environment: env,
		serviceName: service,
		pgDB:        pgDB,
		redisHost:   redisHost,
		redisPort:   redisPort,
		neoURI:      neoURI,
	}
}

// ServeHTTP implements the http.Handler interface
func (h *HealthHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	status := "healthy"
	dependencies := make(map[string]string)

	// 1. Check PostgreSQL Connection
	if h.pgDB != nil {
		ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
		defer cancel()
		if err := h.pgDB.PingContext(ctx); err != nil {
			dependencies["postgres"] = "unhealthy: " + err.Error()
			status = "degraded"
		} else {
			dependencies["postgres"] = "healthy"
		}
	} else {
		dependencies["postgres"] = "not_initialized"
	}

	// 2. Check Redis Port Connectivity
	if h.redisHost != "" {
		addr := net.JoinHostPort(h.redisHost, h.redisPort)
		conn, err := net.DialTimeout("tcp", addr, 2*time.Second)
		if err != nil {
			dependencies["redis"] = "unhealthy: " + err.Error()
			status = "degraded"
		} else {
			_ = conn.Close()
			dependencies["redis"] = "healthy"
		}
	} else {
		dependencies["redis"] = "not_initialized"
	}

	// 3. Check Neo4j Port Connectivity (using bolt schema port)
	if h.neoURI != "" {
		hostPort := "neo4j:7687"
		if len(h.neoURI) > 7 && h.neoURI[:7] == "bolt://" {
			hostPort = h.neoURI[7:]
		}
		
		conn, err := net.DialTimeout("tcp", hostPort, 2*time.Second)
		if err != nil {
			dependencies["neo4j"] = "unhealthy: " + err.Error()
			status = "degraded"
		} else {
			_ = conn.Close()
			dependencies["neo4j"] = "healthy"
		}
	} else {
		dependencies["neo4j"] = "not_initialized"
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
	if status == "unhealthy" {
		statusCode = http.StatusInternalServerError
	}

	response.JSON(w, statusCode, payload, nil)
}
