-- 044: HNSW iterative scans (P8 load-ladder finding).
--
-- With a plain HNSW scan, ORDER BY distance LIMIT k returns ef_search global
-- candidates BEFORE the org/space filters apply. Once one tenant's vectors
-- are a small share of the table — or corpora are semantically similar
-- across tenants — filtering starves the result set and retrieval silently
-- returns noise. Observed live at the 1k rung: the index walk yielded 2
-- crowd chunks while the exact scan held ten needles at 0.82+ similarity.
--
-- pgvector 0.8 iterative scans keep walking the graph until the LIMIT is
-- satisfied AFTER filtering; relaxed_order trades strict distance order
-- (restored by our ranking blend anyway) for correct recall.
DO $$
BEGIN
    EXECUTE format('ALTER DATABASE %I SET hnsw.iterative_scan = relaxed_order', current_database());
    EXECUTE format('ALTER DATABASE %I SET hnsw.ef_search = 100', current_database());
END $$;
