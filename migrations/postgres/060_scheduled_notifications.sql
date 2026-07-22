-- Scheduled notifications: a user asks an agent (or, later, any other
-- feature) to be notified of something at a specific future date/time. A row
-- here is the "not yet due" half; once due_at passes, the notification
-- scheduler delivers it into the existing `notifications` inbox table
-- (migration 008) and marks this row delivered.
CREATE TABLE IF NOT EXISTS scheduled_notifications (
    id           UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    org_id       UUID NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    user_id      UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    title        VARCHAR(255) NOT NULL,
    message      TEXT NOT NULL,
    due_at       TIMESTAMPTZ NOT NULL,
    status       VARCHAR(20) NOT NULL DEFAULT 'pending', -- pending | delivered | failed
    delivered_at TIMESTAMPTZ,
    created_at   TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);

-- The scheduler's whole query shape is "pending rows due now" — a partial
-- index keeps that cheap indefinitely as delivered history accumulates.
CREATE INDEX IF NOT EXISTS idx_scheduled_notifications_due
    ON scheduled_notifications (due_at)
    WHERE status = 'pending';

CREATE INDEX IF NOT EXISTS idx_scheduled_notifications_org
    ON scheduled_notifications (org_id);
