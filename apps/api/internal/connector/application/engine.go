package application

import (
	"company-brain/api/internal/application/docattr"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"math"
	"math/rand"
	"net/http"
	"strings"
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

// ContentSink hands canonical content pulled by providers to the document
// ingestion pipeline (validate → dedup → store → extract → queue). Narrow
// interface so this package takes no dependency on application/services.
// Without a sink, synced items are counted and then dropped — the connector
// framework syncs into a void.
type ContentSink interface {
	IngestText(ctx context.Context, orgID, provider, filename, content string) error
}

// ProxyBinding is a Nango-backed connection ready to sync (ADR-015): the
// connector (ProviderName is the native provider that knows the API), an
// HTTP client that sends that provider's calls through Nango's proxy, the
// connection details the provider needs, and configuration defaults.
type ProxyBinding struct {
	Connector *domain.Connector
	Client    *http.Client
	Options   map[string]string
	Defaults  map[string]interface{}
}

// ProxyBinder resolves Nango-backed connections. Bind returns (nil, nil)
// when the connector isn't one.
type ProxyBinder interface {
	Bind(ctx context.Context, orgID, connectorID string) (*ProxyBinding, error)
}

// proxied is a provider that can sync through a proxy client
// (providers.Proxied).
type proxied interface {
	UseProxy(client *http.Client, opts map[string]string) error
}

// SyncEngine orchestrates synchronization jobs across all connectors.
// It supports manual, scheduled, and webhook-triggered runs.
type SyncEngine struct {
	registry *ConnectorRegistry
	repo     domain.ConnectorRepository
	bus      *EventBus
	meter    Meter
	sink     ContentSink
	binder   ProxyBinder
	log      *slog.Logger
}

// SetProxyBinder lets Nango-backed connections sync through their native
// providers.
func (e *SyncEngine) SetProxyBinder(b ProxyBinder) { e.binder = b }

// SetMeter enables usage metering of connector sync runs.
func (e *SyncEngine) SetMeter(m Meter) { e.meter = m }

// SetContentSink wires synced content into the ingestion pipeline.
func (e *SyncEngine) SetContentSink(s ContentSink) { e.sink = s }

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
	var proxy *ProxyBinding
	var cred *domain.ConnectorCredential
	connector, err := e.repo.GetConnector(ctx, orgID, connectorID)
	if err != nil {
		nativeErr := err
		// Not a native connector: perhaps a Nango-backed connection.
		if e.binder != nil {
			if proxy, err = e.binder.Bind(ctx, orgID, connectorID); err != nil {
				return nil, fmt.Errorf("engine: %w", err)
			}
		}
		if proxy == nil {
			return nil, fmt.Errorf("engine: connector not found: %w", nativeErr)
		}
		connector = proxy.Connector
	}

	provider, err := e.registry.Resolve(connector.ProviderName)
	if err != nil {
		return nil, fmt.Errorf("engine: provider not registered: %w", err)
	}

	if proxy == nil {
		if cred, err = e.repo.GetCredential(ctx, connectorID); err != nil {
			return nil, fmt.Errorf("engine: failed to load credentials: %w", err)
		}
	} else if _, ok := provider.(proxied); !ok {
		return nil, fmt.Errorf("engine: %s can't sync through a Nango connection yet", connector.ProviderName)
	}

	cfg, err := e.repo.GetConfiguration(ctx, connectorID)
	if err != nil || cfg == nil {
		cfg = &domain.ConnectorConfiguration{ConnectorID: connectorID, Config: map[string]interface{}{}}
	}
	if cfg.Config == nil {
		cfg.Config = map[string]interface{}{}
	}
	if proxy != nil {
		for k, v := range proxy.Defaults {
			if _, set := cfg.Config[k]; !set {
				cfg.Config[k] = v
			}
		}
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
	go e.runSync(context.Background(), job, connector, provider, cred, cfg, proxy)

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
	proxy *ProxyBinding,
) {
	// A provider bug must fail its job, not crash the process (this runs in
	// its own goroutine, where a panic would take the whole API down).
	defer func() {
		if r := recover(); r != nil {
			e.log.Error("sync panicked", "connector_id", connector.ID, "provider", connector.ProviderName, "panic", r)
			e.failJob(ctx, job, connector.ID, connector.OrgID, fmt.Errorf("the %s connector hit an internal error", connector.ProviderName))
		}
	}()
	now := time.Now()
	job.State = domain.SyncJobRunning
	job.StartedAt = &now
	_ = e.repo.UpdateSyncJob(ctx, job)
	_ = e.repo.UpdateConnectorState(ctx, connector.ID, domain.StateSyncing)

	if err := provider.Initialize(ctx, cfg); err != nil {
		e.failJob(ctx, job, connector.ID, connector.OrgID, err)
		return
	}
	if proxy != nil {
		// Nango holds (and refreshes) the credentials; the provider calls
		// its API through the proxy client.
		if err := provider.(proxied).UseProxy(proxy.Client, proxy.Options); err != nil {
			e.failJob(ctx, job, connector.ID, connector.OrgID, err)
			return
		}
	} else if err := provider.Authenticate(ctx, cred); err != nil {
		e.failJob(ctx, job, connector.ID, connector.OrgID, err)
		return
	}

	caps := provider.Capabilities()

	// OAuth access tokens (Microsoft Graph, Salesforce) commonly expire
	// within the hour — long before this connector's next scheduled sync.
	// A single refresh-and-retry per run handles that without burning the
	// exponential-backoff budget on a request that cannot succeed until the
	// token is refreshed, and without hammering the token endpoint if
	// multiple object-type syncs hit the same expired credential.
	refreshedThisRun := false

	objectTypes := e.resolveObjectTypes(caps)
	for _, objType := range objectTypes {
		// GetCheckpoint returns a NON-nil zero-value struct alongside its
		// error on first sync (no row yet) — checking only for nil left
		// ConnectorID empty, which made every SaveCheckpoint below fail on
		// the uuid column and silently disabled incremental sync.
		cp, cpErr := e.repo.GetCheckpoint(ctx, connector.ID, objType)
		if cpErr != nil || cp == nil || cp.ConnectorID == "" {
			cp = &domain.SyncCheckpoint{ConnectorID: connector.ID, ObjectType: objType}
		}

		result, err := e.syncObjectWithRetry(ctx, job, provider, objType, cp)
		if err != nil && errors.Is(err, domain.ErrCredentialExpired) && !refreshedThisRun && proxy == nil {
			refreshedThisRun = true
			if refreshedCred, rerr := provider.RefreshCredentials(ctx, cred); rerr == nil && refreshedCred != nil {
				cred = refreshedCred
				if serr := e.repo.SaveCredential(ctx, cred); serr != nil {
					e.log.Warn("refreshed credential could not be persisted — will need to re-refresh next run",
						"connector_id", connector.ID, "error", serr)
				}
				if aerr := provider.Authenticate(ctx, cred); aerr == nil {
					result, err = e.syncObjectWithRetry(ctx, job, provider, objType, cp)
				}
			} else {
				e.log.Warn("credential refresh failed", "connector_id", connector.ID, "error", rerr)
			}
		}
		if err != nil {
			e.appendLog(ctx, job.ID, connector.ID, "error", fmt.Sprintf("[%s] sync failed: %v", objType, err))
			job.ItemsFailed++
			continue
		}

		// ItemsTotal already excludes skipped items — subtracting ItemsSkipped
		// again drove the counter negative on providers that filter results.
		job.ItemsProcessed += result.ItemsTotal
		job.APICallsCount++

		// Feed synced content into the ingestion pipeline so it becomes
		// documents → evidence → extraction jobs → knowledge graph.
		if ingested, failed := e.ingestResult(ctx, connector, result); ingested+failed > 0 {
			job.ItemsFailed += failed
			e.appendLog(ctx, job.ID, connector.ID, "info",
				fmt.Sprintf("[%s] ingested %d items into pipeline (%d failed)", objType, ingested, failed))
		}

		// Persist the new checkpoint. A failed save must be loud: without a
		// checkpoint every future sync silently degrades to a full re-pull.
		if result.NewCheckpoint != "" {
			cp.CheckpointValue = result.NewCheckpoint
			cp.UpdatedAt = time.Now()
			if err := e.repo.SaveCheckpoint(ctx, cp); err != nil {
				e.log.Error("checkpoint save failed — incremental sync degraded to full re-pull",
					"connector_id", connector.ID, "object_type", objType, "error", err)
				e.appendLog(ctx, job.ID, connector.ID, "error",
					fmt.Sprintf("[%s] checkpoint save failed: %v", objType, err))
			}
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

// ingestResult converts canonical items from a SyncResult into pipeline
// ingestions. Content-hash dedup downstream drops unchanged re-syncs.
// Returns (ingested, failed); (0, 0) when there is no sink or nothing to do.
func (e *SyncEngine) ingestResult(ctx context.Context, connector *domain.Connector, result *domain.SyncResult) (int, int) {
	if e.sink == nil || result == nil {
		return 0, 0
	}
	var ingested, failed int
	// Synced items belong to whoever connected the source (unknown → no
	// owner), never to a user who merely pressed "Sync now".
	creator := ""
	if connector.CreatedBy != nil {
		creator = *connector.CreatedBy
	}
	ctx = docattr.WithSourceType(docattr.WithCreator(ctx, creator), docattr.SourceConnector)

	ingest := func(filename, title, content string) {
		if content == "" {
			return
		}
		if err := e.sink.IngestText(ctx, connector.OrgID, connector.ProviderName, filename, content); err != nil {
			failed++
			e.log.Warn("connector content ingestion failed",
				"connector_id", connector.ID, "provider", connector.ProviderName,
				"item", title, "error", err)
			return
		}
		ingested++
	}

	for _, d := range result.Documents {
		ingest(sanitizeFilename(d.ExternalID)+".md", d.Title, fmt.Sprintf("# %s\n\nSource: %s\n\n%s", d.Title, d.SourceURL, d.Content))
	}
	for _, is := range result.Issues {
		ingest(sanitizeFilename(is.ExternalID)+".md", is.Title,
			fmt.Sprintf("# Issue: %s\n\nStatus: %s\nReporter: %s\nUpdated: %s\n\n%s",
				is.Title, is.Status, is.ReporterID, is.UpdatedAt.Format(time.RFC3339), is.Description))
	}
	for _, w := range result.WikiPages {
		ingest(sanitizeFilename(w.ExternalID)+".md", w.Title, fmt.Sprintf("# %s\n\n%s", w.Title, w.Content))
	}

	// Messages are batched into one digest document per channel per sync —
	// individual chat lines are too small to extract knowledge from, and a
	// digest keeps the dedup/document model intact.
	if len(result.Messages) > 0 {
		byChannel := map[string][]*domain.CanonicalMessage{}
		for _, m := range result.Messages {
			byChannel[m.ChannelID] = append(byChannel[m.ChannelID], m)
		}
		for channelID, msgs := range byChannel {
			name := channelID
			if n := msgs[0].Metadata["channel_name"]; n != "" {
				name = n
			}
			var b strings.Builder
			fmt.Fprintf(&b, "# %s conversation digest (%s, %d messages)\n\n",
				name, connector.ProviderName, len(msgs))
			for _, m := range msgs {
				fmt.Fprintf(&b, "- [%s] %s: %s\n",
					m.Timestamp.Format("2006-01-02 15:04"), m.AuthorName, m.Content)
			}
			ingest(
				sanitizeFilename(fmt.Sprintf("%s-%s-%s", connector.ProviderName, name, msgs[len(msgs)-1].ExternalID))+".md",
				name+" digest",
				b.String(),
			)
		}
	}
	return ingested, failed
}

// sanitizeFilename keeps connector external IDs within the ingestion
// pipeline's filename rules (alphanumerics, dash, underscore).
func sanitizeFilename(id string) string {
	var b []rune
	for _, r := range id {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '-', r == '_':
			b = append(b, r)
		default:
			b = append(b, '-')
		}
	}
	if len(b) == 0 {
		return "connector-item"
	}
	return string(b)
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
		if errors.Is(err, domain.ErrCredentialExpired) {
			// Not retryable by backoff — nothing changes about the request
			// until the credential is refreshed. Return immediately so the
			// caller's refresh-and-retry-once path in runSync can act on it.
			return nil, err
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
