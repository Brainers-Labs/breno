package application

import (
	"context"
	"fmt"
	"log/slog"
	"math"
	"math/rand"
	"time"

	"company-brain/api/internal/connector/domain"
	"github.com/google/uuid"
)

const (
	maxRetryAttempts = 5
	baseBackoffMS    = 500
	maxBackoffMS     = 30_000
)

// Meter records per-org usage for billing (H5.4). Narrow interface so this
// package takes no dependency on the metering package.
type Meter interface {
	Record(ctx context.Context, orgID, metric string, quantity int64)
}

// SyncEngine orchestrates synchronization jobs across all connectors.
// It supports manual, scheduled, and webhook-triggered runs.
type SyncEngine struct {
	registry *ConnectorRegistry
	repo     domain.ConnectorRepository
	bus      *EventBus
	meter    Meter
	log      *slog.Logger
}

// SetMeter enables usage metering of connector sync runs.
func (e *SyncEngine) SetMeter(m Meter) { e.meter = m }

// NewSyncEngine creates an initialised sync engine.
func NewSyncEngine(
	registry *ConnectorRegistry,
	repo domain.ConnectorRepository,
	bus *EventBus,
	log *slog.Logger,
) *SyncEngine {
	return &SyncEngine{
		registry: registry,
		repo:     repo,
		bus:      bus,
		log:      log,
	}
}

// TriggerSync starts a full synchronization for the given connector.
// It creates a SyncJob, resolves the provider, and executes all object-type syncs.
func (e *SyncEngine) TriggerSync(ctx context.Context, orgID, connectorID string) (*domain.SyncJob, error) {
	connector, err := e.repo.GetConnector(ctx, orgID, connectorID)
	if err != nil {
		return nil, fmt.Errorf("engine: connector not found: %w", err)
	}

	provider, err := e.registry.Resolve(connector.ProviderName)
	if err != nil {
		return nil, fmt.Errorf("engine: provider not registered: %w", err)
	}

	cred, err := e.repo.GetCredential(ctx, connectorID)
	if err != nil {
		return nil, fmt.Errorf("engine: failed to load credentials: %w", err)
	}

	cfg, err := e.repo.GetConfiguration(ctx, connectorID)
	if err != nil {
		cfg = &domain.ConnectorConfiguration{ConnectorID: connectorID, Config: map[string]interface{}{}}
	}

	// Create job record
	job := &domain.SyncJob{
		ID:          uuid.NewString(),
		ConnectorID: connectorID,
		OrgID:       orgID,
		State:       domain.SyncJobQueued,
		CreatedAt:   time.Now(),
	}
	if err := e.repo.CreateSyncJob(ctx, job); err != nil {
		return nil, fmt.Errorf("engine: failed to create sync job: %w", err)
	}

	if e.meter != nil {
		e.meter.Record(ctx, orgID, "connector_sync", 1)
	}

	// Publish start event
	e.bus.Publish(Event{
		Type:        EventConnectorStarted,
		ConnectorID: connectorID,
		OrgID:       orgID,
		Payload:     map[string]interface{}{"job_id": job.ID},
	})

	// Execute synchronization asynchronously
	go e.runSync(context.Background(), job, connector, provider, cred, cfg)

	return job, nil
}

// runSync is the async execution core that coordinates all object-type syncs.
func (e *SyncEngine) runSync(
	ctx context.Context,
	job *domain.SyncJob,
	connector *domain.Connector,
	provider domain.ConnectorProvider,
	cred *domain.ConnectorCredential,
	cfg *domain.ConnectorConfiguration,
) {
	now := time.Now()
	job.State = domain.SyncJobRunning
	job.StartedAt = &now
	_ = e.repo.UpdateSyncJob(ctx, job)
	_ = e.repo.UpdateConnectorState(ctx, connector.ID, domain.StateSyncing)

	if err := provider.Initialize(ctx, cfg); err != nil {
		e.failJob(ctx, job, connector.ID, connector.OrgID, err)
		return
	}
	if err := provider.Authenticate(ctx, cred); err != nil {
		e.failJob(ctx, job, connector.ID, connector.OrgID, err)
		return
	}

	caps := provider.Capabilities()

	objectTypes := e.resolveObjectTypes(caps)
	for _, objType := range objectTypes {
		cp, _ := e.repo.GetCheckpoint(ctx, connector.ID, objType)
		if cp == nil {
			cp = &domain.SyncCheckpoint{ConnectorID: connector.ID, ObjectType: objType}
		}

		result, err := e.syncObjectWithRetry(ctx, job, provider, objType, cp)
		if err != nil {
			e.appendLog(ctx, job.ID, connector.ID, "error", fmt.Sprintf("[%s] sync failed: %v", objType, err))
			job.ItemsFailed++
			continue
		}

		job.ItemsProcessed += result.ItemsTotal
		job.ItemsProcessed -= result.ItemsSkipped
		job.APICallsCount++

		// Persist the new checkpoint
		if result.NewCheckpoint != "" {
			cp.CheckpointValue = result.NewCheckpoint
			cp.UpdatedAt = time.Now()
			_ = e.repo.SaveCheckpoint(ctx, cp)
			e.bus.Publish(Event{
				Type:        EventCheckpointUpdated,
				ConnectorID: connector.ID,
				OrgID:       connector.OrgID,
				Payload:     map[string]interface{}{"object_type": objType, "checkpoint": result.NewCheckpoint},
			})
		}

		e.appendLog(ctx, job.ID, connector.ID, "info",
			fmt.Sprintf("[%s] synced %d items", objType, result.ItemsTotal))
	}

	// Mark job completed
	finished := time.Now()
	job.State = domain.SyncJobCompleted
	job.FinishedAt = &finished
	_ = e.repo.UpdateSyncJob(ctx, job)
	_ = e.repo.UpdateConnectorState(ctx, connector.ID, domain.StateHealthy)

	// Update health record
	health := &domain.ConnectorHealth{
		ConnectorID:       connector.ID,
		LastSuccessSync:   &finished,
		AverageDurationMS: int(finished.Sub(now).Milliseconds()),
		UpdatedAt:         time.Now(),
	}
	_ = e.repo.SaveHealth(ctx, health)

	e.bus.Publish(Event{
		Type:        EventSyncCompleted,
		ConnectorID: connector.ID,
		OrgID:       connector.OrgID,
		Payload:     map[string]interface{}{"job_id": job.ID, "items_processed": job.ItemsProcessed},
	})
	e.log.Info("sync completed", "connector_id", connector.ID, "items", job.ItemsProcessed)
}

// syncObjectWithRetry executes an object-type sync with exponential backoff on failure.
func (e *SyncEngine) syncObjectWithRetry(
	ctx context.Context,
	job *domain.SyncJob,
	provider domain.ConnectorProvider,
	objectType string,
	checkpoint *domain.SyncCheckpoint,
) (*domain.SyncResult, error) {
	var lastErr error
	for attempt := 0; attempt < maxRetryAttempts; attempt++ {
		if attempt > 0 {
			delay := backoffWithJitter(attempt)
			time.Sleep(delay)
			job.RetryCount++
			job.State = domain.SyncJobRetrying
		}

		result, err := e.dispatchObjectSync(ctx, provider, objectType, checkpoint)
		if err == nil {
			return result, nil
		}
		lastErr = err
		e.log.Warn("sync attempt failed, retrying",
			"object_type", objectType,
			"attempt", attempt+1,
			"error", err,
		)
	}
	return nil, fmt.Errorf("sync failed after %d attempts: %w", maxRetryAttempts, lastErr)
}

// dispatchObjectSync routes to the correct object-type sync method.
func (e *SyncEngine) dispatchObjectSync(
	ctx context.Context,
	provider domain.ConnectorProvider,
	objectType string,
	checkpoint *domain.SyncCheckpoint,
) (*domain.SyncResult, error) {
	switch objectType {
	case "documents":
		return provider.SyncDocuments(ctx, checkpoint)
	case "messages":
		return provider.SyncMessages(ctx, checkpoint)
	case "users":
		return provider.SyncUsers(ctx, checkpoint)
	case "channels":
		return provider.SyncChannels(ctx, checkpoint)
	case "repositories":
		return provider.SyncRepositories(ctx, checkpoint)
	case "issues":
		return provider.SyncIssues(ctx, checkpoint)
	case "attachments":
		return provider.SyncAttachments(ctx, checkpoint)
	case "comments":
		return provider.SyncComments(ctx, checkpoint)
	default:
		return nil, fmt.Errorf("unknown object type: %s", objectType)
	}
}

// resolveObjectTypes returns the active object types for a connector based on its capabilities.
func (e *SyncEngine) resolveObjectTypes(caps domain.ConnectorCapabilities) []string {
	types := []string{}
	types = append(types, "documents")
	if caps.SupportsChannels {
		types = append(types, "channels")
	}
	if caps.SupportsUsers {
		types = append(types, "users")
	}
	// Messages only after channels
	types = append(types, "messages")
	types = append(types, "issues")
	types = append(types, "comments")
	if caps.SupportsAttachments {
		types = append(types, "attachments")
	}
	return types
}

// failJob updates a sync job to failed state and emits a failure event.
func (e *SyncEngine) failJob(ctx context.Context, job *domain.SyncJob, connectorID, orgID string, err error) {
	now := time.Now()
	msg := err.Error()
	job.State = domain.SyncJobFailed
	job.FinishedAt = &now
	job.ErrorMessage = &msg
	_ = e.repo.UpdateSyncJob(ctx, job)
	_ = e.repo.UpdateConnectorState(ctx, connectorID, domain.StateError)

	health := &domain.ConnectorHealth{
		ConnectorID:    connectorID,
		LastFailedSync: &now,
		UpdatedAt:      time.Now(),
	}
	_ = e.repo.SaveHealth(ctx, health)

	e.bus.Publish(Event{
		Type:        EventConnectorFailed,
		ConnectorID: connectorID,
		OrgID:       orgID,
		Payload:     map[string]interface{}{"job_id": job.ID, "error": err.Error()},
	})
	e.log.Error("sync failed", "connector_id", connectorID, "error", err)
}

// appendLog writes a timestamped log message into the sync log table.
func (e *SyncEngine) appendLog(ctx context.Context, jobID, connectorID, level, msg string) {
	log := &domain.SyncLog{
		ID:          uuid.NewString(),
		JobID:       &jobID,
		ConnectorID: connectorID,
		LogLevel:    level,
		Message:     msg,
		CreatedAt:   time.Now(),
	}
	_ = e.repo.AppendSyncLog(ctx, log)
}

// backoffWithJitter computes an exponential delay with random jitter.
func backoffWithJitter(attempt int) time.Duration {
	exp := math.Pow(2, float64(attempt))
	baseDelay := float64(baseBackoffMS) * exp
	if baseDelay > maxBackoffMS {
		baseDelay = maxBackoffMS
	}
	jitter := rand.Float64() * baseDelay * 0.2 // ±20% jitter
	return time.Duration(baseDelay+jitter) * time.Millisecond
}
