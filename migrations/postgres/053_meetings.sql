-- 053: Meeting minutes (PE Phase E).
--
-- A meeting is captured from a transcript (pasted/uploaded, or produced by the
-- existing transcription pipeline from uploaded audio). The LLM turns it into a
-- summary, a list of decisions, and action items with owners. The transcript is
-- also ingested as a normal document (document_id) so it becomes searchable
-- knowledge and shows up in the graph — meetings ride the same pipeline as every
-- other capture, they just add the decisions/action-items structure on top.
CREATE TABLE IF NOT EXISTS meetings (
    id          UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    org_id      UUID NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    title       TEXT NOT NULL,
    transcript  TEXT NOT NULL,
    summary     TEXT NOT NULL DEFAULT '',
    decisions   JSONB NOT NULL DEFAULT '[]',   -- array of decision strings
    document_id UUID,                          -- the ingested transcript document
    created_by  UUID,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE INDEX IF NOT EXISTS idx_meetings_org
    ON meetings (org_id, created_at DESC);

-- Action items are rows (not JSON) because they have their own lifecycle: an
-- owner, and an open/done status a user toggles from the minutes view.
CREATE TABLE IF NOT EXISTS meeting_action_items (
    id         UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    meeting_id UUID NOT NULL REFERENCES meetings(id) ON DELETE CASCADE,
    org_id     UUID NOT NULL,
    text       TEXT NOT NULL,
    owner      TEXT,                            -- free-text name the LLM extracted
    status     VARCHAR(8) NOT NULL DEFAULT 'open' CHECK (status IN ('open','done')),
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE INDEX IF NOT EXISTS idx_action_items_meeting
    ON meeting_action_items (meeting_id, created_at);
