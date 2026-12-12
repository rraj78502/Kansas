-- ===== IELTS practice =====
-- Books hold tests; a test has up to 4 listening parts, 3 reading passages,
-- 2 writing tasks and 3 speaking parts. Each section's content is one JSON
-- document (see internal/ielts), validated by the API.
CREATE TABLE ielts_books (
    id         BIGSERIAL   PRIMARY KEY,
    kind       TEXT        NOT NULL CHECK (kind IN ('academic', 'general')),
    number     INT         NOT NULL CHECK (number BETWEEN 1 AND 999),
    title      TEXT        NOT NULL,
    year       INT,
    published  BOOLEAN     NOT NULL DEFAULT false,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (kind, number)
);

CREATE TABLE ielts_tests (
    id      BIGSERIAL PRIMARY KEY,
    book_id BIGINT    NOT NULL REFERENCES ielts_books (id) ON DELETE CASCADE,
    number  INT       NOT NULL CHECK (number BETWEEN 1 AND 20),
    title   TEXT      NOT NULL DEFAULT '',
    UNIQUE (book_id, number)
);

CREATE TABLE ielts_sections (
    id         BIGSERIAL   PRIMARY KEY,
    test_id    BIGINT      NOT NULL REFERENCES ielts_tests (id) ON DELETE CASCADE,
    skill      TEXT        NOT NULL CHECK (skill IN ('listening', 'reading', 'writing', 'speaking')),
    part       INT         NOT NULL CHECK (part BETWEEN 1 AND 4),
    data       JSONB       NOT NULL,
    published  BOOLEAN     NOT NULL DEFAULT false,
    updated_by BIGINT      REFERENCES admin_users (id) ON DELETE SET NULL,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (test_id, skill, part)
);

-- A student's answers for one skill of one test: {"1": "library", …}
CREATE TABLE ielts_answers (
    student_id BIGINT      NOT NULL REFERENCES student_accounts (id) ON DELETE CASCADE,
    test_id    BIGINT      NOT NULL REFERENCES ielts_tests (id) ON DELETE CASCADE,
    skill      TEXT        NOT NULL,
    answers    JSONB       NOT NULL,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (student_id, test_id, skill)
);

-- Highlights and notes on a reading passage.
CREATE TABLE ielts_notes (
    student_id BIGINT      NOT NULL REFERENCES student_accounts (id) ON DELETE CASCADE,
    section_id BIGINT      NOT NULL REFERENCES ielts_sections (id) ON DELETE CASCADE,
    notes      JSONB       NOT NULL,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (student_id, section_id)
);

-- The essay or report a student is writing for a task.
CREATE TABLE ielts_drafts (
    student_id BIGINT      NOT NULL REFERENCES student_accounts (id) ON DELETE CASCADE,
    section_id BIGINT      NOT NULL REFERENCES ielts_sections (id) ON DELETE CASCADE,
    body       TEXT        NOT NULL,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (student_id, section_id)
);

-- AI feedback on writing and speaking.
CREATE TABLE ielts_feedback (
    id          BIGSERIAL    PRIMARY KEY,
    student_id  BIGINT       NOT NULL REFERENCES student_accounts (id) ON DELETE CASCADE,
    section_id  BIGINT       NOT NULL REFERENCES ielts_sections (id) ON DELETE CASCADE,
    kind        TEXT         NOT NULL CHECK (kind IN ('writing', 'speaking')),
    input       JSONB        NOT NULL,
    status      TEXT         NOT NULL DEFAULT 'scoring' CHECK (status IN ('scoring', 'done', 'failed')),
    result      JSONB,
    band        NUMERIC(2,1),
    error       TEXT         NOT NULL DEFAULT '',
    created_at  TIMESTAMPTZ  NOT NULL DEFAULT now(),
    finished_at TIMESTAMPTZ
);
CREATE INDEX ielts_feedback_student_idx ON ielts_feedback (student_id, kind, created_at DESC);
CREATE INDEX ielts_feedback_section_idx ON ielts_feedback (student_id, section_id, created_at DESC);

CREATE TABLE ielts_starred (
    student_id BIGINT      NOT NULL REFERENCES student_accounts (id) ON DELETE CASCADE,
    word       TEXT        NOT NULL,
    definition TEXT        NOT NULL DEFAULT '',
    context    TEXT        NOT NULL DEFAULT '',
    section_id BIGINT      REFERENCES ielts_sections (id) ON DELETE SET NULL,
    starred_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (student_id, word)
);

-- Dictionary lookups, cached so each word is fetched once.
CREATE TABLE ielts_dictionary (
    word       TEXT        PRIMARY KEY,
    data       JSONB       NOT NULL,
    fetched_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- Where each student last practised, for "Continue where you left off".
CREATE TABLE ielts_last (
    student_id BIGINT      PRIMARY KEY REFERENCES student_accounts (id) ON DELETE CASCADE,
    path       TEXT        NOT NULL,
    label      TEXT        NOT NULL,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
