-- ===== Student accounts (Google sign-in) =====
CREATE TABLE student_accounts (
    id            BIGSERIAL   PRIMARY KEY,
    email         TEXT        NOT NULL UNIQUE,
    google_sub    TEXT        NOT NULL UNIQUE,
    name          TEXT        NOT NULL DEFAULT '',
    picture       TEXT        NOT NULL DEFAULT '',
    phone         TEXT        NOT NULL DEFAULT '',
    destination   TEXT        NOT NULL DEFAULT '',
    study_level   TEXT        NOT NULL DEFAULT '',
    course        TEXT        NOT NULL DEFAULT '',
    university    TEXT        NOT NULL DEFAULT '',
    intake        TEXT        NOT NULL DEFAULT '',
    created_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
    last_login_at TIMESTAMPTZ
);

CREATE TABLE student_sessions (
    token_hash BYTEA       PRIMARY KEY,
    student_id BIGINT      NOT NULL REFERENCES student_accounts (id) ON DELETE CASCADE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    expires_at TIMESTAMPTZ NOT NULL
);
CREATE INDEX student_sessions_student_idx ON student_sessions (student_id);

-- Ticked items on the document checklist
CREATE TABLE checklist_progress (
    student_id BIGINT      NOT NULL REFERENCES student_accounts (id) ON DELETE CASCADE,
    list       TEXT        NOT NULL,
    item       TEXT        NOT NULL,
    done_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (student_id, list, item)
);

-- ===== Interview practice =====
CREATE TABLE interview_questions (
    id         BIGSERIAL   PRIMARY KEY,
    kind       TEXT        NOT NULL,
    category   TEXT        NOT NULL,
    question   TEXT        NOT NULL,
    guidance   TEXT        NOT NULL DEFAULT '',
    active     BOOLEAN     NOT NULL DEFAULT true,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX interview_questions_kind_idx ON interview_questions (kind, category) WHERE active;

CREATE TABLE practice_sessions (
    id          BIGSERIAL   PRIMARY KEY,
    student_id  BIGINT      NOT NULL REFERENCES student_accounts (id) ON DELETE CASCADE,
    kind        TEXT        NOT NULL,
    category    TEXT        NOT NULL DEFAULT '',
    status      TEXT        NOT NULL DEFAULT 'in_progress'
        CHECK (status IN ('in_progress', 'scoring', 'scored', 'failed')),
    questions   JSONB       NOT NULL,
    answers     JSONB       NOT NULL DEFAULT '[]',
    result      JSONB,
    overall     NUMERIC(3,1),
    error       TEXT        NOT NULL DEFAULT '',
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    finished_at TIMESTAMPTZ
);
CREATE INDEX practice_sessions_student_idx ON practice_sessions (student_id, created_at DESC);

-- ===== AI counsellor =====
CREATE TABLE chat_conversations (
    id            TEXT        PRIMARY KEY,
    student_id    BIGINT      REFERENCES student_accounts (id) ON DELETE SET NULL,
    visitor       TEXT        NOT NULL,
    message_count INT         NOT NULL DEFAULT 0,
    created_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at    TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX chat_conversations_updated_idx ON chat_conversations (updated_at DESC);

CREATE TABLE chat_messages (
    id              BIGSERIAL   PRIMARY KEY,
    conversation_id TEXT        NOT NULL REFERENCES chat_conversations (id) ON DELETE CASCADE,
    role            TEXT        NOT NULL CHECK (role IN ('user', 'assistant')),
    content         TEXT        NOT NULL,
    input_tokens    INT         NOT NULL DEFAULT 0,
    output_tokens   INT         NOT NULL DEFAULT 0,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX chat_messages_conversation_idx ON chat_messages (conversation_id, id);
CREATE INDEX chat_messages_created_idx ON chat_messages (created_at);

-- Every call to the AI model, for daily limits and the usage report.
CREATE TABLE ai_usage (
    id            BIGSERIAL   PRIMARY KEY,
    feature       TEXT        NOT NULL,
    input_tokens  INT         NOT NULL DEFAULT 0,
    output_tokens INT         NOT NULL DEFAULT 0,
    created_at    TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX ai_usage_created_idx ON ai_usage (created_at);

-- ===== Guides =====
CREATE TABLE guides (
    slug        TEXT        PRIMARY KEY,
    title       TEXT        NOT NULL,
    summary     TEXT        NOT NULL DEFAULT '',
    topic       TEXT        NOT NULL DEFAULT 'general',
    body        TEXT        NOT NULL DEFAULT '',
    sources     TEXT        NOT NULL DEFAULT '',
    verified_on DATE,
    change_note TEXT        NOT NULL DEFAULT '',
    published   BOOLEAN     NOT NULL DEFAULT false,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);
