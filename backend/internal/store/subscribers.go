package store

import (
	"context"

	"github.com/jackc/pgx/v5"
)

func (p *Postgres) Subscribe(ctx context.Context, email string) (bool, error) {
	tag, err := p.pool.Exec(ctx, `
		INSERT INTO newsletter_subscribers (email) VALUES ($1)
		ON CONFLICT (email) DO NOTHING`, email)
	if err != nil {
		return false, err
	}
	return tag.RowsAffected() == 1, nil
}

func (p *Postgres) ListSubscribers(ctx context.Context, query string, limit, offset int) ([]Subscriber, int, error) {
	pattern := "%"
	if query != "" {
		pattern = likePattern(query)
	}
	var total int
	if err := p.pool.QueryRow(ctx, `SELECT count(*) FROM newsletter_subscribers WHERE email ILIKE $1`, pattern).Scan(&total); err != nil {
		return nil, 0, err
	}
	rows, err := p.pool.Query(ctx, `
		SELECT id, email, created_at FROM newsletter_subscribers
		WHERE email ILIKE $1 ORDER BY created_at DESC, id DESC LIMIT $2 OFFSET $3`, pattern, limit, offset)
	if err != nil {
		return nil, 0, err
	}
	items, err := pgx.CollectRows(rows, pgx.RowToStructByPos[Subscriber])
	if items == nil {
		items = []Subscriber{}
	}
	return items, total, err
}

func (p *Postgres) DeleteSubscriber(ctx context.Context, id int64) error {
	tag, err := p.pool.Exec(ctx, `DELETE FROM newsletter_subscribers WHERE id = $1`, id)
	if err == nil && tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return err
}
