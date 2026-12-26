-- Tasks: staff to-dos, optionally about a person (enquiry) or an application.
-- See docs/plans/tasks.md.

CREATE TABLE tasks (
    id             BIGSERIAL   PRIMARY KEY,
    title          TEXT        NOT NULL CHECK (length(title) BETWEEN 1 AND 200),
    details        TEXT        NOT NULL DEFAULT '',
    kind           TEXT        NOT NULL DEFAULT 'todo'
                   CHECK (kind IN ('todo', 'call', 'email', 'meeting', 'document', 'payment')),
    priority       TEXT        NOT NULL DEFAULT 'normal' CHECK (priority IN ('low', 'normal', 'high')),
    status         TEXT        NOT NULL DEFAULT 'open' CHECK (status IN ('open', 'done', 'cancelled')),
    -- What it is about (both optional; an application implies its person).
    person_key     TEXT        NOT NULL DEFAULT '',
    application_id BIGINT      REFERENCES applications (id) ON DELETE SET NULL,
    assignee_id    BIGINT      REFERENCES admin_users (id) ON DELETE SET NULL,
    due_on         DATE,
    due_time       TIME,
    repeat         TEXT        NOT NULL DEFAULT '' CHECK (repeat IN ('', 'daily', 'weekly', 'monthly')),
    done_at        TIMESTAMPTZ,
    done_by        BIGINT      REFERENCES admin_users (id) ON DELETE SET NULL,
    next_task_id   BIGINT      REFERENCES tasks (id) ON DELETE SET NULL,
    reminded_on    DATE,
    created_by     BIGINT      REFERENCES admin_users (id) ON DELETE SET NULL,
    created_at     TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at     TIMESTAMPTZ NOT NULL DEFAULT now(),
    CHECK (due_time IS NULL OR due_on IS NOT NULL),
    CHECK (repeat = '' OR due_on IS NOT NULL),
    CHECK ((status = 'done') = (done_at IS NOT NULL))
);
CREATE INDEX tasks_open_idx ON tasks (assignee_id, due_on) WHERE status = 'open';
CREATE INDEX tasks_person_idx ON tasks (person_key) WHERE person_key <> '';
CREATE INDEX tasks_application_idx ON tasks (application_id) WHERE application_id IS NOT NULL;

CREATE TABLE task_comments (
    id         BIGSERIAL   PRIMARY KEY,
    task_id    BIGINT      NOT NULL REFERENCES tasks (id) ON DELETE CASCADE,
    body       TEXT        NOT NULL CHECK (length(body) BETWEEN 1 AND 4000),
    author_id  BIGINT      REFERENCES admin_users (id) ON DELETE SET NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX task_comments_idx ON task_comments (task_id, created_at);

CREATE TABLE task_events (
    id        BIGSERIAL   PRIMARY KEY,
    task_id   BIGINT      NOT NULL REFERENCES tasks (id) ON DELETE CASCADE,
    at        TIMESTAMPTZ NOT NULL DEFAULT now(),
    by_user   BIGINT      REFERENCES admin_users (id) ON DELETE SET NULL,
    field     TEXT        NOT NULL,
    old_value TEXT        NOT NULL DEFAULT '',
    new_value TEXT        NOT NULL DEFAULT ''
);
CREATE INDEX task_events_idx ON task_events (task_id, at);

-- Every staff role keeps its own tasks; Managers see and assign everyone's.
UPDATE admin_roles SET permissions = array_append(permissions, 'tasks.use'), updated_at = now()
 WHERE name IN ('Manager', 'Counsellor', 'Receptionist', 'Teacher', 'Editor') AND NOT 'tasks.use' = ANY (permissions);
UPDATE admin_roles SET permissions = array_append(permissions, 'tasks.all'), updated_at = now()
 WHERE name = 'Manager' AND NOT 'tasks.all' = ANY (permissions);
