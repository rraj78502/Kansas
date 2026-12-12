-- UK universities and colleges from a UCAS provider export (one row per
-- provider). Loaded by deploy/import-ucas-providers.sh; ucas_courses links
-- to it by provider_id.
CREATE TABLE ucas_providers (
    provider_id    TEXT PRIMARY KEY,
    name           TEXT NOT NULL,
    alias          TEXT NOT NULL DEFAULT '',
    ucas_code      TEXT NOT NULL DEFAULT '',   -- institution code, e.g. A40
    ukprn          TEXT NOT NULL DEFAULT '',   -- UK Register of Learning Providers number
    region         TEXT NOT NULL DEFAULT '',
    postcode       TEXT NOT NULL DEFAULT '',
    website        TEXT NOT NULL DEFAULT '',   -- normalised to https://
    lat            DOUBLE PRECISION,
    lng            DOUBLE PRECISION,
    qualifications TEXT[] NOT NULL DEFAULT '{}',
    study_modes    TEXT[] NOT NULL DEFAULT '{}',
    data           JSONB NOT NULL,
    imported_at    TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- Scholarships and bursaries from a UCAS export, loaded by
-- deploy/import-ucas-scholarships.sh. Amounts in pounds only for fixed and
-- ranged awards; other awards (percentages, "up to"...) keep their text.
CREATE TABLE ucas_scholarships (
    id             TEXT PRIMARY KEY,
    provider_id    TEXT NOT NULL,
    provider_name  TEXT NOT NULL,
    name           TEXT NOT NULL,
    nationalities  TEXT[] NOT NULL DEFAULT '{}',   -- UK, EU, International
    levels         TEXT[] NOT NULL DEFAULT '{}',   -- Undergraduate, Postgraduate
    value_type     TEXT NOT NULL DEFAULT '',
    value_text     TEXT NOT NULL DEFAULT '',
    amount_min     INTEGER,
    amount_max     INTEGER,
    deadline       DATE,
    places         TEXT NOT NULL DEFAULT '',
    data           JSONB NOT NULL,
    imported_at    TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX ucas_scholarships_provider_idx ON ucas_scholarships (provider_id);
