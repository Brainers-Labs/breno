-- 030: make DLQ writes idempotent per event.
--
-- The outbox dispatcher moves an event to the DLQ exactly once, when its retry
-- budget is exhausted. A unique index on event_id lets both the dispatcher and
-- the async bus use ON CONFLICT DO NOTHING so a replica race (or a re-delivered
-- event) cannot produce duplicate DLQ rows.

DELETE FROM event_dlq a
USING event_dlq b
WHERE a.event_id = b.event_id AND a.id < b.id;

CREATE UNIQUE INDEX IF NOT EXISTS uq_event_dlq_event_id ON event_dlq(event_id);
