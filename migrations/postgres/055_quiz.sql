-- 055: Quiz (Personal Edition, PE5 — retention & delight).
--
-- One quiz per document, generated on demand from the card's own content.
-- Questions are rows (not a JSON blob) because "Generate More" appends to
-- them and a manually-created question needs its own identity — the same
-- reasoning meeting_action_items (053) used for action items over decisions.
CREATE TABLE IF NOT EXISTS quizzes (
    id         UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    org_id     UUID NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    doc_id     UUID NOT NULL REFERENCES documents(id) ON DELETE CASCADE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    UNIQUE (doc_id)
);

CREATE TABLE IF NOT EXISTS quiz_questions (
    id                  UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    quiz_id             UUID NOT NULL REFERENCES quizzes(id) ON DELETE CASCADE,
    org_id              UUID NOT NULL,
    question_type       VARCHAR(20) NOT NULL DEFAULT 'multiple_choice',
    question            TEXT NOT NULL,
    options             JSONB NOT NULL DEFAULT '[]',  -- array of option strings
    correct_index       INT NOT NULL DEFAULT 0,
    difficulty          VARCHAR(10) NOT NULL DEFAULT 'medium' CHECK (difficulty IN ('easy','medium','hard')),
    schedule_for_review BOOLEAN NOT NULL DEFAULT false, -- feeds a future spaced-repetition scheduler (PE5); not scheduled yet
    source              VARCHAR(10) NOT NULL DEFAULT 'generated' CHECK (source IN ('generated','manual')),
    created_at          TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE INDEX IF NOT EXISTS idx_quiz_questions_quiz
    ON quiz_questions (quiz_id, created_at);

-- A share token is the entire access control for the public quiz-taking
-- route — unguessable (32 random bytes, hex-encoded) rather than the quiz's
-- own id, so a leaked share link can be revoked without touching the quiz.
CREATE TABLE IF NOT EXISTS quiz_shares (
    token      VARCHAR(64) PRIMARY KEY,
    quiz_id    UUID NOT NULL REFERENCES quizzes(id) ON DELETE CASCADE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);
