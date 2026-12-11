-- Admins can sign in as a student to see what they see. Those sessions name
-- the admin, end when the admin account is deleted, and every start is logged.
ALTER TABLE student_sessions ADD COLUMN impersonated_by BIGINT REFERENCES admin_users (id) ON DELETE CASCADE;

CREATE TABLE impersonation_log (
    id            BIGSERIAL   PRIMARY KEY,
    admin_id      BIGINT      REFERENCES admin_users (id) ON DELETE SET NULL,
    admin_email   TEXT        NOT NULL,
    student_id    BIGINT      REFERENCES student_accounts (id) ON DELETE SET NULL,
    student_email TEXT        NOT NULL,
    ip            TEXT        NOT NULL DEFAULT '',
    started_at    TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX impersonation_log_student_idx ON impersonation_log (student_id, started_at DESC);
