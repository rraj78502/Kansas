-- Role-based access for staff. Each admin user has one role; a role is a set
-- of permission keys (see internal/api/rbac.go). "*" means every permission.
CREATE TABLE admin_roles (
    id          BIGSERIAL PRIMARY KEY,
    name        TEXT        NOT NULL UNIQUE,
    description TEXT        NOT NULL DEFAULT '',
    permissions TEXT[]      NOT NULL DEFAULT '{}',
    built_in    BOOLEAN     NOT NULL DEFAULT false, -- can't be edited or deleted
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);

INSERT INTO admin_roles (name, description, permissions, built_in) VALUES
  ('Admin', 'Full access, including staff accounts, roles and settings.', '{*}', true),
  ('Manager', 'Everything except staff accounts, roles and site settings.',
   '{dashboard.view,enquiries.manage,subscribers.manage,courses.manage,content.manage,files.manage,notifications.send,students.view,students.manage,students.impersonate,questions.manage,ielts.manage,chats.view}', false),
  ('Counsellor', 'Works with enquiries and students: course finder, interview practice, student accounts.',
   '{dashboard.view,enquiries.manage,courses.manage,students.view,students.impersonate,questions.manage,chats.view}', false),
  ('Teacher', 'Writes and publishes IELTS tests and follows students'' practice.',
   '{ielts.manage,students.view}', false),
  ('Editor', 'Looks after website content: pages, blog, guides, success stories and files.',
   '{dashboard.view,content.manage,files.manage,notifications.send}', false),
  ('Receptionist', 'Handles enquiries and newsletter subscribers.',
   '{enquiries.manage,subscribers.manage,students.view}', false);

ALTER TABLE admin_users
    ADD COLUMN role_id BIGINT REFERENCES admin_roles (id) ON DELETE RESTRICT,
    ADD COLUMN must_change_password BOOLEAN NOT NULL DEFAULT false;

-- Everyone who could sign in before keeps full access.
UPDATE admin_users SET role_id = (SELECT id FROM admin_roles WHERE name = 'Admin');
ALTER TABLE admin_users ALTER COLUMN role_id SET NOT NULL;
CREATE INDEX admin_users_role_idx ON admin_users (role_id);
