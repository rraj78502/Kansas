package store

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// ErrGoogleMismatch means the admin account is linked to a different Google account.
var ErrGoogleMismatch = errors.New("linked to a different Google account")

// PushNotification is a notification sent to opted-in browsers.
type PushNotification struct {
	ID         int64      `json:"id"`
	Title      string     `json:"title"`
	Body       string     `json:"body"`
	Link       string     `json:"link"`
	SentBy     string     `json:"sentBy"`
	Status     string     `json:"status"`
	Recipients int        `json:"recipients"`
	Delivered  int        `json:"delivered"`
	Failed     int        `json:"failed"`
	CreatedAt  time.Time  `json:"createdAt"`
	FinishedAt *time.Time `json:"finishedAt"`
}

// PushStore keeps push tokens, sent notifications and Google account links.
type PushStore interface {
	LinkGoogle(ctx context.Context, userID int64, sub string) error
	SavePushToken(ctx context.Context, token, userAgent string) error
	DeletePushTokens(ctx context.Context, tokens ...string) error
	CountPushTokens(ctx context.Context) (int, error)
	ListPushTokens(ctx context.Context) ([]string, error)
	CreatePushNotification(ctx context.Context, n PushNotification, sentBy int64) (PushNotification, error)
	FinishPushNotification(ctx context.Context, id int64, delivered, failed int, status string) error
	ListPushNotifications(ctx context.Context, limit int) ([]PushNotification, error)
}

func (p *Postgres) LinkGoogle(ctx context.Context, userID int64, sub string) error {
	tag, err := p.pool.Exec(ctx, `
		UPDATE admin_users SET google_sub = $2
		WHERE id = $1 AND (google_sub IS NULL OR google_sub = $2)`, userID, sub)
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" {
		return ErrGoogleMismatch // that Google account is linked to another admin
	}
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrGoogleMismatch
	}
	return nil
}

func (p *Postgres) SavePushToken(ctx context.Context, token, userAgent string) error {
	_, err := p.pool.Exec(ctx, `
		INSERT INTO push_tokens (token, user_agent) VALUES ($1, $2)
		ON CONFLICT (token) DO UPDATE SET last_seen_at = now(), user_agent = EXCLUDED.user_agent`, token, userAgent)
	return err
}

func (p *Postgres) DeletePushTokens(ctx context.Context, tokens ...string) error {
	if len(tokens) == 0 {
		return nil
	}
	_, err := p.pool.Exec(ctx, `DELETE FROM push_tokens WHERE token = ANY($1)`, tokens)
	return err
}

func (p *Postgres) CountPushTokens(ctx context.Context) (int, error) {
	var n int
	err := p.pool.QueryRow(ctx, `SELECT count(*) FROM push_tokens`).Scan(&n)
	return n, err
}

func (p *Postgres) ListPushTokens(ctx context.Context) ([]string, error) {
	rows, err := p.pool.Query(ctx, `SELECT token FROM push_tokens ORDER BY created_at`)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[string])
}

const pushCols = `n.id, n.title, n.body, n.link, COALESCE(u.name, ''), n.status, n.recipients, n.delivered, n.failed, n.created_at, n.finished_at`

func scanPush(row pgx.Row) (PushNotification, error) {
	var n PushNotification
	err := row.Scan(&n.ID, &n.Title, &n.Body, &n.Link, &n.SentBy, &n.Status, &n.Recipients, &n.Delivered, &n.Failed, &n.CreatedAt, &n.FinishedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return n, ErrNotFound
	}
	return n, err
}

func (p *Postgres) CreatePushNotification(ctx context.Context, n PushNotification, sentBy int64) (PushNotification, error) {
	var id int64
	if err := p.pool.QueryRow(ctx, `
		INSERT INTO push_notifications (title, body, link, sent_by, recipients) VALUES ($1, $2, $3, $4, $5)
		RETURNING id`, n.Title, n.Body, n.Link, sentBy, n.Recipients).Scan(&id); err != nil {
		return n, err
	}
	return scanPush(p.pool.QueryRow(ctx, `SELECT `+pushCols+` FROM push_notifications n
		LEFT JOIN admin_users u ON u.id = n.sent_by WHERE n.id = $1`, id))
}

func (p *Postgres) FinishPushNotification(ctx context.Context, id int64, delivered, failed int, status string) error {
	_, err := p.pool.Exec(ctx, `
		UPDATE push_notifications SET delivered = $2, failed = $3, status = $4, finished_at = now()
		WHERE id = $1`, id, delivered, failed, status)
	return err
}

func (p *Postgres) ListPushNotifications(ctx context.Context, limit int) ([]PushNotification, error) {
	rows, err := p.pool.Query(ctx, `SELECT `+pushCols+` FROM push_notifications n
		LEFT JOIN admin_users u ON u.id = n.sent_by ORDER BY n.created_at DESC LIMIT $1`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []PushNotification{}
	for rows.Next() {
		n, err := scanPush(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, n)
	}
	return out, rows.Err()
}
