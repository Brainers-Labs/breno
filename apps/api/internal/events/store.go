package events

import (
	"context"
	"encoding/json"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

type EventSourcedStore struct {
	db *pgxpool.Pool
}

func NewEventSourcedStore(db *pgxpool.Pool) *EventSourcedStore {
	return &EventSourcedStore{db: db}
}

func (s *EventSourcedStore) SaveEvent(
	ctx context.Context,
	event *CloudEvent,
	aggregateID string,
	aggregateType string,
	version int,
) error {
	payloadBytes, _ := json.Marshal(event.Data)
	metadataBytes, _ := json.Marshal(event.Metadata)

	_, err := s.db.Exec(ctx, `
		INSERT INTO event_store (
			id, org_id, aggregate_id, aggregate_type, event_version, event_type, payload, metadata, causation_id, correlation_id, trace_id, actor, source, created_at
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14)`,
		uuid.MustParse(event.ID), event.OrgID, aggregateID, aggregateType, version, event.Type, payloadBytes, metadataBytes,
		event.CausationID, event.CorrelationID, event.TraceID, event.Actor, event.Source, event.Time,
	)
	return err
}

func (s *EventSourcedStore) ReplayAggregate(
	ctx context.Context,
	orgID uuid.UUID,
	aggregateID string,
	aggregateType string,
) (int, []byte, []*CloudEvent, error) {
	// Replay from latest snapshot if available (CTO optimization)
	var startVersion int
	var snapshotState []byte

	row := s.db.QueryRow(ctx, `
		SELECT snapshot_version, state
		FROM event_snapshots
		WHERE org_id = $1 AND aggregate_id = $2 AND aggregate_type = $3
		ORDER BY snapshot_version DESC
		LIMIT 1`, orgID, aggregateID, aggregateType)

	err := row.Scan(&startVersion, &snapshotState)
	if err != nil {
		startVersion = 0
	}

	// Fetch subsequent events
	rows, errQuery := s.db.Query(ctx, `
		SELECT id, org_id, aggregate_id, aggregate_type, event_version, event_type, payload, metadata, causation_id, correlation_id, trace_id, actor, source, created_at
		FROM event_store
		WHERE org_id = $1 AND aggregate_id = $2 AND aggregate_type = $3 AND event_version > $4
		ORDER BY event_version ASC`, orgID, aggregateID, aggregateType, startVersion)
	if errQuery != nil {
		return startVersion, snapshotState, nil, errQuery
	}
	defer rows.Close()

	var events []*CloudEvent
	for rows.Next() {
		var e CloudEvent
		var idVal, causationVal, correlationVal, traceVal uuid.UUID
		var payloadBytes, metadataBytes []byte

		errScan := rows.Scan(
			&idVal, &e.OrgID, &aggregateID, &aggregateType, &startVersion, &e.Type, &payloadBytes, &metadataBytes,
			&causationVal, &correlationVal, &traceVal, &e.Actor, &e.Source, &e.Time,
		)
		if errScan == nil {
			e.ID = idVal.String()
			e.CausationID = causationVal
			e.CorrelationID = correlationVal
			e.TraceID = traceVal
			_ = json.Unmarshal(payloadBytes, &e.Data)
			_ = json.Unmarshal(metadataBytes, &e.Metadata)
			events = append(events, &e)
		}
	}

	return startVersion, snapshotState, events, nil
}

func (s *EventSourcedStore) TakeSnapshot(
	ctx context.Context,
	orgID uuid.UUID,
	aggregateID string,
	aggregateType string,
	version int,
	state interface{},
) error {
	stateBytes, _ := json.Marshal(state)
	_, err := s.db.Exec(ctx, `
		INSERT INTO event_snapshots (org_id, aggregate_id, aggregate_type, snapshot_version, state, created_at)
		VALUES ($1, $2, $3, $4, $5, NOW())
		ON CONFLICT (org_id, aggregate_id, aggregate_type, snapshot_version) DO UPDATE SET
			state = EXCLUDED.state,
			created_at = NOW()`,
		orgID, aggregateID, aggregateType, version, stateBytes,
	)
	return err
}
