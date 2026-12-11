-- A student's academic record: SEE, +2, Bachelor's, Master's, English tests
-- and gaps. One JSON document per student, validated by the API.
CREATE TABLE student_academics (
    student_id BIGINT      PRIMARY KEY REFERENCES student_accounts (id) ON DELETE CASCADE,
    data       JSONB       NOT NULL,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
