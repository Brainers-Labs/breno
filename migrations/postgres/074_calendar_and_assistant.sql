-- 074: Calendar events, reminders direct management, and Assistant Daily Briefing cache (P2).

-- 1. Calendar events synchronized from Google Calendar, Outlook, Zoom, or created directly.
CREATE TABLE IF NOT EXISTS calendar_events (
    id          UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    org_id      UUID NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    user_id     UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    provider    VARCHAR(32) NOT NULL DEFAULT 'manual', -- 'google', 'outlook', 'manual', 'zoom'
    external_id TEXT,
    title       TEXT NOT NULL,
    description TEXT NOT NULL DEFAULT '',
    start_time  TIMESTAMPTZ NOT NULL,
    end_time    TIMESTAMPTZ NOT NULL,
    location    TEXT NOT NULL DEFAULT '',
    meeting_url TEXT NOT NULL DEFAULT '',
    attendees   JSONB NOT NULL DEFAULT '[]',
    status      VARCHAR(20) NOT NULL DEFAULT 'confirmed', -- confirmed | cancelled | tentative
    created_at  TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE INDEX IF NOT EXISTS idx_calendar_events_user_start
    ON calendar_events (user_id, start_time);

CREATE INDEX IF NOT EXISTS idx_calendar_events_org_start
    ON calendar_events (org_id, start_time);

CREATE UNIQUE INDEX IF NOT EXISTS uq_calendar_events_external
    ON calendar_events (org_id, provider, external_id)
    WHERE external_id IS NOT NULL;

-- 2. Daily briefing cache table to store synthesized morning briefings per user per day.
CREATE TABLE IF NOT EXISTS daily_briefings (
    id          UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    org_id      UUID NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    user_id     UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    briefing_date DATE NOT NULL,
    greeting    TEXT NOT NULL DEFAULT '',
    summary     TEXT NOT NULL DEFAULT '',
    payload     JSONB NOT NULL DEFAULT '{}',
    created_at  TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CONSTRAINT uq_daily_briefings_user_date UNIQUE (user_id, briefing_date)
);

CREATE INDEX IF NOT EXISTS idx_daily_briefings_user_date
    ON daily_briefings (user_id, briefing_date DESC);
