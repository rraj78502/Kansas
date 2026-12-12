-- Visitor analytics. A row is one page visit (the same visitor on the same
-- page is logged at most once an hour). The raw IP is kept only until the
-- location lookup has run (at most 24 hours); after that only a keyed hash
-- remains, used to count unique visitors. Rows are deleted after 90 days.
CREATE TABLE visitor_logs (
    id            BIGSERIAL PRIMARY KEY,
    ip            TEXT,
    ip_hash       TEXT NOT NULL,
    country       TEXT NOT NULL DEFAULT '',
    city          TEXT NOT NULL DEFAULT '',
    lat           DOUBLE PRECISION,
    lng           DOUBLE PRECISION,
    page_url      TEXT NOT NULL,
    referrer      TEXT NOT NULL DEFAULT '',
    referrer_host TEXT NOT NULL DEFAULT '',
    entry         BOOLEAN NOT NULL DEFAULT false,
    user_agent    TEXT NOT NULL DEFAULT '',
    device_type   TEXT NOT NULL CHECK (device_type IN ('mobile', 'tablet', 'desktop')),
    created_at    TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX visitor_logs_created_idx ON visitor_logs (created_at);
CREATE INDEX visitor_logs_dedup_idx ON visitor_logs (ip_hash, page_url, created_at);
CREATE INDEX visitor_logs_pending_idx ON visitor_logs (ip) WHERE ip IS NOT NULL;

-- Key for the visitor hash, created on first use and never sent anywhere.
CREATE TABLE analytics_key (
    id  INT PRIMARY KEY CHECK (id = 1),
    key BYTEA NOT NULL
);
