CREATE TABLE enquiries (
    id          BIGSERIAL PRIMARY KEY,
    name        TEXT        NOT NULL,
    email       TEXT        NOT NULL,
    phone       TEXT        NOT NULL,
    message     TEXT        NOT NULL DEFAULT '',
    course      TEXT        NOT NULL DEFAULT '',
    country     TEXT        NOT NULL DEFAULT '',
    visa_type   TEXT        NOT NULL DEFAULT '',
    source      TEXT        NOT NULL CHECK (source IN ('contact', 'visa')),
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX enquiries_created_at_idx ON enquiries (created_at DESC);

CREATE TABLE newsletter_subscribers (
    id          BIGSERIAL PRIMARY KEY,
    email       TEXT        NOT NULL UNIQUE,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);
