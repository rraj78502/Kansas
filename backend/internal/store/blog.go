package store

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// BlogPost is an article on /blog.
type BlogPost struct {
	ID              int64      `json:"id"`
	Slug            string     `json:"slug"`
	Title           string     `json:"title"`
	Summary         string     `json:"summary"`
	MetaDescription string     `json:"metaDescription"`
	Body            string     `json:"body"`
	Image           string     `json:"image"`
	ImageAlt        string     `json:"imageAlt"`
	Tags            []string   `json:"tags"`
	Published       bool       `json:"published"`
	PublishedAt     *time.Time `json:"publishedAt"`
	CreatedAt       time.Time  `json:"createdAt"`
	UpdatedAt       time.Time  `json:"updatedAt"`
}

const blogCols = `id, slug, title, summary, meta_description, body, image, image_alt, tags, published, published_at, created_at, updated_at`

func scanBlogPost(row pgx.Row) (BlogPost, error) {
	var b BlogPost
	err := row.Scan(&b.ID, &b.Slug, &b.Title, &b.Summary, &b.MetaDescription, &b.Body, &b.Image, &b.ImageAlt, &b.Tags,
		&b.Published, &b.PublishedAt, &b.CreatedAt, &b.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return b, ErrNotFound
	}
	if b.Tags == nil {
		b.Tags = []string{}
	}
	return b, err
}

// ListBlogPosts returns posts newest first. publishedOnly hides drafts;
// tag, if set, keeps posts with that tag; limit 0 means all.
func (p *Postgres) ListBlogPosts(ctx context.Context, publishedOnly bool, tag string, limit int) ([]BlogPost, error) {
	if limit <= 0 {
		limit = 1000
	}
	rows, err := p.pool.Query(ctx, `SELECT `+blogCols+` FROM blog_posts
		WHERE (published OR NOT $1) AND ($2 = '' OR $2 = ANY(tags))
		ORDER BY coalesce(published_at, created_at) DESC, id DESC LIMIT $3`, publishedOnly, tag, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []BlogPost{}
	for rows.Next() {
		b, err := scanBlogPost(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, b)
	}
	return out, rows.Err()
}

func (p *Postgres) GetBlogPost(ctx context.Context, slug string) (BlogPost, error) {
	return scanBlogPost(p.pool.QueryRow(ctx, `SELECT `+blogCols+` FROM blog_posts WHERE slug = $1`, slug))
}

func (p *Postgres) GetBlogPostByID(ctx context.Context, id int64) (BlogPost, error) {
	return scanBlogPost(p.pool.QueryRow(ctx, `SELECT `+blogCols+` FROM blog_posts WHERE id = $1`, id))
}

// SaveBlogPost creates (ID 0) or updates a post. The publish date is set the
// first time a post is published and kept after that.
func (p *Postgres) SaveBlogPost(ctx context.Context, b BlogPost) (BlogPost, error) {
	var row pgx.Row
	if b.ID == 0 {
		row = p.pool.QueryRow(ctx, `INSERT INTO blog_posts (slug, title, summary, meta_description, body, image, image_alt, tags, published, published_at)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, CASE WHEN $9 THEN now() END) RETURNING `+blogCols,
			b.Slug, b.Title, b.Summary, b.MetaDescription, b.Body, b.Image, b.ImageAlt, b.Tags, b.Published)
	} else {
		row = p.pool.QueryRow(ctx, `UPDATE blog_posts SET slug = $2, title = $3, summary = $4, meta_description = $5, body = $6,
			image = $7, image_alt = $8, tags = $9, published = $10,
			published_at = CASE WHEN $10 THEN coalesce(published_at, now()) ELSE published_at END, updated_at = now()
			WHERE id = $1 RETURNING `+blogCols,
			b.ID, b.Slug, b.Title, b.Summary, b.MetaDescription, b.Body, b.Image, b.ImageAlt, b.Tags, b.Published)
	}
	out, err := scanBlogPost(row)
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" {
		return out, ErrConflict
	}
	return out, err
}

func (p *Postgres) DeleteBlogPost(ctx context.Context, id int64) error {
	tag, err := p.pool.Exec(ctx, `DELETE FROM blog_posts WHERE id = $1`, id)
	if err == nil && tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return err
}
