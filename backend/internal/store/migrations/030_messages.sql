-- Email and SMS sent to a student from their record, and reusable templates.

CREATE TABLE message_templates (
    id         BIGSERIAL PRIMARY KEY,
    name       TEXT        NOT NULL,
    channel    TEXT        NOT NULL CHECK (channel IN ('email', 'sms')),
    subject    TEXT        NOT NULL DEFAULT '',
    body       TEXT        NOT NULL,
    archived   BOOLEAN     NOT NULL DEFAULT false,
    created_by BIGINT      REFERENCES admin_users(id) ON DELETE SET NULL,
    updated_by BIGINT      REFERENCES admin_users(id) ON DELETE SET NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX message_templates_name ON message_templates (channel, lower(name)) WHERE NOT archived;

CREATE TABLE messages (
    id          BIGSERIAL PRIMARY KEY,
    enquiry_id  BIGINT      REFERENCES enquiries(id) ON DELETE CASCADE,
    person_key  TEXT        NOT NULL DEFAULT '',
    channel     TEXT        NOT NULL CHECK (channel IN ('email', 'sms')),
    to_addr     TEXT        NOT NULL,
    subject     TEXT        NOT NULL DEFAULT '',
    body        TEXT        NOT NULL,
    template_id BIGINT      REFERENCES message_templates(id) ON DELETE SET NULL,
    -- queued: waiting for email/SMS to be set up; sending; sent; failed;
    -- cancelled by staff; expired (queued for more than 7 days).
    status      TEXT        NOT NULL CHECK (status IN ('queued', 'sending', 'sent', 'failed', 'cancelled', 'expired')),
    error       TEXT        NOT NULL DEFAULT '',
    segments    INT         NOT NULL DEFAULT 0,
    sent_by     BIGINT      REFERENCES admin_users(id) ON DELETE SET NULL,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    sent_at     TIMESTAMPTZ
);
CREATE INDEX messages_enquiry ON messages (enquiry_id, created_at DESC);
CREATE INDEX messages_person ON messages (person_key) WHERE person_key <> '';
CREATE INDEX messages_queued ON messages (channel, created_at) WHERE status = 'queued';
CREATE INDEX messages_created ON messages (created_at DESC);

INSERT INTO message_templates (name, channel, subject, body) VALUES
('Thanks for your enquiry', 'email', 'Thank you for contacting {{office}}',
'Dear {{first_name}},

Thank you for getting in touch with {{office}}. My name is {{staff_name}} and I will be helping you with your study plans.

When would be a good time to talk? You are also welcome to visit our office.

Best regards,
{{staff_name}}
{{office}}
{{office_phone}}'),
('We tried to call you', 'sms', '',
'Namaste {{first_name}}, this is {{staff_name}} from {{office_short}}. We tried to call you about your study plans. Please call us back on {{office_phone}}.'),
('Visit reminder', 'sms', '',
'Hi {{first_name}}, a reminder of your visit to {{office_short}}. If you need to change the time, please call {{office_phone}}.');

UPDATE admin_roles SET permissions = array_append(permissions, 'messages.send'), updated_at = now()
 WHERE name IN ('Manager', 'Counsellor', 'Receptionist') AND NOT 'messages.send' = ANY (permissions);
UPDATE admin_roles SET permissions = array_append(permissions, 'messages.templates'), updated_at = now()
 WHERE name = 'Manager' AND NOT 'messages.templates' = ANY (permissions);
