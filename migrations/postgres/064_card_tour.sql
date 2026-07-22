-- 064: Track the separate, second onboarding tour for the library item
-- (card) detail page — tabs, share/copy, split view, font size, tags.
-- Independent from users.onboarding_completed_at (063): finishing the main
-- dashboard tour must not skip this one, and vice versa.

ALTER TABLE users ADD COLUMN IF NOT EXISTS card_tour_completed_at TIMESTAMPTZ;
