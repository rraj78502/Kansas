-- UK course listings (one row per UCAS course option), loaded from a UCAS
-- JSONL export by deploy/import-ucas.sh. The common fields are columns for
-- searching and filtering; the full original record is kept in data.
CREATE TABLE ucas_courses (
    id                 TEXT PRIMARY KEY,           -- courseOptionId
    course_id          TEXT NOT NULL,
    title              TEXT NOT NULL,
    application_code   TEXT,                       -- e.g. V110; none for many postgraduate courses
    study_level        TEXT NOT NULL,              -- Undergraduate | Postgraduate
    academic_year      SMALLINT NOT NULL,          -- entry year, e.g. 2027
    provider_id        TEXT NOT NULL,
    provider_name      TEXT NOT NULL,
    provider_town      TEXT NOT NULL DEFAULT '',
    qualification      TEXT NOT NULL DEFAULT '',   -- e.g. BA (Hons)
    qualification_full TEXT NOT NULL DEFAULT '',
    study_mode         TEXT NOT NULL DEFAULT '',   -- Full-time | Part-time | Distance learning
    start_month        TEXT NOT NULL DEFAULT '',
    start_year         SMALLINT,
    duration_years     NUMERIC(5, 2),
    duration_text      TEXT NOT NULL DEFAULT '',
    campus             TEXT NOT NULL DEFAULT '',
    region             TEXT NOT NULL DEFAULT '',
    country            TEXT NOT NULL DEFAULT '',   -- England | Scotland | Wales | Northern Ireland | ...
    lat                DOUBLE PRECISION,
    lng                DOUBLE PRECISION,
    tariff_min         INTEGER,                    -- UCAS points; NULL when none are listed
    tariff_max         INTEGER,
    international      BOOLEAN NOT NULL DEFAULT false,  -- open to International (Non-EU) applicants
    subjects           TEXT[] NOT NULL DEFAULT '{}',
    subjects_text      TEXT NOT NULL DEFAULT '',
    data               JSONB NOT NULL,
    search             tsvector GENERATED ALWAYS AS (
        setweight(to_tsvector('english', title), 'A') ||
        setweight(to_tsvector('english', subjects_text), 'B') ||
        setweight(to_tsvector('english', provider_name || ' ' || provider_town), 'C')
    ) STORED,
    imported_at        TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX ucas_courses_search_idx ON ucas_courses USING gin (search);
CREATE INDEX ucas_courses_subjects_idx ON ucas_courses USING gin (subjects);
CREATE INDEX ucas_courses_level_year_idx ON ucas_courses (study_level, academic_year);
CREATE INDEX ucas_courses_provider_idx ON ucas_courses (provider_name);
CREATE INDEX ucas_courses_tariff_idx ON ucas_courses (tariff_min);
CREATE INDEX ucas_courses_course_idx ON ucas_courses (course_id);
