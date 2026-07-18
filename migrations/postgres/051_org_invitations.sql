-- 051: Organization invitations (PE Phase B).
--
-- Two ways to bring someone into an org, both landing them in the same
-- organization_members table the rest of the system already trusts:
--
--   email invite  — targeted at an address, requires ACCEPTANCE. The invitee must
--                   authenticate as that email and accept; we never create a
--                   passwordless account on their behalf (the old InviteUser did,
--                   which broke as soon as the address already had an account).
--
--   link invite   — an opaque shareable token, requires ADMIN APPROVAL. Whoever
--                   opens it while signed in *requests* to join; an admin approves.
--                   Single-use: one request per token, so approval is per-person.
--
-- Only the SHA-256 of the token is stored; the raw token lives only in the email
-- (email invites) or the copied URL (link invites), mirroring password_reset_tokens.
CREATE TABLE IF NOT EXISTS org_invitations (
    id           UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    org_id       UUID NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    invite_type  VARCHAR(10) NOT NULL,               -- 'email' | 'link'
    email        TEXT,                               -- set for email invites, NULL for link
    role         VARCHAR(50) NOT NULL DEFAULT 'Standard User',
    token_hash   TEXT NOT NULL UNIQUE,               -- sha256(raw token)
    status       VARCHAR(12) NOT NULL DEFAULT 'pending',
                 -- email: pending -> accepted | revoked | expired
                 -- link:  pending -> requested -> approved | revoked | expired
    invited_by   UUID,                               -- admin who created it
    requested_by UUID,                               -- user who opened a link invite
    accepted_by  UUID,                               -- resulting member
    created_at   TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    expires_at   TIMESTAMPTZ NOT NULL,
    resolved_at  TIMESTAMPTZ                          -- when accepted/approved/revoked
);

-- Admin's pending/requested list for an org.
CREATE INDEX IF NOT EXISTS idx_org_invitations_org_status
    ON org_invitations (org_id, status, created_at DESC);

-- One outstanding email invite per address per org: re-inviting replaces rather
-- than piling up. Partial so revoked/accepted rows don't block a fresh invite.
CREATE UNIQUE INDEX IF NOT EXISTS uq_org_invitations_pending_email
    ON org_invitations (org_id, lower(email))
    WHERE invite_type = 'email' AND status = 'pending';
