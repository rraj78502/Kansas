-- Automations: "when this happens, do that". See docs/plans/automations.md.

CREATE TABLE automations (
    id           BIGSERIAL   PRIMARY KEY,
    name         TEXT        NOT NULL CHECK (length(name) BETWEEN 2 AND 80),
    trigger      TEXT        NOT NULL CHECK (trigger IN ('new_enquiry', 'stage')),
    -- {"sources":[...],"formId":0,"countries":[...],"stages":[...]}
    conditions   JSONB       NOT NULL DEFAULT '{}',
    -- [{"type":"assign","staffIds":[..]}, {"type":"task",...}, {"type":"message","templateId":1}]
    steps        JSONB       NOT NULL DEFAULT '[]',
    enabled      BOOLEAN     NOT NULL DEFAULT false,
    -- Only records saved after this are handled; set each time the rule is switched on.
    active_since TIMESTAMPTZ,
    turn         INT         NOT NULL DEFAULT 0, -- next person for "in turn" assignment
    created_by   BIGINT      REFERENCES admin_users (id) ON DELETE SET NULL,
    updated_by   BIGINT      REFERENCES admin_users (id) ON DELETE SET NULL,
    created_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
    CHECK (NOT enabled OR active_since IS NOT NULL)
);

CREATE TABLE automation_runs (
    id             BIGSERIAL   PRIMARY KEY,
    automation_id  BIGINT      NOT NULL REFERENCES automations (id) ON DELETE CASCADE,
    enquiry_id     BIGINT      REFERENCES enquiries (id) ON DELETE SET NULL,
    application_id BIGINT      REFERENCES applications (id) ON DELETE SET NULL,
    -- 'enquiry:<id>' or 'application:<id>': what it ran for, kept if the record is deleted.
    subject        TEXT        NOT NULL,
    status         TEXT        NOT NULL DEFAULT 'running' CHECK (status IN ('running', 'done', 'partly', 'failed')),
    steps          JSONB       NOT NULL DEFAULT '[]',
    created_at     TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (automation_id, subject)
);
CREATE INDEX automation_runs_recent ON automation_runs (automation_id, created_at DESC);
-- The job looks for stage changes from the last two days.
CREATE INDEX application_events_stage_at ON application_events (at) WHERE field = 'stage';

ALTER TABLE messages ADD COLUMN automation_id BIGINT REFERENCES automations (id) ON DELETE SET NULL;

UPDATE admin_roles SET permissions = array_append(permissions, 'automations.manage'), updated_at = now()
 WHERE name = 'Manager' AND NOT 'automations.manage' = ANY (permissions);
