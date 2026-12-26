-- Office check-in: visitors scan a QR code at reception, get a queue number,
-- and staff work through a live queue. See docs/plans/office-checkin.md.

ALTER TABLE enquiries DROP CONSTRAINT enquiries_source_check;
ALTER TABLE enquiries ADD CONSTRAINT enquiries_source_check
    CHECK (source IN ('contact', 'visa', 'visa-check', 'popup', 'form', 'walk-in'));

CREATE TABLE checkin_counters (
    day  DATE PRIMARY KEY,
    last INT  NOT NULL
);

CREATE TABLE office_visits (
    id           BIGSERIAL   PRIMARY KEY,
    day          DATE        NOT NULL,
    number       INT         NOT NULL,
    token        TEXT        NOT NULL UNIQUE, -- the visitor's own status link
    name         TEXT        NOT NULL,
    phone        TEXT        NOT NULL,
    email        TEXT        NOT NULL DEFAULT '',
    person_key   TEXT        NOT NULL,
    enquiry_id   BIGINT      REFERENCES enquiries (id) ON DELETE SET NULL,
    is_returning BOOLEAN     NOT NULL DEFAULT false,
    reason       TEXT        NOT NULL,
    note         TEXT        NOT NULL DEFAULT '', -- what the visitor typed
    via          TEXT        NOT NULL DEFAULT 'qr' CHECK (via IN ('qr', 'desk')),
    status       TEXT        NOT NULL DEFAULT 'waiting' CHECK (status IN ('waiting', 'with_staff', 'done', 'left')),
    assigned_to  BIGINT      REFERENCES admin_users (id) ON DELETE SET NULL,
    outcome      TEXT        NOT NULL DEFAULT '', -- staff note when closing
    created_by   BIGINT      REFERENCES admin_users (id) ON DELETE SET NULL,
    created_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
    called_at    TIMESTAMPTZ,
    finished_at  TIMESTAMPTZ,
    UNIQUE (day, number)
);
CREATE INDEX office_visits_day_idx ON office_visits (day, status);
CREATE INDEX office_visits_person_idx ON office_visits (person_key);

-- Front desk and advisers work the queue; Managers too. Admin has '*'.
UPDATE admin_roles SET permissions = array_append(permissions, 'checkins.manage'), updated_at = now()
 WHERE name IN ('Manager', 'Counsellor', 'Receptionist') AND NOT 'checkins.manage' = ANY (permissions);
UPDATE admin_roles SET permissions = array_append(permissions, 'checkins.setup'), updated_at = now()
 WHERE name = 'Manager' AND NOT 'checkins.setup' = ANY (permissions);
