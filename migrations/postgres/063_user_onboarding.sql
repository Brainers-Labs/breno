-- 063: Track whether a user has completed the post-registration feature tour.
-- Nullable/unset means "never completed" — a brand-new user (and every
-- existing user, who never saw a tour that didn't exist yet) sees it once.

ALTER TABLE users ADD COLUMN IF NOT EXISTS onboarding_completed_at TIMESTAMPTZ;
