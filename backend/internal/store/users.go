package store

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// userSelect reads users with their role; follow it with WHERE/ORDER clauses on u.
const userSelect = `SELECT u.id, u.email, u.name, u.password_hash, u.created_at, u.last_login_at,
	u.role_id, r.name, r.permissions, u.must_change_password, u.weekly_summary
	FROM admin_users u JOIN admin_roles r ON r.id = u.role_id `

func scanUser(row pgx.Row) (User, error) {
	var u User
	err := row.Scan(&u.ID, &u.Email, &u.Name, &u.PasswordHash, &u.CreatedAt, &u.LastLoginAt,
		&u.RoleID, &u.RoleName, &u.Permissions, &u.MustChangePassword, &u.WeeklySummary)
	if errors.Is(err, pgx.ErrNoRows) {
		return u, ErrNotFound
	}
	return u, err
}

func (p *Postgres) CreateUser(ctx context.Context, email, name, passwordHash string, roleID int64, mustChange bool) (User, error) {
	var id int64
	err := p.pool.QueryRow(ctx, `
		INSERT INTO admin_users (email, name, password_hash, role_id, must_change_password) VALUES ($1, $2, $3, $4, $5)
		RETURNING id`, email, name, passwordHash, roleID, mustChange).Scan(&id)
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" {
		return User{}, ErrConflict
	}
	if errors.As(err, &pgErr) && pgErr.Code == "23503" {
		return User{}, ErrNotFound // no such role
	}
	if err != nil {
		return User{}, err
	}
	return p.GetUser(ctx, id)
}

func (p *Postgres) GetUserByEmail(ctx context.Context, email string) (User, error) {
	return scanUser(p.pool.QueryRow(ctx, userSelect+`WHERE u.email = $1`, email))
}

func (p *Postgres) GetUser(ctx context.Context, id int64) (User, error) {
	return scanUser(p.pool.QueryRow(ctx, userSelect+`WHERE u.id = $1`, id))
}

func (p *Postgres) ListUsers(ctx context.Context) ([]User, error) {
	rows, err := p.pool.Query(ctx, userSelect+`ORDER BY u.created_at`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	users := []User{}
	for rows.Next() {
		u, err := scanUser(rows)
		if err != nil {
			return nil, err
		}
		users = append(users, u)
	}
	return users, rows.Err()
}

func (p *Postgres) DeleteUser(ctx context.Context, id int64) error {
	tag, err := p.pool.Exec(ctx, `DELETE FROM admin_users WHERE id = $1`, id)
	if err == nil && tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return err
}

func (p *Postgres) SetPassword(ctx context.Context, id int64, passwordHash string, mustChange bool) error {
	tag, err := p.pool.Exec(ctx, `UPDATE admin_users SET password_hash = $2, must_change_password = $3 WHERE id = $1`, id, passwordHash, mustChange)
	if err == nil && tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return err
}

func (p *Postgres) CountUsers(ctx context.Context) (int, error) {
	var n int
	err := p.pool.QueryRow(ctx, `SELECT count(*) FROM admin_users`).Scan(&n)
	return n, err
}

func (p *Postgres) CreateSession(ctx context.Context, tokenHash []byte, userID int64, expires time.Time) error {
	tx, err := p.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx) //nolint:errcheck
	if _, err := tx.Exec(ctx, `DELETE FROM admin_sessions WHERE expires_at < now()`); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `INSERT INTO admin_sessions (token_hash, user_id, expires_at) VALUES ($1, $2, $3)`,
		tokenHash, userID, expires); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `UPDATE admin_users SET last_login_at = now() WHERE id = $1`, userID); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func (p *Postgres) SessionUser(ctx context.Context, tokenHash []byte) (User, error) {
	return scanUser(p.pool.QueryRow(ctx, userSelect+`
		JOIN admin_sessions s ON s.user_id = u.id
		WHERE s.token_hash = $1 AND s.expires_at > now()`, tokenHash))
}

func (p *Postgres) DeleteSession(ctx context.Context, tokenHash []byte) error {
	_, err := p.pool.Exec(ctx, `DELETE FROM admin_sessions WHERE token_hash = $1`, tokenHash)
	return err
}

func (p *Postgres) DeleteOtherSessions(ctx context.Context, userID int64, keep []byte) error {
	_, err := p.pool.Exec(ctx, `DELETE FROM admin_sessions WHERE user_id = $1 AND token_hash <> $2`, userID, keep)
	return err
}

// SetWeeklySummary turns the Sunday summary email on or off for one staff member.
func (p *Postgres) SetWeeklySummary(ctx context.Context, id int64, on bool) error {
	tag, err := p.pool.Exec(ctx, `UPDATE admin_users SET weekly_summary = $2 WHERE id = $1`, id, on)
	if err == nil && tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return err
}
