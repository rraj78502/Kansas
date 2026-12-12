package store

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

const roleSelect = `SELECT r.id, r.name, r.description, r.permissions, r.built_in, r.updated_at,
	(SELECT count(*) FROM admin_users u WHERE u.role_id = r.id)
	FROM admin_roles r `

func scanRole(row pgx.Row) (Role, error) {
	var r Role
	err := row.Scan(&r.ID, &r.Name, &r.Description, &r.Permissions, &r.BuiltIn, &r.UpdatedAt, &r.Users)
	if errors.Is(err, pgx.ErrNoRows) {
		return r, ErrNotFound
	}
	return r, err
}

func (p *Postgres) ListRoles(ctx context.Context) ([]Role, error) {
	rows, err := p.pool.Query(ctx, roleSelect+`ORDER BY r.built_in DESC, r.id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Role{}
	for rows.Next() {
		r, err := scanRole(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

func (p *Postgres) GetRole(ctx context.Context, id int64) (Role, error) {
	return scanRole(p.pool.QueryRow(ctx, roleSelect+`WHERE r.id = $1`, id))
}

func (p *Postgres) GetRoleByName(ctx context.Context, name string) (Role, error) {
	return scanRole(p.pool.QueryRow(ctx, roleSelect+`WHERE lower(r.name) = lower($1)`, name))
}

// SaveRole creates a role (ID 0) or updates one. Built-in roles are never changed.
func (p *Postgres) SaveRole(ctx context.Context, r Role) (Role, error) {
	var id int64
	var err error
	if r.ID == 0 {
		err = p.pool.QueryRow(ctx, `INSERT INTO admin_roles (name, description, permissions) VALUES ($1, $2, $3) RETURNING id`,
			r.Name, r.Description, r.Permissions).Scan(&id)
	} else {
		err = p.pool.QueryRow(ctx, `UPDATE admin_roles SET name = $2, description = $3, permissions = $4, updated_at = now()
			WHERE id = $1 AND NOT built_in RETURNING id`, r.ID, r.Name, r.Description, r.Permissions).Scan(&id)
	}
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" {
		return Role{}, ErrConflict
	}
	if errors.Is(err, pgx.ErrNoRows) {
		return Role{}, ErrNotFound
	}
	if err != nil {
		return Role{}, err
	}
	return p.GetRole(ctx, id)
}

// DeleteRole removes a custom role that nobody has. ErrConflict means people still have it.
func (p *Postgres) DeleteRole(ctx context.Context, id int64) error {
	tag, err := p.pool.Exec(ctx, `DELETE FROM admin_roles WHERE id = $1 AND NOT built_in`, id)
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23503" {
		return ErrConflict
	}
	if err == nil && tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return err
}

func (p *Postgres) SetUserRole(ctx context.Context, id, roleID int64) error {
	tag, err := p.pool.Exec(ctx, `UPDATE admin_users SET role_id = $2 WHERE id = $1`, id, roleID)
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23503" {
		return ErrNotFound
	}
	if err == nil && tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return err
}

// CountUsersWith counts staff whose role grants perm, directly or through "*".
func (p *Postgres) CountUsersWith(ctx context.Context, perm string) (int, error) {
	var n int
	err := p.pool.QueryRow(ctx, `SELECT count(*) FROM admin_users u JOIN admin_roles r ON r.id = u.role_id
		WHERE $1 = ANY (r.permissions) OR '*' = ANY (r.permissions)`, perm).Scan(&n)
	return n, err
}
