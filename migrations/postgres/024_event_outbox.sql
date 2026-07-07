-- 024: Transactional outbox.
-- Producers insert events here in the SAME transaction as their state change,
-- so an event is durable iff its state change committed. A leader-elected
-- dispatcher (Postgres advisory lock) drains the table to the in-process bus
-- and marks rows dispatched — at-least-once delivery that survives a crash
-- and permits more than one API replica (only the lock holder dispatches).

CREATE TABLE IF NOT EXISTS event_outbox (
    id             UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    org_id         UUID,
    event_type     VARCHAR(255) NOT NULL,
    payload        JSONB        NOT NULL, -- the full CloudEvent
    created_at     TIMESTAMPTZ  NOT NULL DEFAULT CURRENT_TIMESTAMP,
    dispatched_at  TIMESTAMPTZ,
    attempts       INT          NOT NULL DEFAULT 0,
    last_error     TEXT
);

-- The dispatcher polls undispatched rows oldest-first; a partial index keeps
-- that scan cheap as the dispatched history grows.
CREATE INDEX IF NOT EXISTS idx_event_outbox_undispatched
    ON event_outbox (created_at)
    WHERE dispatched_at IS NULL;
