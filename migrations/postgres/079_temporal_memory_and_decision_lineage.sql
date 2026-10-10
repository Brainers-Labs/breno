-- 079: Temporal memory and decision lineage (Phase 3; docs 06 §6–§9, 07 §3–§4).
--
-- Breno must distinguish what was true, when it was true, when it learned it,
-- and whether it still holds. A remembered fact that changes is superseded —
-- the old version keeps its validity window — instead of being overwritten.

ALTER TABLE memory_records ADD COLUMN IF NOT EXISTS valid_from TIMESTAMPTZ;
ALTER TABLE memory_records ADD COLUMN IF NOT EXISTS valid_until TIMESTAMPTZ;
-- When Breno learned it (vs when it became true).
ALTER TABLE memory_records ADD COLUMN IF NOT EXISTS observed_at TIMESTAMPTZ;
ALTER TABLE memory_records ADD COLUMN IF NOT EXISTS supersedes UUID REFERENCES memory_records(id) ON DELETE SET NULL;
ALTER TABLE memory_records ADD COLUMN IF NOT EXISTS superseded_by UUID REFERENCES memory_records(id) ON DELETE SET NULL;
ALTER TABLE memory_records ADD COLUMN IF NOT EXISTS verification TEXT NOT NULL DEFAULT 'unverified';

UPDATE memory_records SET valid_from = created_at WHERE valid_from IS NULL;
UPDATE memory_records SET observed_at = created_at WHERE observed_at IS NULL;
ALTER TABLE memory_records ALTER COLUMN valid_from SET DEFAULT NOW();
ALTER TABLE memory_records ALTER COLUMN observed_at SET DEFAULT NOW();

ALTER TABLE memory_records DROP CONSTRAINT IF EXISTS chk_memory_verification;
ALTER TABLE memory_records ADD CONSTRAINT chk_memory_verification
    CHECK (verification IN ('unverified', 'verified', 'disputed'));
ALTER TABLE memory_records DROP CONSTRAINT IF EXISTS chk_memory_validity;
ALTER TABLE memory_records ADD CONSTRAINT chk_memory_validity
    CHECK (valid_until IS NULL OR valid_from IS NULL OR valid_until >= valid_from);

-- "What was true on <date>" and "what changed since <date>" scans.
CREATE INDEX IF NOT EXISTS idx_memory_records_validity ON memory_records (org_id, valid_from, valid_until);

-- Decisions: when they were made, where they came from, and what they replaced.
ALTER TABLE decision_memory ADD COLUMN IF NOT EXISTS decided_at TIMESTAMPTZ;
ALTER TABLE decision_memory ADD COLUMN IF NOT EXISTS status TEXT NOT NULL DEFAULT 'active';
ALTER TABLE decision_memory ADD COLUMN IF NOT EXISTS supersedes UUID REFERENCES decision_memory(id) ON DELETE SET NULL;
ALTER TABLE decision_memory ADD COLUMN IF NOT EXISTS superseded_by UUID REFERENCES decision_memory(id) ON DELETE SET NULL;
-- e.g. source_type 'meeting' + source_id <meeting id>; 'user' for recorded by hand.
ALTER TABLE decision_memory ADD COLUMN IF NOT EXISTS source_type TEXT NOT NULL DEFAULT 'user';
ALTER TABLE decision_memory ADD COLUMN IF NOT EXISTS source_id TEXT NOT NULL DEFAULT '';

UPDATE decision_memory SET decided_at = created_at WHERE decided_at IS NULL;
ALTER TABLE decision_memory ALTER COLUMN decided_at SET DEFAULT NOW();

ALTER TABLE decision_memory DROP CONSTRAINT IF EXISTS chk_decision_status;
ALTER TABLE decision_memory ADD CONSTRAINT chk_decision_status CHECK (status IN ('active', 'superseded', 'reversed'));

-- A meeting's decision is recorded once, however often the recap is rebuilt.
CREATE UNIQUE INDEX IF NOT EXISTS uq_decision_memory_source
    ON decision_memory (org_id, source_type, source_id, decision_name) WHERE source_id <> '';
CREATE INDEX IF NOT EXISTS idx_decision_memory_decided ON decision_memory (org_id, decided_at DESC);
