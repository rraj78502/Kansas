-- Bulk email and SMS to a chosen group, with unsubscribe and a do-not-contact list.

CREATE TABLE campaigns (
    id          BIGSERIAL PRIMARY KEY,
    name        TEXT        NOT NULL,
    channel     TEXT        NOT NULL CHECK (channel IN ('email', 'sms')),
    -- Who it goes to: {"kind":"enquiries","statuses":[...],"sources":[...],"country":"","serviceId":0,"from":"","to":""}
    -- or {"kind":"subscribers"}.
    audience    JSONB       NOT NULL DEFAULT '{"kind":"enquiries"}',
    subject     TEXT        NOT NULL DEFAULT '',
    body        TEXT        NOT NULL DEFAULT '',
    status      TEXT        NOT NULL DEFAULT 'draft' CHECK (status IN ('draft', 'sending', 'paused', 'done', 'cancelled')),
    created_by  BIGINT      REFERENCES admin_users(id) ON DELETE SET NULL,
    sent_by     BIGINT      REFERENCES admin_users(id) ON DELETE SET NULL,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    started_at  TIMESTAMPTZ,
    finished_at TIMESTAMPTZ
);

CREATE TABLE campaign_recipients (
    id          BIGSERIAL PRIMARY KEY,
    campaign_id BIGINT      NOT NULL REFERENCES campaigns(id) ON DELETE CASCADE,
    enquiry_id  BIGINT      REFERENCES enquiries(id) ON DELETE SET NULL,
    name        TEXT        NOT NULL DEFAULT '',
    country     TEXT        NOT NULL DEFAULT '',
    course      TEXT        NOT NULL DEFAULT '',
    address     TEXT        NOT NULL,
    token       TEXT        NOT NULL UNIQUE,
    status      TEXT        NOT NULL DEFAULT 'queued' CHECK (status IN ('queued', 'sending', 'sent', 'failed', 'skipped', 'cancelled')),
    error       TEXT        NOT NULL DEFAULT '',
    sent_at     TIMESTAMPTZ,
    unsubscribed_at TIMESTAMPTZ,
    UNIQUE (campaign_id, address)
);
CREATE INDEX campaign_recipients_queue ON campaign_recipients (campaign_id, id) WHERE status = 'queued';

-- Addresses (lower-case email or 10-digit Nepali mobile) never sent campaigns.
CREATE TABLE marketing_optouts (
    id         BIGSERIAL PRIMARY KEY,
    address    TEXT        NOT NULL UNIQUE,
    channel    TEXT        NOT NULL CHECK (channel IN ('email', 'sms')),
    via        TEXT        NOT NULL CHECK (via IN ('link', 'staff')),
    note       TEXT        NOT NULL DEFAULT '',
    created_by BIGINT      REFERENCES admin_users(id) ON DELETE SET NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

UPDATE admin_roles SET permissions = array_append(permissions, 'campaigns.manage'), updated_at = now()
 WHERE name = 'Manager' AND NOT 'campaigns.manage' = ANY (permissions);
