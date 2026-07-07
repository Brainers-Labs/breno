-- Optimize compliance_audits using BRIN (Block Range Index)
CREATE INDEX IF NOT EXISTS idx_compliance_audits_brin_created ON compliance_audits USING brin (created_at);

-- Optimize knowledge_signals using BRIN
CREATE INDEX IF NOT EXISTS idx_knowledge_signals_brin_created ON knowledge_signals USING brin (created_at);

-- Secondary indexing for faster multi-tenant filtering
CREATE INDEX IF NOT EXISTS idx_compliance_audits_org ON compliance_audits(org_id);
CREATE INDEX IF NOT EXISTS idx_knowledge_signals_org ON knowledge_signals(org_id);
