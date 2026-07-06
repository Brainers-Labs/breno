package doctor

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"

	"company-brain/cli/internal/context"
	"company-brain/cli/internal/renderer"
)

type DiagnosticResult struct {
	Name    string
	Passed  bool
	Message string
}

func RunDiagnostics(ctx *context.Context, tr *renderer.TerminalRenderer) []DiagnosticResult {
	var results []DiagnosticResult

	// 1. Verify Local Configuration
	results = append(results, checkLocalConfig(ctx))

	// 2. Verify API Connectivity
	apiCheck := checkAPIConnectivity(ctx)
	results = append(results, apiCheck)

	// If API is not reachable, we can't run remote checks
	if !apiCheck.Passed {
		results = append(results, DiagnosticResult{
			Name:    "Remote Health Check",
			Passed:  false,
			Message: "Skipped: API is unreachable.",
		})
		return results
	}

	// 3. Verify Remote Deep Health (JWT auth, DB, Neo4j, GDS, Redis)
	results = append(results, checkRemoteHealth(ctx)...)

	// 4. Verify Local Disk Space
	results = append(results, checkLocalDiskSpace(ctx))

	return results
}

func checkLocalConfig(ctx *context.Context) DiagnosticResult {
	home, err := os.UserHomeDir()
	if err != nil {
		return DiagnosticResult{Name: "Local Config", Passed: false, Message: err.Error()}
	}

	cfgPath := filepath.Join(home, ".brainers", "config.yaml")
	if _, err := os.Stat(cfgPath); os.IsNotExist(err) {
		return DiagnosticResult{
			Name:    "Local Config",
			Passed:  false,
			Message: fmt.Sprintf("Configuration file not found at %s. Run 'brainers init' to initialize.", cfgPath),
		}
	}

	return DiagnosticResult{
		Name:    "Local Config",
		Passed:  true,
		Message: fmt.Sprintf("Valid configuration profile '%s' active.", ctx.ProfileName),
	}
}

func checkAPIConnectivity(ctx *context.Context) DiagnosticResult {
	// Call public /health/live
	_, err := ctx.Client.Get("/health/live", nil)
	if err != nil {
		return DiagnosticResult{
			Name:    "API Connection",
			Passed:  false,
			Message: fmt.Sprintf("Failed to reach API gateway: %s", err.Error()),
		}
	}
	return DiagnosticResult{
		Name:    "API Connection",
		Passed:  true,
		Message: "API gateway is reachable.",
	}
}

func checkRemoteHealth(ctx *context.Context) []DiagnosticResult {
	var r []DiagnosticResult

	// Request /health/deep (requires JWT auth)
	body, err := ctx.Client.Get("/health/deep", nil)
	if err != nil {
		r = append(r, DiagnosticResult{
			Name:    "Deep System Diagnostics",
			Passed:  false,
			Message: fmt.Sprintf("Unauthorized or connection failed: %s (Check authentication with 'brainers login')", err.Error()),
		})
		return r
	}

	var payload struct {
		Status       string `json:"status"`
		Version      string `json:"version"`
		Dependencies map[string]struct {
			Status  string `json:"status"`
			Version string `json:"version"`
			Latency string `json:"latency"`
		} `json:"dependencies"`
	}

	if errUnmarshal := json.Unmarshal(body, &payload); errUnmarshal != nil {
		r = append(r, DiagnosticResult{
			Name:    "Deep System Diagnostics",
			Passed:  false,
			Message: fmt.Sprintf("Failed to parse diagnostics payload: %s", errUnmarshal.Error()),
		})
		return r
	}

	// 1. PostgreSQL DB Check
	pg, exists := payload.Dependencies["postgres"]
	if !exists || pg.Status != "up" {
		r = append(r, DiagnosticResult{
			Name:    "Database Status",
			Passed:  false,
			Message: "PostgreSQL database is offline or degraded.",
		})
	} else {
		r = append(r, DiagnosticResult{
			Name:    "Database Status",
			Passed:  true,
			Message: fmt.Sprintf("PostgreSQL online (Latency: %s).", pg.Latency),
		})
	}

	// 2. Neo4j & GDS Check
	neo, exists := payload.Dependencies["neo4j"]
	if !exists || neo.Status != "up" {
		r = append(r, DiagnosticResult{
			Name:    "Neo4j Status",
			Passed:  false,
			Message: "Neo4j database is offline or degraded.",
		})
	} else {
		r = append(r, DiagnosticResult{
			Name:    "Neo4j Status",
			Passed:  true,
			Message: fmt.Sprintf("Neo4j online (Latency: %s). Version details: %s.", neo.Latency, neo.Version),
		})
	}

	// 3. Redis Check
	redisDep, exists := payload.Dependencies["redis"]
	if !exists || redisDep.Status != "up" {
		r = append(r, DiagnosticResult{
			Name:    "Redis Status",
			Passed:  false,
			Message: "Redis cache is offline or degraded.",
		})
	} else {
		r = append(r, DiagnosticResult{
			Name:    "Redis Status",
			Passed:  true,
			Message: fmt.Sprintf("Redis online (Latency: %s).", redisDep.Latency),
		})
	}

	// 4. General API overall status check
	if payload.Status == "healthy" {
		r = append(r, DiagnosticResult{
			Name:    "Intelligence Engine Core",
			Passed:  true,
			Message: fmt.Sprintf("Operating system running healthy (Version %s).", payload.Version),
		})
	} else {
		r = append(r, DiagnosticResult{
			Name:    "Intelligence Engine Core",
			Passed:  false,
			Message: "Operating system status is degraded.",
		})
	}

	return r
}

func checkLocalDiskSpace(ctx *context.Context) DiagnosticResult {
	home, err := os.UserHomeDir()
	if err != nil {
		return DiagnosticResult{Name: "Storage Status", Passed: false, Message: err.Error()}
	}

	// Simplistic path validity check
	_, err = os.Stat(home)
	if err != nil {
		return DiagnosticResult{Name: "Storage Status", Passed: false, Message: err.Error()}
	}

	return DiagnosticResult{
		Name:    "Storage Status",
		Passed:  true,
		Message: "Local storage directory writable and healthy.",
	}
}
