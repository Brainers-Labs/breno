-- Demo access links default to three uses, never-expiring-by-time, matching
-- the policy change (links stop when their uses are spent or they are
-- revoked): DemoDefaultMaxUses = 3 and ttl 0 = 'infinity' in the service.
-- The service always passes max_uses explicitly, so this is parity for the
-- schema's stated intent rather than a behavioral change.
ALTER TABLE demo_access_links
    ALTER COLUMN max_uses SET DEFAULT 3;
