-- Interested services: what each lead wants (one person can want several
-- things), follow-ups, and a small applications pipeline. A person is
-- identified by person_key: 'e:<email>' or, without an email, 'p:<phone digits>'.

CREATE TABLE services (
    id          BIGSERIAL   PRIMARY KEY,
    name        TEXT        NOT NULL UNIQUE,
    category    TEXT        NOT NULL DEFAULT 'visa'
                CHECK (category IN ('visa', 'admission', 'test-prep', 'documentation', 'other')),
    description TEXT        NOT NULL DEFAULT '',
    public      BOOLEAN     NOT NULL DEFAULT true,
    active      BOOLEAN     NOT NULL DEFAULT true,
    sort        INT         NOT NULL DEFAULT 0,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);

INSERT INTO services (name, category, description, sort) VALUES
  ('Student Visa', 'visa', 'Admission and student visa, start to finish.', 10),
  ('Business Visa', 'visa', '', 20),
  ('Working Visa', 'visa', '', 30),
  ('Job Visa', 'visa', '', 40),
  ('Visitor Visa', 'visa', '', 50),
  ('Dependant / Spouse Visa', 'visa', '', 60),
  ('University Admission only', 'admission', 'Offer letter only; the student applies for the visa.', 70),
  ('IELTS / PTE Classes', 'test-prep', '', 80),
  ('SOP & Documentation', 'documentation', 'Statement of purpose, CV and document checks.', 90),
  ('Visa Refusal Review', 'documentation', 'A second look after a refused visa.', 100);

-- Normalised person key, as the API computes it (see api/interests.go personKey).
CREATE FUNCTION kansas_person_key(email TEXT, phone TEXT) RETURNS TEXT
LANGUAGE sql IMMUTABLE AS $$
  SELECT CASE
    WHEN btrim(coalesce(email, '')) <> '' THEN 'e:' || lower(btrim(email))
    WHEN length(regexp_replace(coalesce(phone, ''), '\D', '', 'g')) >= 7 THEN
      'p:' || CASE
        WHEN regexp_replace(phone, '\D', '', 'g') ~ '^977\d{10}$' THEN substr(regexp_replace(phone, '\D', '', 'g'), 4)
        ELSE regexp_replace(phone, '\D', '', 'g') END
    ELSE '' END
$$;

ALTER TABLE enquiries ADD COLUMN person_key TEXT NOT NULL DEFAULT '';
UPDATE enquiries SET person_key = kansas_person_key(email, phone);
CREATE INDEX enquiries_person_idx ON enquiries (person_key);

CREATE TABLE lead_interests (
    id             BIGSERIAL   PRIMARY KEY,
    person_key     TEXT        NOT NULL,
    enquiry_id     BIGINT      REFERENCES enquiries (id) ON DELETE SET NULL,
    service_id     BIGINT      NOT NULL REFERENCES services (id) ON DELETE RESTRICT,
    country        TEXT        NOT NULL DEFAULT '',
    study_level    TEXT        NOT NULL DEFAULT '',
    course         TEXT        NOT NULL DEFAULT '',
    university     TEXT        NOT NULL DEFAULT '',
    intake         DATE,
    budget_npr     BIGINT      CHECK (budget_npr IS NULL OR budget_npr >= 0),
    priority       TEXT        NOT NULL DEFAULT 'normal' CHECK (priority IN ('low', 'normal', 'high')),
    status         TEXT        NOT NULL DEFAULT 'interested'
                   CHECK (status IN ('interested', 'discussed', 'quoted', 'converted', 'on_hold', 'dropped')),
    drop_reason    TEXT        NOT NULL DEFAULT '',
    owner_id       BIGINT      REFERENCES admin_users (id) ON DELETE SET NULL,
    next_follow_up DATE,
    notes          TEXT        NOT NULL DEFAULT '',
    auto_created   BOOLEAN     NOT NULL DEFAULT false,
    created_by     BIGINT      REFERENCES admin_users (id) ON DELETE SET NULL,
    created_at     TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at     TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX lead_interests_person_idx ON lead_interests (person_key);
CREATE INDEX lead_interests_followup_idx ON lead_interests (next_follow_up)
    WHERE status IN ('interested', 'discussed', 'quoted', 'on_hold');
CREATE INDEX lead_interests_intake_idx ON lead_interests (intake);

CREATE TABLE lead_interest_events (
    id          BIGSERIAL   PRIMARY KEY,
    interest_id BIGINT      NOT NULL REFERENCES lead_interests (id) ON DELETE CASCADE,
    at          TIMESTAMPTZ NOT NULL DEFAULT now(),
    by_user     BIGINT      REFERENCES admin_users (id) ON DELETE SET NULL,
    field       TEXT        NOT NULL,
    old_value   TEXT        NOT NULL DEFAULT '',
    new_value   TEXT        NOT NULL DEFAULT ''
);
CREATE INDEX lead_interest_events_idx ON lead_interest_events (interest_id, at);

CREATE TABLE applications (
    id          BIGSERIAL   PRIMARY KEY,
    interest_id BIGINT      UNIQUE REFERENCES lead_interests (id) ON DELETE SET NULL,
    person_key  TEXT        NOT NULL,
    enquiry_id  BIGINT      REFERENCES enquiries (id) ON DELETE SET NULL,
    service_id  BIGINT      NOT NULL REFERENCES services (id) ON DELETE RESTRICT,
    country     TEXT        NOT NULL DEFAULT '',
    university  TEXT        NOT NULL DEFAULT '',
    course      TEXT        NOT NULL DEFAULT '',
    intake      DATE,
    stage       TEXT        NOT NULL DEFAULT 'documents'
                CHECK (stage IN ('documents', 'applied', 'offer', 'deposit', 'cas_coe', 'visa_lodged',
                                 'visa_granted', 'visa_refused', 'enrolled', 'withdrawn')),
    owner_id    BIGINT      REFERENCES admin_users (id) ON DELETE SET NULL,
    notes       TEXT        NOT NULL DEFAULT '',
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX applications_person_idx ON applications (person_key);
CREATE INDEX applications_stage_idx ON applications (stage);

CREATE TABLE application_events (
    id             BIGSERIAL   PRIMARY KEY,
    application_id BIGINT      NOT NULL REFERENCES applications (id) ON DELETE CASCADE,
    at             TIMESTAMPTZ NOT NULL DEFAULT now(),
    by_user        BIGINT      REFERENCES admin_users (id) ON DELETE SET NULL,
    field          TEXT        NOT NULL,
    old_value      TEXT        NOT NULL DEFAULT '',
    new_value      TEXT        NOT NULL DEFAULT ''
);
CREATE INDEX application_events_idx ON application_events (application_id, at);

-- New permission: manage applications. Manager and Counsellor get it; Admin has '*'.
UPDATE admin_roles SET permissions = array_append(permissions, 'applications.manage'), updated_at = now()
 WHERE name IN ('Manager', 'Counsellor') AND NOT 'applications.manage' = ANY (permissions);
