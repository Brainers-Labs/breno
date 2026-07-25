-- 068: Add user_id to usage_events for per-member usage breakdown.
-- Enables seat-level consumption views for enterprise billing/chargeback.

ALTER TABLE usage_events
  ADD COLUMN user_id UUID;

CREATE INDEX IF NOT EXISTS idx_usage_events_user_metric ON usage_events (org_id, user_id, metric);
