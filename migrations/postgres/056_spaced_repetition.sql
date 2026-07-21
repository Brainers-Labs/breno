-- 056: Spaced repetition (Phase 2 — feature parity).
--
-- Replaces the inert schedule_for_review boolean with real SM-2 scheduling
-- state, per question. Answering a question in any quiz run records a
-- review: correct answers stretch the interval by the ease factor, wrong
-- ones reset it, and due_at is what "what should I review today" queries.
--
-- due_at semantics: NULL = not in the review rotation yet (never answered,
-- not opted in); <= now = due; > now = scheduled. The old boolean is kept
-- for API compatibility and reinterpreted as "start in the rotation
-- immediately" — existing flagged questions are backfilled as due now
-- rather than silently dropped from the feature they opted into.

ALTER TABLE quiz_questions
    ADD COLUMN IF NOT EXISTS ease_factor      DOUBLE PRECISION NOT NULL DEFAULT 2.5,
    ADD COLUMN IF NOT EXISTS interval_days    DOUBLE PRECISION NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS repetitions      INT NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS due_at           TIMESTAMPTZ,
    ADD COLUMN IF NOT EXISTS last_reviewed_at TIMESTAMPTZ;

UPDATE quiz_questions SET due_at = CURRENT_TIMESTAMP
    WHERE schedule_for_review AND due_at IS NULL;

-- "What's due across my library" runs per org on every review-page load.
CREATE INDEX IF NOT EXISTS idx_quiz_questions_due
    ON quiz_questions (org_id, due_at)
    WHERE due_at IS NOT NULL;
