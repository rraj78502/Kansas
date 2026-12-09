-- Google sign-in: the Google account ID an admin first signed in with.
-- Later sign-ins must come from the same Google account, even if the email moves.
ALTER TABLE admin_users ADD COLUMN google_sub TEXT UNIQUE;

-- Browsers that opted in to push notifications (Firebase Cloud Messaging tokens).
CREATE TABLE push_tokens (
    token        TEXT        PRIMARY KEY,
    user_agent   TEXT        NOT NULL DEFAULT '',
    created_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
    last_seen_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- Notifications sent from the admin panel.
CREATE TABLE push_notifications (
    id          BIGSERIAL   PRIMARY KEY,
    title       TEXT        NOT NULL,
    body        TEXT        NOT NULL,
    link        TEXT        NOT NULL DEFAULT '',
    sent_by     BIGINT      REFERENCES admin_users (id) ON DELETE SET NULL,
    status      TEXT        NOT NULL DEFAULT 'sending' CHECK (status IN ('sending', 'sent', 'failed')),
    recipients  INT         NOT NULL DEFAULT 0,
    delivered   INT         NOT NULL DEFAULT 0,
    failed      INT         NOT NULL DEFAULT 0,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    finished_at TIMESTAMPTZ
);
CREATE INDEX push_notifications_created_idx ON push_notifications (created_at DESC);
