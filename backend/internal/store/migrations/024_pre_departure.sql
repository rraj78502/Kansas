-- Pre-departure: getting students with a visa ready to fly.
-- See docs/plans/pre-departure.md.

-- Two new application stages: after the visa, before enrolment.
ALTER TABLE applications DROP CONSTRAINT applications_stage_check;
ALTER TABLE applications ADD CONSTRAINT applications_stage_check CHECK (stage IN
    ('documents', 'applied', 'offer', 'deposit', 'cas_coe', 'visa_lodged', 'visa_granted', 'ready_to_fly', 'departed',
     'visa_refused', 'enrolled', 'withdrawn'));

-- One spelling per country, so "UK", "United Kingdom" and "England" find the same tasks and guide.
CREATE FUNCTION kansas_country(t TEXT) RETURNS TEXT LANGUAGE sql IMMUTABLE AS $$
    SELECT CASE lower(btrim(coalesce(t, '')))
        WHEN 'uk' THEN 'united kingdom' WHEN 'gb' THEN 'united kingdom' WHEN 'great britain' THEN 'united kingdom'
        WHEN 'england' THEN 'united kingdom' WHEN 'scotland' THEN 'united kingdom' WHEN 'wales' THEN 'united kingdom'
        WHEN 'us' THEN 'usa' WHEN 'united states' THEN 'usa' WHEN 'united states of america' THEN 'usa' WHEN 'america' THEN 'usa'
        WHEN 'au' THEN 'australia' WHEN 'ca' THEN 'canada' WHEN 'nz' THEN 'new zealand'
        ELSE lower(btrim(coalesce(t, ''))) END
$$;

-- Group pre-departure briefings at the office or online.
CREATE TABLE departure_briefings (
    id          BIGSERIAL   PRIMARY KEY,
    title       TEXT        NOT NULL,
    starts_at   TIMESTAMPTZ NOT NULL,
    place       TEXT        NOT NULL DEFAULT '',
    notes       TEXT        NOT NULL DEFAULT '',
    created_by  BIGINT      REFERENCES admin_users (id) ON DELETE SET NULL,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- One departure per application.
CREATE TABLE departures (
    id                BIGSERIAL   PRIMARY KEY,
    application_id    BIGINT      NOT NULL UNIQUE REFERENCES applications (id) ON DELETE CASCADE,
    person_key        TEXT        NOT NULL,
    country           TEXT        NOT NULL DEFAULT '',
    city              TEXT        NOT NULL DEFAULT '',
    flight_date       DATE,
    flight_details    TEXT        NOT NULL DEFAULT '',
    arrival_date      DATE,
    accommodation     TEXT        NOT NULL DEFAULT '',
    airport_pickup    TEXT        NOT NULL DEFAULT ''
                      CHECK (airport_pickup IN ('', 'university', 'arranged', 'self', 'not_needed')),
    enrolment_date    DATE,
    emergency_contact TEXT        NOT NULL DEFAULT '',   -- staff only
    briefing_id       BIGINT      REFERENCES departure_briefings (id) ON DELETE SET NULL,
    briefing_attended BOOLEAN     NOT NULL DEFAULT false,
    owner_id          BIGINT      REFERENCES admin_users (id) ON DELETE SET NULL,
    notes             TEXT        NOT NULL DEFAULT '',   -- staff only
    created_at        TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at        TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX departures_person_idx ON departures (person_key);
CREATE INDEX departures_flight_idx ON departures (flight_date);

-- The task lists, managed in the admin. country '' = every country.
CREATE TABLE departure_tasks (
    id        BIGSERIAL PRIMARY KEY,
    key       TEXT      NOT NULL UNIQUE CHECK (key ~ '^[a-z0-9][a-z0-9-]{1,60}$'),
    country   TEXT      NOT NULL DEFAULT '',
    section   TEXT      NOT NULL CHECK (section IN ('documents', 'travel', 'money', 'health', 'packing', 'arrival')),
    label     TEXT      NOT NULL,
    help      TEXT      NOT NULL DEFAULT '',
    due_days  INT       CHECK (due_days BETWEEN -365 AND 365),   -- relative to the flight date; NULL = no date
    required  BOOLEAN   NOT NULL DEFAULT true,
    active    BOOLEAN   NOT NULL DEFAULT true,
    sort      INT       NOT NULL DEFAULT 0
);

CREATE TABLE departure_progress (
    departure_id BIGINT      NOT NULL REFERENCES departures (id) ON DELETE CASCADE,
    task_key     TEXT        NOT NULL,
    done_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    by_staff     BIGINT      REFERENCES admin_users (id) ON DELETE SET NULL,   -- NULL = the student
    PRIMARY KEY (departure_id, task_key)
);

-- Country arrival guides: fixed sections, each with its sources and the date it was checked.
-- Nothing is seeded: staff write them from official sources.
CREATE TABLE country_guides (
    country    TEXT        NOT NULL,
    section    TEXT        NOT NULL CHECK (section IN ('weather', 'transport', 'emergency', 'healthcare', 'work', 'money_sim')),
    body       TEXT        NOT NULL DEFAULT '',
    sources    TEXT        NOT NULL DEFAULT '',
    checked_on DATE,
    updated_by BIGINT      REFERENCES admin_users (id) ON DELETE SET NULL,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (country, section)
);

CREATE TABLE departure_events (
    id           BIGSERIAL   PRIMARY KEY,
    departure_id BIGINT      NOT NULL REFERENCES departures (id) ON DELETE CASCADE,
    at           TIMESTAMPTZ NOT NULL DEFAULT now(),
    by_user      BIGINT      REFERENCES admin_users (id) ON DELETE SET NULL,   -- NULL = the student
    field        TEXT        NOT NULL,
    old_value    TEXT        NOT NULL DEFAULT '',
    new_value    TEXT        NOT NULL DEFAULT ''
);
CREATE INDEX departure_events_idx ON departure_events (departure_id, at);

-- General tasks for every country: practical steps only, no country facts.
INSERT INTO departure_tasks (key, section, label, help, due_days, required, sort) VALUES
('passport-valid',      'documents', 'Passport valid for your whole course', 'If it runs out during your studies, renew it before you go.', -56, true, 10),
('visa-checked',        'documents', 'Visa details checked', 'Your name, passport number, dates and conditions match your passport and offer. Tell us at once if anything is wrong.', -42, true, 20),
('papers-saved',        'documents', 'Offer, CAS/CoE and fee receipts printed and saved online', 'Keep paper copies and copies in your email or cloud storage.', -14, true, 30),
('hand-luggage-folder', 'documents', 'Travel folder packed in your hand luggage', 'Passport, visa, offer, accommodation details, insurance and proof of money. Never put these in checked baggage.', -2, true, 40),
('flight-booked',       'travel',    'Flight booked and details shared with Kansas', 'Add your flight in "My travel details" so we can help if plans change.', -42, true, 10),
('arrival-fits',        'travel',    'Arrival date fits your course start and visa dates', 'Check you are not arriving before your visa starts or after enrolment closes.', -42, true, 20),
('baggage-checked',     'travel',    'Baggage allowance checked with your airline', 'Weight and size limits for checked and hand luggage, including transit flights.', -14, false, 30),
('pickup-planned',      'travel',    'Airport pickup arranged or route to your accommodation planned', 'Many universities offer free pickup if you book early.', -14, true, 40),
('tuition-plan',        'money',     'Tuition balance paid, or a payment plan agreed', 'Keep the receipts with your documents.', -28, true, 10),
('first-month-money',   'money',     'Money for your first month arranged', 'Rent, food, transport and setting-up costs before your first payment arrives.', -14, true, 20),
('card-abroad',         'money',     'A card or account that works abroad', 'And make sure your family know how to send you money.', -14, true, 30),
('local-cash',          'money',     'A little cash in local currency', 'For transport and food on your first day.', -3, false, 40),
('insurance-confirmed', 'health',    'Health cover or insurance confirmed', 'Know your policy number and how to use it.', -28, true, 10),
('medicines',           'health',    'Medicines packed with prescriptions', 'Enough for your first months, in original packaging, with a doctor''s letter.', -14, false, 20),
('medical-records',     'health',    'Copies of vaccination and medical records', '', -14, false, 30),
('season-clothes',      'packing',   'Clothes for the season you arrive in', 'You can buy more after you arrive; pack light.', -7, false, 10),
('adaptor-charger',     'packing',   'Plug adaptor and phone charger in your hand luggage', '', -3, false, 20),
('banned-items',        'packing',   'Checked against banned and restricted items', 'Check your airline''s rules and what your destination does not allow in, such as some foods.', -3, true, 30),
('tell-family',         'arrival',   'Tell your family and Kansas you have arrived safely', '', 0, true, 10),
('check-in',            'arrival',   'Reach your accommodation and check in', '', 0, true, 20),
('local-sim',           'arrival',   'Local SIM or eSIM set up', '', 3, false, 30),
('enrol-orientation',   'arrival',   'Enrol at your university and go to orientation', '', 7, true, 40),
('register-doctor',     'arrival',   'Register with a local doctor or health service if needed', 'Your university''s welcome team can tell you how.', 14, false, 50);

-- Open a departure for applications that already have their visa.
INSERT INTO departures (application_id, person_key, country)
SELECT id, person_key, country FROM applications WHERE stage IN ('visa_granted', 'enrolled');

-- New permission: departures. Manager and Counsellor get it; Admin has '*'.
UPDATE admin_roles SET permissions = array_append(permissions, 'departures.manage'), updated_at = now()
 WHERE name IN ('Manager', 'Counsellor') AND NOT 'departures.manage' = ANY (permissions);
