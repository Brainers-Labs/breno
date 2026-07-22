-- 059: WhatsApp account linking (PE Phase G).
--
-- A phone number must prove ownership before any inbound WhatsApp message from
-- it is trusted as that user's capture: without this, anyone could text a
-- link with the victim's number spoofed and have it ingested into their
-- brain. The user requests a short code from Settings, texts it to the bot
-- number, and the webhook marks the row verified on a match — only then does
-- ResolveOrg route further messages from that number into the org's capture
-- pipeline.
CREATE TABLE IF NOT EXISTS whatsapp_links (
    id                    UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    org_id                UUID NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    user_id               UUID NOT NULL,
    phone_number          VARCHAR(20) NOT NULL,
    link_code             VARCHAR(8) NOT NULL,
    link_code_expires_at  TIMESTAMPTZ NOT NULL,
    verified_at           TIMESTAMPTZ,
    created_at            TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    UNIQUE (phone_number)
);

CREATE INDEX IF NOT EXISTS idx_whatsapp_links_org ON whatsapp_links (org_id);
