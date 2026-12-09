-- Editable website content

-- One JSON document per key; "settings" holds company info, social links,
-- homepage and about-page text. Missing keys fall back to built-in defaults.
CREATE TABLE site_settings (
    key         TEXT        PRIMARY KEY,
    value       JSONB       NOT NULL,
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_by  BIGINT      REFERENCES admin_users (id) ON DELETE SET NULL
);

CREATE TABLE students (
    id          BIGSERIAL   PRIMARY KEY,
    name        TEXT        NOT NULL,
    country     TEXT        NOT NULL,
    course      TEXT        NOT NULL DEFAULT '',
    photo       TEXT        NOT NULL DEFAULT '',
    position    INT         NOT NULL DEFAULT 0,
    published   BOOLEAN     NOT NULL DEFAULT true,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX students_position_idx ON students (position, id);

INSERT INTO students (name, country, course, photo, position) VALUES
    ('Samjhana Niroula', 'au', 'Master in Information Technology', '/students/samjhana-niroula.jpg', 1),
    ('Taniya Gautam', 'gb', 'Master in Business Administration', '/students/taniya-gautam.jpg', 2),
    ('Urmila Ghimire', 'ca', 'PLC Nursing', '/students/urmila-ghimire.jpg', 3),
    ('Lekhnath Niroula', 'us', 'Civil Engineering', '/students/lekhnath-niroula.jpg', 4),
    ('Govinda Bhandari', 'au', 'Social Work', '/students/govinda-bhandari.jpg', 5),
    ('Anup Parsai', 'gb', 'Master of Philosophy', '/students/anup-parsai.jpg', 6),
    ('Rusa Khadka', 'ca', 'Art Education', '/students/rusa-khadka.jpg', 7),
    ('Isha Niraula', 'us', 'Diploma in Accounting', '/students/isha-niraula.jpg', 8),
    ('Nabin Upadhaya', 'au', 'Master of Health Economics, Management and Policy', '/students/nabin-upadhaya.jpg', 9),
    ('Shrawan Thakur', 'gb', 'Network Engineering', '/students/shrawan-thakur.jpg', 10),
    ('Anil Dong', 'ca', 'Master in Information Technology', '/students/anil-dong.jpg', 11),
    ('Abdes Ray', 'us', 'Network Engineering', '/students/abdes-ray.jpg', 12);

-- Simple text pages linked from the footer. They start as unpublished drafts
-- and appear on the site once an admin writes and publishes them.
CREATE TABLE pages (
    slug        TEXT        PRIMARY KEY,
    title       TEXT        NOT NULL,
    body        TEXT        NOT NULL DEFAULT '',
    published   BOOLEAN     NOT NULL DEFAULT false,
    position    INT         NOT NULL DEFAULT 0,
    section     TEXT        NOT NULL CHECK (section IN ('company', 'related')),
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);

INSERT INTO pages (slug, title, section, position) VALUES
    ('our-partners', 'Our Partners', 'company', 1),
    ('terms', 'Terms and Conditions', 'company', 2),
    ('placement-partner', 'Placement Partner', 'related', 1),
    ('careers', 'Career / Vacancy', 'related', 2),
    ('scholarship', 'Scholarship', 'related', 3),
    ('notice', 'Notice', 'related', 4),
    ('faq', 'Help & FAQ', 'related', 5);
