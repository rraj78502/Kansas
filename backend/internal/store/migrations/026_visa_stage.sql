-- Visa stage: appointments, requests from the visa office, the decision, and
-- the funds check, per application. See docs/plans/visa-stage.md.
-- History is written to application_events so it shows on the application.

CREATE TABLE visas (
    id                BIGSERIAL   PRIMARY KEY,
    application_id    BIGINT      NOT NULL UNIQUE REFERENCES applications (id) ON DELETE CASCADE,
    person_key        TEXT        NOT NULL,
    lodged_on         DATE,
    reference         TEXT        NOT NULL DEFAULT '',     -- staff only
    planned_lodge_on  DATE,
    funds             JSONB       NOT NULL DEFAULT '{}',   -- funding calculator inputs
    funds_note        TEXT        NOT NULL DEFAULT '',
    funds_checked_by  BIGINT      REFERENCES admin_users (id) ON DELETE SET NULL,
    funds_checked_at  TIMESTAMPTZ,
    decision          TEXT        NOT NULL DEFAULT '' CHECK (decision IN ('', 'granted', 'refused', 'withdrawn')),
    decided_on        DATE,
    valid_from        DATE,
    valid_to          DATE,
    enter_by          DATE,
    conditions        TEXT        NOT NULL DEFAULT '',
    refusal_reason    TEXT        NOT NULL DEFAULT '',     -- staff only
    review_possible   BOOLEAN     NOT NULL DEFAULT false,
    review_deadline   DATE,
    notes             TEXT        NOT NULL DEFAULT '',     -- staff only
    created_at        TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at        TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX visas_person_idx ON visas (person_key);

CREATE TABLE visa_appointments (
    id           BIGSERIAL   PRIMARY KEY,
    visa_id      BIGINT      NOT NULL REFERENCES visas (id) ON DELETE CASCADE,
    kind         TEXT        NOT NULL CHECK (kind IN ('biometrics', 'medical', 'submission', 'interview', 'other')),
    starts_at    TIMESTAMPTZ NOT NULL,
    place        TEXT        NOT NULL DEFAULT '',
    bring        TEXT        NOT NULL DEFAULT '',
    student_note TEXT        NOT NULL DEFAULT '',
    status       TEXT        NOT NULL DEFAULT 'booked' CHECK (status IN ('booked', 'attended', 'missed', 'rescheduled', 'cancelled')),
    reminders    SMALLINT    NOT NULL DEFAULT 0,   -- bit 1: 3 days before, bit 2: 1 day before
    created_by   BIGINT      REFERENCES admin_users (id) ON DELETE SET NULL,
    created_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at   TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX visa_appointments_visa_idx ON visa_appointments (visa_id);
CREATE INDEX visa_appointments_when_idx ON visa_appointments (starts_at) WHERE status = 'booked';

CREATE TABLE visa_requests (
    id           BIGSERIAL   PRIMARY KEY,
    visa_id      BIGINT      NOT NULL REFERENCES visas (id) ON DELETE CASCADE,
    received_on  DATE        NOT NULL,
    due_on       DATE        NOT NULL,
    summary      TEXT        NOT NULL DEFAULT '',   -- staff wording of what was asked
    student_text TEXT        NOT NULL DEFAULT '',   -- what the student sees
    status       TEXT        NOT NULL DEFAULT 'open' CHECK (status IN ('open', 'answered', 'closed')),
    answered_on  DATE,
    reminders    SMALLINT    NOT NULL DEFAULT 0,    -- bit 1: 5 days before, bit 2: 2 days before
    created_by   BIGINT      REFERENCES admin_users (id) ON DELETE SET NULL,
    created_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
    CHECK (due_on >= received_on)
);
CREATE INDEX visa_requests_visa_idx ON visa_requests (visa_id);

CREATE TABLE visa_request_documents (
    request_id BIGINT NOT NULL REFERENCES visa_requests (id) ON DELETE CASCADE,
    type_id    BIGINT NOT NULL REFERENCES document_types (id) ON DELETE CASCADE,
    PRIMARY KEY (request_id, type_id)
);

-- Usual waiting time per country. No row: no "delayed" flag for that country.
CREATE TABLE visa_waits (
    country    TEXT        NOT NULL,
    usual_days INT         NOT NULL CHECK (usual_days BETWEEN 1 AND 365),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX visa_waits_country_idx ON visa_waits (kansas_country(country));

-- Open a visa record for applications already at CAS / CoE or lodged.
INSERT INTO visas (application_id, person_key, lodged_on)
SELECT a.id, a.person_key,
       CASE WHEN a.stage = 'visa_lodged' THEN (
           SELECT (max(ev.at) AT TIME ZONE 'Asia/Kathmandu')::date FROM application_events ev
            WHERE ev.application_id = a.id AND ev.field = 'stage' AND ev.new_value = 'visa_lodged') END
FROM applications a WHERE a.stage IN ('cas_coe', 'visa_lodged');

-- Permissions: visas.manage for Manager and Counsellor; visas.view (today's
-- appointments, no reasons or money) also for Receptionist. Admin has '*'.
UPDATE admin_roles SET permissions = array_append(permissions, 'visas.manage'), updated_at = now()
 WHERE name IN ('Manager', 'Counsellor') AND NOT 'visas.manage' = ANY (permissions);
UPDATE admin_roles SET permissions = array_append(permissions, 'visas.view'), updated_at = now()
 WHERE name IN ('Manager', 'Counsellor', 'Receptionist') AND NOT 'visas.view' = ANY (permissions);
