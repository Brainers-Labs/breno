package http

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"sync"
	"time"

	appEvents "company-brain/api/internal/events"
	"company-brain/api/internal/shared/response"
	"company-brain/api/internal/shared/types"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

// orgUUIDFromRequest returns the authenticated caller's organization as a UUID.
// Event/graph routes sit behind the auth middleware, so this is always present;
// callers must never take the org from request bodies/queries (that would let
// one tenant act on another's data).
func orgUUIDFromRequest(r *http.Request) (uuid.UUID, bool) {
	reqCtx := types.FromContext(r.Context())
	if reqCtx == nil || reqCtx.Identity == nil || reqCtx.Identity.OrganizationID == uuid.Nil {
		return uuid.Nil, false
	}
	return reqCtx.Identity.OrganizationID, true
}

type EventHandler struct {
	bus           *appEvents.AsynchronousEventBus
	store         *appEvents.EventSourcedStore
	db            *pgxpool.Pool
	mu            sync.RWMutex
	streamClients []chan *appEvents.CloudEvent
}

func NewEventHandler(bus *appEvents.AsynchronousEventBus, store *appEvents.EventSourcedStore, db *pgxpool.Pool) *EventHandler {
	h := &EventHandler{
		bus:           bus,
		store:         store,
		db:            db,
		streamClients: make([]chan *appEvents.CloudEvent, 0),
	}

	types := []appEvents.EventType{
		appEvents.SystemBooted, appEvents.SystemError,
		appEvents.MemoryRecordCreated, appEvents.MemoryDecayed, appEvents.MemoryReinforced, appEvents.MemoryForgotten,
		appEvents.GraphNodeCreated, appEvents.GraphNodeUpdated, appEvents.GraphRelationshipCreated, appEvents.GraphRelationshipUpdated,
		appEvents.WorkflowCreated, appEvents.WorkflowStarted, appEvents.WorkflowCompleted, appEvents.WorkflowFailed,
		appEvents.DocumentUploaded, appEvents.DocumentIngested, appEvents.DocumentDeleted,
		appEvents.ConnectorAdded, appEvents.ConnectorSyncStarted, appEvents.ConnectorSyncCompleted,
		appEvents.PolicyCreated, appEvents.PolicyUpdated, appEvents.DecisionLogged, appEvents.DecisionApproved,
		appEvents.ReasoningStarted, appEvents.ReasoningFinished, appEvents.LearningApplied,
		appEvents.UserActive,
	}

	for _, t := range types {
		bus.Subscribe(t, h.handleEventForSSE)
	}

	return h
}

func (h *EventHandler) handleEventForSSE(ctx context.Context, event *appEvents.CloudEvent) error {
	h.mu.RLock()
	defer h.mu.RUnlock()
	for _, ch := range h.streamClients {
		select {
		case ch <- event:
		default:
		}
	}
	return nil
}

func (h *EventHandler) GetStream(w http.ResponseWriter, r *http.Response) {
	// Abstract HTTP SSE Stream long-poll connection
}

func (h *EventHandler) ServeHTTPStream(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")

	flusher, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "Streaming unsupported", http.StatusInternalServerError)
		return
	}

	clientChan := make(chan *appEvents.CloudEvent, 100)

	h.mu.Lock()
	h.streamClients = append(h.streamClients, clientChan)
	h.mu.Unlock()

	defer func() {
		h.mu.Lock()
		for i, ch := range h.streamClients {
			if ch == clientChan {
				h.streamClients = append(h.streamClients[:i], h.streamClients[i+1:]...)
				break
			}
		}
		h.mu.Unlock()
		close(clientChan)
	}()

	// Flush initial connection
	_, _ = fmt.Fprint(w, "event: connected\ndata: ok\n\n")
	flusher.Flush()

	ticker := time.NewTicker(15 * time.Second)
	defer ticker.Stop()

	for {
		select {
		case <-r.Context().Done():
			return
		case <-ticker.C:
			// Ping check
			_, _ = fmt.Fprint(w, "event: ping\ndata: keepalive\n\n")
			flusher.Flush()
		case event := <-clientChan:
			bytesVal, _ := json.Marshal(event)
			_, _ = fmt.Fprintf(w, "event: %s\ndata: %s\n\n", event.Type, string(bytesVal))
			flusher.Flush()
		}
	}
}

func (h *EventHandler) PostPublish(w http.ResponseWriter, r *http.Request) {
	var payload struct {
		Type    appEvents.EventType    `json:"type"`
		OrgID   string                 `json:"org_id"`
		Subject string                 `json:"subject"`
		Data    map[string]interface{} `json:"data"`
	}

	if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_REQUEST", err.Error(), nil)
		return
	}

	orgUUID, ok := orgUUIDFromRequest(r)
	if !ok {
		response.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "authenticated organization required", nil)
		return
	}

	event := &appEvents.CloudEvent{
		SpecVersion:   "1.0",
		ID:            uuid.New().String(),
		Source:        "cli-publish",
		Type:          payload.Type,
		Subject:       payload.Subject,
		Time:          time.Now(),
		Data:          payload.Data,
		OrgID:         orgUUID,
		CorrelationID: uuid.New(),
		TraceID:       uuid.New(),
	}

	// Persist to Event Sourced Store
	_ = h.store.SaveEvent(r.Context(), event, payload.Subject, "AggregateCLI", 1)

	// Publish to Bus
	h.bus.Publish(r.Context(), event)

	response.JSON(w, http.StatusOK, event, nil)
}

func (h *EventHandler) GetReplay(w http.ResponseWriter, r *http.Request) {
	orgID, ok := orgUUIDFromRequest(r)
	if !ok {
		response.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "authenticated organization required", nil)
		return
	}
	aggID := r.URL.Query().Get("aggregate_id")
	aggType := r.URL.Query().Get("aggregate_type")

	ver, snapshotState, events, err := h.store.ReplayAggregate(r.Context(), orgID, aggID, aggType)
	if err != nil {
		response.Error(w, http.StatusInternalServerError, "INTERNAL_ERROR", err.Error(), nil)
		return
	}

	var rawState map[string]interface{}
	if len(snapshotState) > 0 {
		_ = json.Unmarshal(snapshotState, &rawState)
	}

	response.JSON(w, http.StatusOK, map[string]interface{}{
		"snapshot_version": ver,
		"snapshot_state":   rawState,
		"replayed_events":  events,
	}, nil)
}

func (h *EventHandler) GetTrace(w http.ResponseWriter, r *http.Request) {
	orgID, ok := orgUUIDFromRequest(r)
	if !ok {
		response.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "authenticated organization required", nil)
		return
	}
	corrIDStr := chi.URLParam(r, "correlation_id")
	corrID, err := uuid.Parse(corrIDStr)
	if err != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_REQUEST", "invalid UUID correlation_id", nil)
		return
	}

	// Read event history traces (CTO event trace view)
	rows, errQuery := h.db.Query(r.Context(), `
		SELECT id, event_type, aggregate_id, created_at
		FROM event_store
		WHERE correlation_id = $1 AND org_id = $2
		ORDER BY created_at ASC`, corrID, orgID)
	if errQuery != nil {
		response.JSON(w, http.StatusOK, []interface{}{}, nil)
		return
	}
	defer rows.Close()

	var list []map[string]interface{}
	for rows.Next() {
		var id uuid.UUID
		var eventType, aggID string
		var t time.Time
		if errScan := rows.Scan(&id, &eventType, &aggID, &t); errScan == nil {
			list = append(list, map[string]interface{}{
				"id":           id,
				"event_type":   eventType,
				"aggregate_id": aggID,
				"created_at":   t,
			})
		}
	}

	response.JSON(w, http.StatusOK, list, nil)
}

func (h *EventHandler) GetDLQ(w http.ResponseWriter, r *http.Request) {
	orgID, ok := orgUUIDFromRequest(r)
	if !ok {
		response.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "authenticated organization required", nil)
		return
	}
	rows, errQuery := h.db.Query(r.Context(), `
		SELECT id, org_id, event_id, event_type, payload, error_message, failed_at
		FROM event_dlq
		WHERE org_id = $1
		ORDER BY failed_at DESC`, orgID)
	if errQuery != nil {
		response.JSON(w, http.StatusOK, []interface{}{}, nil)
		return
	}
	defer rows.Close()

	var list []map[string]interface{}
	for rows.Next() {
		var id, orgID, eventID uuid.UUID
		var eventType, errStr string
		var payloadBytes []byte
		var failedAt time.Time

		if errScan := rows.Scan(&id, &orgID, &eventID, &eventType, &payloadBytes, &errStr, &failedAt); errScan == nil {
			var data map[string]interface{}
			_ = json.Unmarshal(payloadBytes, &data)

			list = append(list, map[string]interface{}{
				"id":            id,
				"org_id":        orgID,
				"event_id":      eventID,
				"event_type":    eventType,
				"payload":       data,
				"error_message": errStr,
				"failed_at":     failedAt,
			})
		}
	}
	response.JSON(w, http.StatusOK, list, nil)
}

func (h *EventHandler) GetTriggers(w http.ResponseWriter, r *http.Request) {
	orgID, ok := orgUUIDFromRequest(r)
	if !ok {
		response.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "authenticated organization required", nil)
		return
	}
	rows, errQuery := h.db.Query(r.Context(), `
		SELECT id, org_id, name, event_type_pattern, is_active, created_at
		FROM event_triggers
		WHERE org_id = $1`, orgID)
	if errQuery != nil {
		response.JSON(w, http.StatusOK, []interface{}{}, nil)
		return
	}
	defer rows.Close()

	var list []map[string]interface{}
	for rows.Next() {
		var id, orgID uuid.UUID
		var name, pattern string
		var active bool
		var t time.Time
		if errScan := rows.Scan(&id, &orgID, &name, &pattern, &active, &t); errScan == nil {
			list = append(list, map[string]interface{}{
				"id":                 id,
				"org_id":             orgID,
				"name":               name,
				"event_type_pattern": pattern,
				"is_active":          active,
				"created_at":         t,
			})
		}
	}
	response.JSON(w, http.StatusOK, list, nil)
}

func (h *EventHandler) PostTrigger(w http.ResponseWriter, r *http.Request) {
	// The trigger belongs to the caller's tenant — never taken from the body
	// (see orgUUIDFromRequest note above).
	orgID, ok := orgUUIDFromRequest(r)
	if !ok {
		response.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "authenticated organization required", nil)
		return
	}
	var payload struct {
		Name    string `json:"name"`
		Pattern string `json:"pattern"`
	}
	if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_REQUEST", err.Error(), nil)
		return
	}
	if payload.Name == "" || payload.Pattern == "" {
		response.Error(w, http.StatusBadRequest, "INVALID_REQUEST", "name and pattern are required", nil)
		return
	}

	_, err := h.db.Exec(r.Context(), `
		INSERT INTO event_triggers (org_id, name, event_type_pattern)
		VALUES ($1, $2, $3)`,
		orgID, payload.Name, payload.Pattern,
	)
	if err != nil {
		response.Error(w, http.StatusInternalServerError, "INTERNAL_ERROR", err.Error(), nil)
		return
	}

	response.JSON(w, http.StatusOK, map[string]string{"status": "trigger registered successfully"}, nil)
}
