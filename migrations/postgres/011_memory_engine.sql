-- Migration: 011_memory_engine.sql
-- Description: Create tables for Memory Engine (Working, Long-Term, Org, Conversation, Decision, Execution)

CREATE TABLE memory_records (
    id                  UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    org_id              UUID NOT NULL,
    layer               TEXT NOT NULL, -- 'working' | 'long_term' | 'organizational'
    key                 TEXT NOT NULL,
    value               JSONB NOT NULL,
    status              TEXT NOT NULL, -- 'Observed' | 'Candidate' | 'Validated' | 'Preferred' | 'Contested' | 'Superseded' | 'Archived' | 'Forgotten'
    confidence          FLOAT NOT NULL DEFAULT 1.0,
    corroboration       INT NOT NULL DEFAULT 0,
    freshness           FLOAT NOT NULL DEFAULT 1.0,
    authority           FLOAT NOT NULL DEFAULT 1.0,
    recency             FLOAT NOT NULL DEFAULT 1.0,
    usage_count         INT NOT NULL DEFAULT 0,
    conflict_score      FLOAT NOT NULL DEFAULT 0.0,
    decay_score         FLOAT NOT NULL DEFAULT 1.0,
    provenance          JSONB DEFAULT '{}',
    expires_at          TIMESTAMPTZ,
    last_accessed_at    TIMESTAMPTZ DEFAULT NOW(),
    created_at          TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at          TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (org_id, layer, key)
);

CREATE INDEX idx_memory_records_lookup ON memory_records(org_id, layer, status);
CREATE INDEX idx_memory_records_ttl ON memory_records(expires_at) WHERE expires_at IS NOT NULL;

CREATE TABLE knowledge_signals (
    id                  UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    org_id              UUID NOT NULL,
    entity_id           UUID NOT NULL,
    user_id             UUID,
    signal_type         TEXT NOT NULL, -- 'Confirmed' | 'Rejected' | 'Corrected' | 'Repeated' | 'Ignored' | 'Expired' | 'Escalated'
    question            TEXT,
    raw_score           FLOAT NOT NULL,
    decayed_score       FLOAT NOT NULL,
    created_at          TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_knowledge_signals_query ON knowledge_signals(org_id, entity_id);

CREATE TABLE decision_memory (
    id                      UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    org_id                  UUID NOT NULL,
    decision_name           TEXT NOT NULL,
    description             TEXT,
    decided_by              UUID,
    rationale               TEXT NOT NULL,
    alternatives            JSONB DEFAULT '[]', -- options considered
    rejected_alternatives   JSONB DEFAULT '[]', -- options rejected
    tradeoffs               TEXT,
    expected_outcome        TEXT,
    actual_outcome          TEXT,
    review_date             TIMESTAMPTZ,
    evidence_refs           JSONB DEFAULT '[]', -- list of entity/evidence IDs
    created_at              TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at              TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_decision_memory_org ON decision_memory(org_id, created_at);

CREATE TABLE execution_memory (
    id                  UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    org_id              UUID NOT NULL,
    agent_name          TEXT NOT NULL,
    action_taken        TEXT NOT NULL,
    status              TEXT NOT NULL, -- 'success' | 'failed'
    goal                TEXT NOT NULL,
    plan                JSONB DEFAULT '[]', -- planning steps
    actions             JSONB DEFAULT '[]', -- executed steps
    results             JSONB DEFAULT '{}',
    failures            JSONB DEFAULT '[]',
    retries             INT NOT NULL DEFAULT 0,
    duration_ms         INT NOT NULL DEFAULT 0,
    cost                FLOAT NOT NULL DEFAULT 0.0, -- API token cost
    created_at          TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_execution_memory_org ON execution_memory(org_id, agent_name, status);

CREATE TABLE conversation_memory (
    id                  UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    org_id              UUID NOT NULL,
    session_id          UUID NOT NULL,
    user_id             UUID NOT NULL,
    messages            JSONB NOT NULL DEFAULT '[]',
    turns               JSONB NOT NULL DEFAULT '[]',
    summaries           TEXT,
    topics              JSONB DEFAULT '[]',
    referenced_entities JSONB DEFAULT '[]',
    embeddings          FLOAT8[], -- placeholder for vector index
    created_at          TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at          TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_conversation_memory_session ON conversation_memory(org_id, session_id);
