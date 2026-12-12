package store

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/rraj78502/Kansas/backend/internal/content"
)

// Student is a "VISA Granted" success story shown on the homepage.
type Student struct {
	ID        int64     `json:"id"`
	Name      string    `json:"name"`
	Country   string    `json:"country"`
	Course    string    `json:"course"`
	Photo     string    `json:"photo"`
	Quote     string    `json:"quote"`
	Position  int       `json:"position"`
	Published bool      `json:"published"`
	CreatedAt time.Time `json:"createdAt"`
	UpdatedAt time.Time `json:"updatedAt"`
}

// Page is a simple text page linked from the footer.
type Page struct {
	Slug      string    `json:"slug"`
	Title     string    `json:"title"`
	Body      string    `json:"body"`
	Published bool      `json:"published"`
	Position  int       `json:"position"`
	Section   string    `json:"section"`
	UpdatedAt time.Time `json:"updatedAt"`
}

// ContentStore is the editable-website part of the store.
type ContentStore interface {
	GetSettings(ctx context.Context) (content.Settings, *time.Time, error)
	SaveSettings(ctx context.Context, s content.Settings, userID int64) error

	ListStudents(ctx context.Context, publishedOnly bool) ([]Student, error)
	GetStudent(ctx context.Context, id int64) (Student, error)
	CreateStudent(ctx context.Context, s Student) (Student, error)
	UpdateStudent(ctx context.Context, s Student) (Student, error)
	DeleteStudent(ctx context.Context, id int64) error
	ReorderStudents(ctx context.Context, ids []int64) error
	PhotoInUse(ctx context.Context, photo string) (bool, error)

	ListPages(ctx context.Context, publishedOnly bool) ([]Page, error)
	GetPage(ctx context.Context, slug string) (Page, error)
	UpdatePage(ctx context.Context, p Page) (Page, error)
}

func (p *Postgres) GetSettings(ctx context.Context) (content.Settings, *time.Time, error) {
	s := content.Defaults()
	var raw []byte
	var updated time.Time
	err := p.pool.QueryRow(ctx, `SELECT value, updated_at FROM site_settings WHERE key = 'settings'`).Scan(&raw, &updated)
	if errors.Is(err, pgx.ErrNoRows) {
		return s, nil, nil
	}
	if err != nil {
		return s, nil, err
	}
	// Stored values override the defaults field by field.
	if err := json.Unmarshal(raw, &s); err != nil {
		return content.Defaults(), nil, err
	}
	return s, &updated, nil
}

func (p *Postgres) SaveSettings(ctx context.Context, s content.Settings, userID int64) error {
	raw, err := json.Marshal(s)
	if err != nil {
		return err
	}
	_, err = p.pool.Exec(ctx, `
		INSERT INTO site_settings (key, value, updated_at, updated_by) VALUES ('settings', $1, now(), $2)
		ON CONFLICT (key) DO UPDATE SET value = EXCLUDED.value, updated_at = now(), updated_by = EXCLUDED.updated_by`,
		raw, userID)
	return err
}

const studentCols = `id, name, country, course, photo, quote, position, published, created_at, updated_at`

func scanStudent(row pgx.Row) (Student, error) {
	var s Student
	err := row.Scan(&s.ID, &s.Name, &s.Country, &s.Course, &s.Photo, &s.Quote, &s.Position, &s.Published, &s.CreatedAt, &s.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return s, ErrNotFound
	}
	return s, err
}

func (p *Postgres) ListStudents(ctx context.Context, publishedOnly bool) ([]Student, error) {
	rows, err := p.pool.Query(ctx, `SELECT `+studentCols+` FROM students WHERE published OR NOT $1 ORDER BY position, id`, publishedOnly)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Student{}
	for rows.Next() {
		s, err := scanStudent(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, rows.Err()
}

func (p *Postgres) GetStudent(ctx context.Context, id int64) (Student, error) {
	return scanStudent(p.pool.QueryRow(ctx, `SELECT `+studentCols+` FROM students WHERE id = $1`, id))
}

func (p *Postgres) CreateStudent(ctx context.Context, s Student) (Student, error) {
	return scanStudent(p.pool.QueryRow(ctx, `
		INSERT INTO students (name, country, course, photo, published, quote, position)
		VALUES ($1, $2, $3, $4, $5, $6, COALESCE((SELECT max(position) FROM students), 0) + 1)
		RETURNING `+studentCols, s.Name, s.Country, s.Course, s.Photo, s.Published, s.Quote))
}

func (p *Postgres) UpdateStudent(ctx context.Context, s Student) (Student, error) {
	return scanStudent(p.pool.QueryRow(ctx, `
		UPDATE students SET name = $2, country = $3, course = $4, photo = $5, published = $6, quote = $7, updated_at = now()
		WHERE id = $1 RETURNING `+studentCols, s.ID, s.Name, s.Country, s.Course, s.Photo, s.Published, s.Quote))
}

func (p *Postgres) DeleteStudent(ctx context.Context, id int64) error {
	tag, err := p.pool.Exec(ctx, `DELETE FROM students WHERE id = $1`, id)
	if err == nil && tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return err
}

// ReorderStudents sets positions to the order of ids. Students not listed keep
// their place after the listed ones.
func (p *Postgres) ReorderStudents(ctx context.Context, ids []int64) error {
	tx, err := p.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx) //nolint:errcheck
	for i, id := range ids {
		if _, err := tx.Exec(ctx, `UPDATE students SET position = $2 WHERE id = $1`, id, i+1); err != nil {
			return err
		}
	}
	if _, err := tx.Exec(ctx, `UPDATE students SET position = position + $1 WHERE NOT (id = ANY($2))`, len(ids), ids); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func (p *Postgres) PhotoInUse(ctx context.Context, photo string) (bool, error) {
	var used bool
	err := p.pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM students WHERE photo = $1) OR EXISTS (SELECT 1 FROM blog_posts WHERE image = $1)`, photo).Scan(&used)
	return used, err
}

const pageCols = `slug, title, body, published, position, section, updated_at`

func scanPage(row pgx.Row) (Page, error) {
	var pg Page
	err := row.Scan(&pg.Slug, &pg.Title, &pg.Body, &pg.Published, &pg.Position, &pg.Section, &pg.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return pg, ErrNotFound
	}
	return pg, err
}

func (p *Postgres) ListPages(ctx context.Context, publishedOnly bool) ([]Page, error) {
	rows, err := p.pool.Query(ctx, `SELECT `+pageCols+` FROM pages WHERE published OR NOT $1 ORDER BY section, position`, publishedOnly)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Page{}
	for rows.Next() {
		pg, err := scanPage(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, pg)
	}
	return out, rows.Err()
}

func (p *Postgres) GetPage(ctx context.Context, slug string) (Page, error) {
	return scanPage(p.pool.QueryRow(ctx, `SELECT `+pageCols+` FROM pages WHERE slug = $1`, slug))
}

func (p *Postgres) UpdatePage(ctx context.Context, pg Page) (Page, error) {
	return scanPage(p.pool.QueryRow(ctx, `
		UPDATE pages SET title = $2, body = $3, published = $4, updated_at = now()
		WHERE slug = $1 RETURNING `+pageCols, pg.Slug, pg.Title, pg.Body, pg.Published))
}
