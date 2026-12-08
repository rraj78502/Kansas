// Package store persists enquiries and newsletter subscribers in PostgreSQL.
package store

import (
	"context"
	"embed"
	"fmt"
	"io/fs"
	"sort"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Enquiry is a contact or visa enquiry submitted from the website.
type Enquiry struct {
	ID        int64     `json:"id"`
	Name      string    `json:"name"`
	Email     string    `json:"email"`
	Phone     string    `json:"phone"`
	Message   string    `json:"message"`
	Course    string    `json:"course"`
	Country   string    `json:"country"`
	VisaType  string    `json:"visaType"`
	Source    string    `json:"source"`
	CreatedAt time.Time `json:"createdAt"`
}

// Subscriber is a newsletter sign-up.
type Subscriber struct {
	ID        int64     `json:"id"`
	Email     string    `json:"email"`
	CreatedAt time.Time `json:"createdAt"`
}

// Store is what the HTTP layer needs; tests substitute a fake.
type Store interface {
	CreateEnquiry(ctx context.Context, e *Enquiry) error
	ListEnquiries(ctx context.Context, limit int) ([]Enquiry, error)
	Subscribe(ctx context.Context, email string) (created bool, err error)
	ListSubscribers(ctx context.Context, limit int) ([]Subscriber, error)
	Ping(ctx context.Context) error
}

// Postgres implements Store.
type Postgres struct {
	pool *pgxpool.Pool
}

func NewPostgres(pool *pgxpool.Pool) *Postgres { return &Postgres{pool: pool} }

func (p *Postgres) Ping(ctx context.Context) error { return p.pool.Ping(ctx) }

func (p *Postgres) CreateEnquiry(ctx context.Context, e *Enquiry) error {
	return p.pool.QueryRow(ctx, `
		INSERT INTO enquiries (name, email, phone, message, course, country, visa_type, source)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
		RETURNING id, created_at`,
		e.Name, e.Email, e.Phone, e.Message, e.Course, e.Country, e.VisaType, e.Source,
	).Scan(&e.ID, &e.CreatedAt)
}

func (p *Postgres) ListEnquiries(ctx context.Context, limit int) ([]Enquiry, error) {
	rows, err := p.pool.Query(ctx, `
		SELECT id, name, email, phone, message, course, country, visa_type, source, created_at
		FROM enquiries ORDER BY created_at DESC LIMIT $1`, limit)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (Enquiry, error) {
		var e Enquiry
		err := r.Scan(&e.ID, &e.Name, &e.Email, &e.Phone, &e.Message, &e.Course, &e.Country, &e.VisaType, &e.Source, &e.CreatedAt)
		return e, err
	})
}

func (p *Postgres) Subscribe(ctx context.Context, email string) (bool, error) {
	tag, err := p.pool.Exec(ctx, `
		INSERT INTO newsletter_subscribers (email) VALUES ($1)
		ON CONFLICT (email) DO NOTHING`, email)
	if err != nil {
		return false, err
	}
	return tag.RowsAffected() == 1, nil
}

func (p *Postgres) ListSubscribers(ctx context.Context, limit int) ([]Subscriber, error) {
	rows, err := p.pool.Query(ctx, `
		SELECT id, email, created_at FROM newsletter_subscribers ORDER BY created_at DESC LIMIT $1`, limit)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[Subscriber])
}

//go:embed migrations/*.sql
var migrations embed.FS

// Migrate applies any embedded migrations not yet recorded in schema_migrations.
// An advisory lock keeps two instances starting at once from racing.
func Migrate(ctx context.Context, pool *pgxpool.Pool) error {
	conn, err := pool.Acquire(ctx)
	if err != nil {
		return err
	}
	defer conn.Release()

	const lockID = 7_452_019
	if _, err := conn.Exec(ctx, `SELECT pg_advisory_lock($1)`, lockID); err != nil {
		return err
	}
	defer conn.Exec(context.Background(), `SELECT pg_advisory_unlock($1)`, lockID) //nolint:errcheck

	if _, err := conn.Exec(ctx, `CREATE TABLE IF NOT EXISTS schema_migrations (
		version TEXT PRIMARY KEY, applied_at TIMESTAMPTZ NOT NULL DEFAULT now())`); err != nil {
		return err
	}

	files, err := fs.Glob(migrations, "migrations/*.sql")
	if err != nil {
		return err
	}
	sort.Strings(files)

	for _, f := range files {
		var exists bool
		if err := conn.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM schema_migrations WHERE version = $1)`, f).Scan(&exists); err != nil {
			return err
		}
		if exists {
			continue
		}
		sql, err := migrations.ReadFile(f)
		if err != nil {
			return err
		}
		tx, err := conn.Begin(ctx)
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, string(sql)); err != nil {
			tx.Rollback(ctx) //nolint:errcheck
			return fmt.Errorf("migration %s: %w", f, err)
		}
		if _, err := tx.Exec(ctx, `INSERT INTO schema_migrations (version) VALUES ($1)`, f); err != nil {
			tx.Rollback(ctx) //nolint:errcheck
			return err
		}
		if err := tx.Commit(ctx); err != nil {
			return err
		}
	}
	return nil
}
