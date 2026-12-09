-- Leads from the visa eligibility check and the popup go to the enquiries
-- inbox, with their extra answers kept as label/value pairs.
ALTER TABLE enquiries DROP CONSTRAINT enquiries_source_check;
ALTER TABLE enquiries ADD CONSTRAINT enquiries_source_check CHECK (source IN ('contact', 'visa', 'visa-check', 'popup'));
ALTER TABLE enquiries ADD COLUMN details JSONB NOT NULL DEFAULT '[]';

CREATE TABLE blog_posts (
    id               BIGSERIAL   PRIMARY KEY,
    slug             TEXT        NOT NULL UNIQUE,
    title            TEXT        NOT NULL,
    summary          TEXT        NOT NULL DEFAULT '',
    meta_description TEXT        NOT NULL DEFAULT '',
    body             TEXT        NOT NULL DEFAULT '',
    image            TEXT        NOT NULL DEFAULT '',
    image_alt        TEXT        NOT NULL DEFAULT '',
    tags             TEXT[]      NOT NULL DEFAULT '{}',
    published        BOOLEAN     NOT NULL DEFAULT false,
    published_at     TIMESTAMPTZ,
    created_at       TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at       TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX blog_posts_published_idx ON blog_posts (published_at DESC) WHERE published;
