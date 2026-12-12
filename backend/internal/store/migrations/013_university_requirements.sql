-- What each UK university asks of Nepali applicants, kept by counsellors in
-- Admin → Universities. Keyed by the UCAS provider id, so it survives
-- reloading ucas_courses. Empty or NULL means "not known yet".
CREATE TABLE university_requirements (
    provider_id      TEXT PRIMARY KEY,
    provider_name    TEXT NOT NULL,
    partner          BOOLEAN NOT NULL DEFAULT false,

    -- Undergraduate entry with +2 (NEB)
    ug_min_percent   NUMERIC(5, 2) CHECK (ug_min_percent BETWEEN 0 AND 100),
    ug_min_gpa       NUMERIC(3, 2) CHECK (ug_min_gpa BETWEEN 0 AND 4),
    ug_foundation    TEXT NOT NULL DEFAULT '' CHECK (ug_foundation IN ('', 'direct', 'below_min', 'always')),

    -- Postgraduate entry with a Nepali bachelor's degree
    pg_min_percent   NUMERIC(5, 2) CHECK (pg_min_percent BETWEEN 0 AND 100),
    pg_min_gpa       NUMERIC(3, 2) CHECK (pg_min_gpa BETWEEN 0 AND 4),
    pg_three_year_ok BOOLEAN,      -- accepts a 3-year bachelor's

    -- English
    ielts_ug_overall NUMERIC(2, 1) CHECK (ielts_ug_overall BETWEEN 0 AND 9),
    ielts_ug_min     NUMERIC(2, 1) CHECK (ielts_ug_min BETWEEN 0 AND 9),
    ielts_pg_overall NUMERIC(2, 1) CHECK (ielts_pg_overall BETWEEN 0 AND 9),
    ielts_pg_min     NUMERIC(2, 1) CHECK (ielts_pg_min BETWEEN 0 AND 9),
    english_waiver   TEXT NOT NULL DEFAULT '',   -- e.g. NEB English grade accepted instead of IELTS
    other_tests      TEXT NOT NULL DEFAULT '',   -- PTE, TOEFL, Duolingo, Oxford ELLT...

    -- Money and dates (GBP per year)
    fee_ug_min       INTEGER CHECK (fee_ug_min >= 0),
    fee_ug_max       INTEGER CHECK (fee_ug_max >= 0),
    fee_pg_min       INTEGER CHECK (fee_pg_min >= 0),
    fee_pg_max       INTEGER CHECK (fee_pg_max >= 0),
    deposit_gbp      INTEGER CHECK (deposit_gbp >= 0),
    scholarships     TEXT NOT NULL DEFAULT '',
    intakes          TEXT NOT NULL DEFAULT '',
    deadlines        TEXT NOT NULL DEFAULT '',

    nepal_url        TEXT NOT NULL DEFAULT '',   -- the university's page for Nepali applicants
    notes            TEXT NOT NULL DEFAULT '',
    verified_on      DATE,
    updated_by       BIGINT REFERENCES admin_users (id) ON DELETE SET NULL,
    updated_at       TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX university_requirements_partner_idx ON university_requirements (partner) WHERE partner;
