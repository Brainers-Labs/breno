-- 103: Per-meeting analysis.
--
-- A meeting already has minutes (a summary, decisions, action items). The
-- analysis goes further: every issue discussed, the proposals, suggestions,
-- feedback, questions and answers around it, the commitments people made and the
-- announcements, each with the words that support it (a verbatim quote, the
-- transcript lines it sits on and, when the transcript carries timestamps, the
-- minute). An owner is recorded only when the transcript states who it is.
--
-- Safe on existing data: the new meeting columns have defaults that describe the
-- meetings already stored (finished, no error), and the new tables start empty.

ALTER TABLE meetings ADD COLUMN IF NOT EXISTS status TEXT NOT NULL DEFAULT 'ready';
ALTER TABLE meetings ADD COLUMN IF NOT EXISTS error TEXT;
-- The day the meeting took place; the minutes and analysis cite it. Falls back
-- to the day the record was created when the person did not say.
ALTER TABLE meetings ADD COLUMN IF NOT EXISTS held_on DATE;
ALTER TABLE meetings ADD COLUMN IF NOT EXISTS duration_seconds INTEGER;

DO $$
BEGIN
    IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'meetings_status_check') THEN
        ALTER TABLE meetings ADD CONSTRAINT meetings_status_check
            CHECK (status IN ('processing', 'ready', 'failed'));
    END IF;
END $$;

CREATE TABLE IF NOT EXISTS meeting_analyses (
    id             UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    meeting_id     UUID NOT NULL UNIQUE REFERENCES meetings(id) ON DELETE CASCADE,
    org_id         UUID NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    status         TEXT NOT NULL DEFAULT 'running' CHECK (status IN ('running', 'completed', 'failed')),
    error          TEXT,
    model          TEXT NOT NULL DEFAULT '',
    prompt_version TEXT NOT NULL DEFAULT '',
    -- how the transcript was read: in this many windows, this many of which failed
    windows_total  INTEGER NOT NULL DEFAULT 0,
    windows_failed INTEGER NOT NULL DEFAULT 0,
    started_at     TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    completed_at   TIMESTAMPTZ
);

CREATE INDEX IF NOT EXISTS idx_meeting_analyses_org ON meeting_analyses (org_id);

CREATE TABLE IF NOT EXISTS meeting_findings (
    id          UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    analysis_id UUID NOT NULL REFERENCES meeting_analyses(id) ON DELETE CASCADE,
    meeting_id  UUID NOT NULL REFERENCES meetings(id) ON DELETE CASCADE,
    org_id      UUID NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    -- document order, so a read returns the findings as the meeting unfolded
    ordinal     INTEGER NOT NULL,
    kind        TEXT NOT NULL CHECK (kind IN (
        'issue', 'decision', 'commitment', 'proposal', 'suggestion', 'feedback',
        'question', 'answer', 'announcement', 'correction', 'risk')),
    topic       TEXT NOT NULL DEFAULT '',
    text        TEXT NOT NULL,
    -- the model's reading of why this matters or what was at stake (issues)
    analysis    TEXT NOT NULL DEFAULT '',
    speaker     TEXT NOT NULL DEFAULT '',
    -- set only when the transcript states who it is; otherwise empty
    owner       TEXT NOT NULL DEFAULT '',
    confidence  TEXT NOT NULL CHECK (confidence IN ('high', 'medium', 'low')),
    -- [{"quote": "...", "line_start": 12, "line_end": 14, "minute": 31}]
    citations   JSONB NOT NULL DEFAULT '[]',
    created_at  TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE INDEX IF NOT EXISTS idx_meeting_findings_meeting ON meeting_findings (meeting_id, ordinal);

-- Same tenant isolation as every other workspace table (100).
DO $$
DECLARE t TEXT;
BEGIN
    FOREACH t IN ARRAY ARRAY['meeting_analyses', 'meeting_findings']
    LOOP
        EXECUTE format('ALTER TABLE %I ENABLE ROW LEVEL SECURITY', t);
        EXECUTE format('ALTER TABLE %I FORCE ROW LEVEL SECURITY', t);
        EXECUTE format('DROP POLICY IF EXISTS %I ON %I', t || '_tenant_isolation', t);
        EXECUTE format('CREATE POLICY %I ON %I USING (org_id = NULLIF(current_setting(''app.current_org'', true), '''')::uuid) WITH CHECK (org_id = NULLIF(current_setting(''app.current_org'', true), '''')::uuid)', t || '_tenant_isolation', t);
    END LOOP;
END $$;
