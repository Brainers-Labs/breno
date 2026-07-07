-- ==============================================================================
-- Company Brain MVP — Migration 018: Adaptive Learning & Memory Consolidation
-- ==============================================================================

CREATE TABLE IF NOT EXISTS memory_feedback (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    memory_id UUID NOT NULL,
    org_id UUID NOT NULL,
    feedback_type TEXT NOT NULL, -- 'thumbs_up', 'thumbs_down', 'correction', 'accepted', 'rejected'
    correction_value TEXT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS memory_consolidation_jobs (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    started_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    finished_at TIMESTAMPTZ,
    promoted_count INT DEFAULT 0,
    pruned_count INT DEFAULT 0,
    duration_ms INT DEFAULT 0
);

CREATE TABLE IF NOT EXISTS memory_decay_history (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    entity_id UUID NOT NULL,
    old_score FLOAT NOT NULL,
    new_score FLOAT NOT NULL,
    reason TEXT NOT NULL,
    timestamp TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS learning_patterns (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    org_id UUID NOT NULL,
    pattern_name TEXT NOT NULL,
    description TEXT,
    pattern_type TEXT NOT NULL, -- 'approval', 'failure', 'bottleneck', 'habit'
    rules JSONB DEFAULT '{}',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS learning_metrics (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    org_id UUID NOT NULL,
    metric_name TEXT NOT NULL,
    value FLOAT NOT NULL,
    timestamp TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
