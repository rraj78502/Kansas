-- Business reports and the weekly summary email.
ALTER TABLE admin_users ADD COLUMN weekly_summary BOOLEAN NOT NULL DEFAULT true;

UPDATE admin_roles SET permissions = array_append(permissions, 'reports.view'), updated_at = now()
 WHERE name = 'Manager' AND NOT 'reports.view' = ANY (permissions);
