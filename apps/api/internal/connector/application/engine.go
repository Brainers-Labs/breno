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
//
// Each synced item arrives as a domain.SourceItem keyed by (connection,
// external id) with its provenance, so an edit at the source updates the
// same knowledge item and a deletion there trashes it (M5).
type ContentSink interface {
	// IngestItem creates, updates, touches or (for a tombstone) trashes the
	// item.
	IngestItem(ctx context.Context, orgID string, item domain.SourceItem) (domain.ItemOutcome, error)
	// ReconcileListing trashes the connection's items of objectType missing
	// from seen — called only with a COMPLETE listing from a successful run.
	ReconcileListing(ctx context.Context, orgID, connectionID, objectType string, seen []string) (int, error)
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

// ingestResult hands a SyncResult's items to the knowledge layer as
// canonical SourceItems with full provenance, applies the deletions the
// source reported, and — only when the provider enumerated every live item
// in this (successful) run — trashes previously synced items missing from
// that listing. Returns (ingested, failed); (0, 0) when there is no sink or
// nothing to do.
func (e *SyncEngine) ingestResult(ctx context.Context, connector *domain.Connector, result *domain.SyncResult) (int, int) {
	if e.sink == nil || result == nil {
		return 0, 0
	}
	var ingested, failed int
	outcomes := map[domain.ItemOutcome]int{}
	// Synced items belong to whoever connected the source (unknown → no
	// owner), never to a user who merely pressed "Sync now".
	creator := ""
	if connector.CreatedBy != nil {
		creator = *connector.CreatedBy
	}
	ctx = docattr.WithSourceType(docattr.WithCreator(ctx, creator), docattr.SourceConnector)
	objectType := result.ObjectType
	if objectType == "" {
		objectType = "documents"
	}
	listed := map[string]bool{}

	ingest := func(it domain.SourceItem) {
		it.ConnectionID, it.Provider, it.ObjectType = connector.ID, connector.ProviderName, objectType
		if it.ExternalID != "" {
			listed[it.ExternalID] = true
		}
		if it.Content == "" && !it.Deleted {
			return
		}
		outcome, err := e.sink.IngestItem(ctx, connector.OrgID, it)
		if err != nil {
			failed++
			e.log.Warn("connector content ingestion failed",
				"connector_id", connector.ID, "provider", connector.ProviderName,
				"item", it.Title, "external_id", it.ExternalID, "error", err)
			return
		}
		outcomes[outcome]++
		if outcome != domain.ItemSkipped {
			ingested++
		}
	}

	for _, d := range result.Documents {
		body := d.Content
		if d.SourceURL != "" {
			body = fmt.Sprintf("Source: %s\n\n%s", d.SourceURL, d.Content)
		}
		ingest(domain.SourceItem{
			ExternalID: d.ExternalID, Title: d.Title, Content: nonBlank(d.Content, fmt.Sprintf("# %s\n\n%s", d.Title, body)),
			SourceURL: d.SourceURL, Author: d.Author, SourceCreatedAt: d.CreatedAt, SourceUpdatedAt: d.UpdatedAt,
			MimeType: d.ContentType,
		})
	}
	for _, is := range result.Issues {
		reporter := is.ReporterName
		if reporter == "" {
			reporter = is.ReporterID
		}
		url := is.SourceURL
		if url == "" {
			url = firstMeta(is.Metadata, "html_url", "web_url", "permalink_url", "url")
		}
		ingest(domain.SourceItem{
			ExternalID: is.ExternalID, Title: is.Title,
			Content: nonBlank(is.Title+is.Description, fmt.Sprintf("# Issue: %s\n\nStatus: %s\nReporter: %s\nUpdated: %s\n\n%s",
				is.Title, is.Status, reporter, is.UpdatedAt.Format(time.RFC3339), is.Description)),
			SourceURL: url, Author: reporter, SourceCreatedAt: is.CreatedAt, SourceUpdatedAt: is.UpdatedAt,
			MimeType: "text/markdown",
		})
	}
	for _, w := range result.WikiPages {
		author := w.AuthorName
		if author == "" {
			author = w.AuthorID
		}
		ingest(domain.SourceItem{
			ExternalID: w.ExternalID, Title: w.Title, Content: nonBlank(w.Content, fmt.Sprintf("# %s\n\n%s", w.Title, w.Content)),
			SourceURL: w.SourceURL, Author: author, SourceCreatedAt: w.CreatedAt, SourceUpdatedAt: w.UpdatedAt,
			MimeType: "text/markdown",
		})
	}

	// Messages are batched into one digest document per channel per sync —
	// individual chat lines are too small to extract knowledge from. Each
	// digest is its own item (keyed by its newest message), linking to the
	// channel.
	if len(result.Messages) > 0 {
		byChannel := map[string][]*domain.CanonicalMessage{}
		var order []string
		for _, m := range result.Messages {
			if _, ok := byChannel[m.ChannelID]; !ok {
				order = append(order, m.ChannelID)
			}
			byChannel[m.ChannelID] = append(byChannel[m.ChannelID], m)
		}
		for _, channelID := range order {
			msgs := byChannel[channelID]
			name := channelID
			if n := msgs[0].Metadata["channel_name"]; n != "" {
				name = n
			}
			var b strings.Builder
			fmt.Fprintf(&b, "# %s conversation digest (%s, %d messages)\n\n",
				name, connector.ProviderName, len(msgs))
			first, last := msgs[0], msgs[0]
			authors := map[string]bool{}
			var authorList []string
			for _, m := range msgs {
				fmt.Fprintf(&b, "- [%s] %s: %s\n",
					m.Timestamp.Format("2006-01-02 15:04"), m.AuthorName, m.Content)
				if m.Timestamp.Before(first.Timestamp) {
					first = m
				}
				if m.Timestamp.After(last.Timestamp) {
					last = m
				}
				if m.AuthorName != "" && !authors[m.AuthorName] {
					authors[m.AuthorName] = true
					authorList = append(authorList, m.AuthorName)
				}
			}
			ingest(domain.SourceItem{
				ExternalID:      fmt.Sprintf("%s-%s-%s", connector.ProviderName, name, msgs[len(msgs)-1].ExternalID),
				Title:           name + " digest",
				Content:         b.String(),
				SourceURL:       firstMeta(last.Metadata, "permalink", "channel_url"),
				Author:          strings.Join(authorList, ", "),
				SourceCreatedAt: first.Timestamp,
				SourceUpdatedAt: last.Timestamp,
				MimeType:        "text/markdown",
			})
		}
	}

	// Deletions the source reported (tombstones).
	for _, id := range result.Deleted {
		if id == "" {
			continue
		}
		ingest(domain.SourceItem{ExternalID: id, Deleted: true})
		delete(listed, id) // a tombstone is not a live item
	}

	// Full-listing reconciliation: ONLY after a complete listing in this
	// successful run (a failed run never reaches here; a partial or capped
	// listing leaves ListingComplete false).
	if result.ListingComplete {
		for _, id := range result.ListedIDs {
			listed[id] = true
		}
		for _, id := range result.Deleted {
			delete(listed, id)
		}
		seen := make([]string, 0, len(listed))
		for id := range listed {
			seen = append(seen, id)
		}
		trashed, err := e.sink.ReconcileListing(ctx, connector.OrgID, connector.ID, objectType, seen)
		if err != nil {
			e.log.Warn("connector reconciliation skipped", "connector_id", connector.ID,
				"object_type", objectType, "error", err)
		} else if trashed > 0 {
			outcomes[domain.ItemTrashed] += trashed
			ingested += trashed
		}
	}
	if len(outcomes) > 0 {
		e.log.Info("connector items applied", "connector_id", connector.ID, "object_type", objectType,
			"created", outcomes[domain.ItemCreated], "updated", outcomes[domain.ItemUpdated],
			"unchanged", outcomes[domain.ItemUnchanged], "trashed", outcomes[domain.ItemTrashed],
			"skipped", outcomes[domain.ItemSkipped], "failed", failed)
	}
	return ingested, failed
}

// nonBlank returns rendered when probe has non-space content, else "".
func nonBlank(probe, rendered string) string {
	if strings.TrimSpace(probe) == "" {
		return ""
	}
	return rendered
}

// firstMeta returns the first non-empty metadata value among keys.
func firstMeta(m map[string]string, keys ...string) string {
	for _, k := range keys {
		if v := m[k]; v != "" {
			return v
		}
	}
	return ""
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
		if errors.Is(err, domain.ErrNotImplemented) {
			// M3 guard: an unimplemented kind never starts working on a
			// retry — skip it without burning the backoff budget.
			return nil, err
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
//
// M3 guard (minimal; the scheduler rewrite replaces this): content kinds
// (documents, messages, issues, comments, attachments) are dispatched only
// when the provider declares them in Capabilities().IngestKinds. Dispatching
// "documents" to issue-only providers (Asana, ClickUp, Zendesk, GitLab,
// Linear, Jira) or message-only ones (Teams, Outlook) used to hit
// NotImplemented and burn 5 retries (~15s) per run; a connects-only
// provider (Google Calendar) now gets no content dispatch at all.
func (e *SyncEngine) resolveObjectTypes(caps domain.ConnectorCapabilities) []string {
	types := []string{}
	if caps.DeclaresKind("documents") {
		types = append(types, "documents")
	}
	if caps.SupportsChannels {
		types = append(types, "channels")
	}
	if caps.SupportsUsers {
		types = append(types, "users")
	}
	// Messages only after channels
	for _, k := range []string{"messages", "issues", "comments"} {
		if caps.DeclaresKind(k) {
			types = append(types, k)
		}
	}
	if caps.SupportsAttachments && caps.DeclaresKind("attachments") {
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
