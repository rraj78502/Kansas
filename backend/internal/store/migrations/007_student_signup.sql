-- Students can also sign up with email and password, and must give a mobile number.
ALTER TABLE student_accounts ALTER COLUMN google_sub DROP NOT NULL;
ALTER TABLE student_accounts ADD COLUMN password_hash     TEXT NOT NULL DEFAULT '';
ALTER TABLE student_accounts ADD COLUMN email_verified_at TIMESTAMPTZ;
ALTER TABLE student_accounts ADD COLUMN phone_verified_at TIMESTAMPTZ; -- for SMS codes later
-- Google has already confirmed these addresses.
UPDATE student_accounts SET email_verified_at = created_at WHERE google_sub IS NOT NULL;

-- One-time links sent by email: confirm an address, or reset a password.
CREATE TABLE student_tokens (
    token_hash BYTEA       PRIMARY KEY,
    student_id BIGINT      NOT NULL REFERENCES student_accounts (id) ON DELETE CASCADE,
    purpose    TEXT        NOT NULL CHECK (purpose IN ('verify', 'reset')),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    expires_at TIMESTAMPTZ NOT NULL
);
CREATE INDEX student_tokens_student ON student_tokens (student_id, purpose);
