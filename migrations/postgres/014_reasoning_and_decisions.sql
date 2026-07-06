-- Create agent goals table
CREATE TABLE agent_goals (
    id             UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    org_id         UUID NOT NULL,
    title          TEXT NOT NULL,
    priority       TEXT NOT NULL DEFAULT 'Medium',
    deadline       TIMESTAMPTZ,
    business_value DOUBLE PRECISION DEFAULT 0.0,
    success_metrics JSONB NOT NULL DEFAULT '{}',
    constraints    JSONB NOT NULL DEFAULT '{}',
    owner          TEXT NOT NULL DEFAULT 'System',
    status         TEXT NOT NULL DEFAULT 'Created',
    created_at     TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at     TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- Create agent decisions table
CREATE TABLE agent_decisions (
    id                    UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    org_id                UUID NOT NULL,
    goal_id               UUID REFERENCES agent_goals(id) ON DELETE CASCADE,
    problem_statement     TEXT NOT NULL,
    reasoning_chain       JSONB NOT NULL DEFAULT '{}',
    alternatives_graph    JSONB NOT NULL DEFAULT '{}',
    cost_function         JSONB NOT NULL DEFAULT '{}',
    chosen_strategy       TEXT NOT NULL,
    confidence_metrics    JSONB NOT NULL DEFAULT '{}',
    outcome               TEXT,
    observability_metrics JSONB NOT NULL DEFAULT '{}',
    created_at            TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- Create agent plans table
CREATE TABLE agent_plans (
    id                  UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    org_id              UUID NOT NULL,
    goal_id             UUID REFERENCES agent_goals(id) ON DELETE CASCADE,
    decision_id         UUID REFERENCES agent_decisions(id) ON DELETE CASCADE,
    version             INTEGER NOT NULL DEFAULT 1,
    plan_graph          JSONB NOT NULL DEFAULT '{}',
    objectives          JSONB NOT NULL DEFAULT '{}',
    assumptions         JSONB NOT NULL DEFAULT '{}',
    risks               JSONB NOT NULL DEFAULT '{}',
    explainability_notes JSONB NOT NULL DEFAULT '{}',
    created_at          TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (goal_id, version)
);

-- Create agent reflections table
CREATE TABLE agent_reflections (
    id                     UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    org_id                 UUID NOT NULL,
    workflow_run_id        UUID NOT NULL REFERENCES workflow_runs(id) ON DELETE CASCADE,
    timeline_stage         TEXT NOT NULL DEFAULT 'After',
    prediction_accuracy    DOUBLE PRECISION DEFAULT 1.0,
    execution_accuracy     DOUBLE PRECISION DEFAULT 1.0,
    decision_accuracy      DOUBLE PRECISION DEFAULT 1.0,
    planning_accuracy      DOUBLE PRECISION DEFAULT 1.0,
    grounding_score        DOUBLE PRECISION DEFAULT 1.0,
    counterfactual_analysis JSONB NOT NULL DEFAULT '{}',
    organizational_knowledge JSONB NOT NULL DEFAULT '{}',
    created_at             TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
