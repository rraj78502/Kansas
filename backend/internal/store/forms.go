package store

import (
	"context"
	"errors"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

const formCols = `f.id, f.slug, f.name, f.title, f.intro, f.fields, f.submit_label, f.success_message, f.default_source, f.active,
	f.created_at, f.updated_at,
	(SELECT count(*) FROM enquiries e WHERE e.form_id = f.id),
	(SELECT count(*) FROM enquiries e WHERE e.form_id = f.id AND e.created_at >= now() - interval '30 days'),
	(SELECT max(e.created_at) FROM enquiries e WHERE e.form_id = f.id)`

func scanForm(row pgx.Row) (LeadForm, error) {
	var f LeadForm
	err := row.Scan(&f.ID, &f.Slug, &f.Name, &f.Title, &f.Intro, &f.Fields, &f.SubmitLabel, &f.SuccessMessage, &f.DefaultSource,
		&f.Active, &f.CreatedAt, &f.UpdatedAt, &f.Leads, &f.Leads30, &f.LastLeadAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return f, ErrNotFound
	}
	if f.Fields == nil {
		f.Fields = []FormField{}
	}
	return f, err
}

func (p *Postgres) ListForms(ctx context.Context) ([]LeadForm, error) {
	rows, err := p.pool.Query(ctx, `SELECT `+formCols+` FROM lead_forms f ORDER BY f.active DESC, f.updated_at DESC, f.id DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []LeadForm{}
	for rows.Next() {
		f, err := scanForm(rows)
		if err != nil {
			return nil, err
		}
		items = append(items, f)
	}
	return items, rows.Err()
}

func (p *Postgres) GetForm(ctx context.Context, id int64) (LeadForm, error) {
	return scanForm(p.pool.QueryRow(ctx, `SELECT `+formCols+` FROM lead_forms f WHERE f.id = $1`, id))
}

func (p *Postgres) GetFormBySlug(ctx context.Context, slug string) (LeadForm, error) {
	return scanForm(p.pool.QueryRow(ctx, `SELECT `+formCols+` FROM lead_forms f WHERE f.slug = $1`, strings.ToLower(slug)))
}

// SaveForm creates the form when f.ID is 0, otherwise updates it.
// A slug that another form already uses returns ErrConflict.
func (p *Postgres) SaveForm(ctx context.Context, f *LeadForm, by int64) error {
	var id int64
	var err error
	if f.ID == 0 {
		err = p.pool.QueryRow(ctx, `
			INSERT INTO lead_forms (slug, name, title, intro, fields, submit_label, success_message, default_source, active, created_by)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, NULLIF($10, 0)) RETURNING id`,
			f.Slug, f.Name, f.Title, f.Intro, f.Fields, f.SubmitLabel, f.SuccessMessage, f.DefaultSource, f.Active, by).Scan(&id)
	} else {
		err = p.pool.QueryRow(ctx, `
			UPDATE lead_forms SET slug = $2, name = $3, title = $4, intro = $5, fields = $6, submit_label = $7,
				success_message = $8, default_source = $9, active = $10, updated_at = now()
			WHERE id = $1 RETURNING id`,
			f.ID, f.Slug, f.Name, f.Title, f.Intro, f.Fields, f.SubmitLabel, f.SuccessMessage, f.DefaultSource, f.Active).Scan(&id)
	}
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	}
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" {
		return ErrConflict
	}
	if err != nil {
		return err
	}
	saved, err := p.GetForm(ctx, id)
	if err == nil {
		*f = saved
	}
	return err
}

// DeleteForm removes a form that has no leads. One with leads returns
// ErrConflict: switch it off instead, so its leads keep their form name.
func (p *Postgres) DeleteForm(ctx context.Context, id int64) error {
	tag, err := p.pool.Exec(ctx, `DELETE FROM lead_forms f WHERE f.id = $1 AND NOT EXISTS (SELECT 1 FROM enquiries e WHERE e.form_id = f.id)`, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		if _, err := p.GetForm(ctx, id); err != nil {
			return err
		}
		return ErrConflict
	}
	return nil
}
