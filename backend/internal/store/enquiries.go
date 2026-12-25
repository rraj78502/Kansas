package store

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"
)

const enquiryCols = `id, name, email, phone, message, course, country, visa_type, source, status, notes, details, created_at, updated_at,
	form_id, COALESCE((SELECT f.name FROM lead_forms f WHERE f.id = enquiries.form_id), ''), person_key,
	campaign, utm_source, utm_medium, utm_campaign, referrer_host, landing_path, channel`

func scanEnquiry(row pgx.Row) (Enquiry, error) {
	var e Enquiry
	err := row.Scan(&e.ID, &e.Name, &e.Email, &e.Phone, &e.Message, &e.Course, &e.Country, &e.VisaType,
		&e.Source, &e.Status, &e.Notes, &e.Details, &e.CreatedAt, &e.UpdatedAt,
		&e.FormID, &e.FormName, &e.PersonKey, &e.Campaign, &e.UTMSource, &e.UTMMedium, &e.UTMCampaign, &e.ReferrerHost, &e.LandingPath, &e.Channel)
	if errors.Is(err, pgx.ErrNoRows) {
		return e, ErrNotFound
	}
	return e, err
}

func (p *Postgres) CreateEnquiry(ctx context.Context, e *Enquiry) error {
	row := p.pool.QueryRow(ctx, `
		INSERT INTO enquiries (name, email, phone, message, course, country, visa_type, source, details,
			form_id, campaign, utm_source, utm_medium, utm_campaign, referrer_host, landing_path, channel, person_key)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17, kansas_person_key($2, $3))
		RETURNING `+enquiryCols,
		e.Name, e.Email, e.Phone, e.Message, e.Course, e.Country, e.VisaType, e.Source, details(e.Details),
		e.FormID, e.Campaign, e.UTMSource, e.UTMMedium, e.UTMCampaign, e.ReferrerHost, e.LandingPath, e.Channel)
	created, err := scanEnquiry(row)
	if err == nil {
		*e = created
	}
	return err
}

// likePattern escapes LIKE wildcards so user input is matched literally.
func likePattern(q string) string {
	r := strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)
	return "%" + r.Replace(q) + "%"
}

func (p *Postgres) ListEnquiries(ctx context.Context, f EnquiryFilter) ([]Enquiry, int, error) {
	var where []string
	var args []any
	add := func(cond string, v any) {
		args = append(args, v)
		where = append(where, fmt.Sprintf(cond, len(args)))
	}
	if f.Query != "" {
		add(`(name ILIKE $%[1]d OR email ILIKE $%[1]d OR phone ILIKE $%[1]d OR country ILIKE $%[1]d OR course ILIKE $%[1]d OR visa_type ILIKE $%[1]d)`, likePattern(f.Query))
	}
	if f.Status != "" {
		add(`status = $%d`, f.Status)
	}
	if f.Source != "" {
		add(`source = $%d`, f.Source)
	}
	if f.FormID != 0 {
		add(`form_id = $%d`, f.FormID)
	}
	if f.Campaign != "" {
		if f.Campaign == "(none)" {
			where = append(where, `campaign = ''`)
		} else {
			add(`campaign = $%d`, f.Campaign)
		}
	}
	clause := ""
	if len(where) > 0 {
		clause = "WHERE " + strings.Join(where, " AND ")
	}

	var total int
	if err := p.pool.QueryRow(ctx, `SELECT count(*) FROM enquiries `+clause, args...).Scan(&total); err != nil {
		return nil, 0, err
	}

	args = append(args, f.Limit, f.Offset)
	rows, err := p.pool.Query(ctx, fmt.Sprintf(`SELECT %s FROM enquiries %s ORDER BY created_at DESC, id DESC LIMIT $%d OFFSET $%d`,
		enquiryCols, clause, len(args)-1, len(args)), args...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	items := []Enquiry{}
	for rows.Next() {
		e, err := scanEnquiry(rows)
		if err != nil {
			return nil, 0, err
		}
		items = append(items, e)
	}
	return items, total, rows.Err()
}

func (p *Postgres) GetEnquiry(ctx context.Context, id int64) (Enquiry, error) {
	return scanEnquiry(p.pool.QueryRow(ctx, `SELECT `+enquiryCols+` FROM enquiries WHERE id = $1`, id))
}

func (p *Postgres) UpdateEnquiry(ctx context.Context, id int64, u EnquiryUpdate) (Enquiry, error) {
	return scanEnquiry(p.pool.QueryRow(ctx, `
		UPDATE enquiries SET
			status = COALESCE($2, status),
			notes = COALESCE($3, notes),
			updated_at = now()
		WHERE id = $1
		RETURNING `+enquiryCols, id, u.Status, u.Notes))
}

func (p *Postgres) DeleteEnquiry(ctx context.Context, id int64) error {
	tag, err := p.pool.Exec(ctx, `DELETE FROM enquiries WHERE id = $1`, id)
	if err == nil && tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return err
}

func (p *Postgres) Stats(ctx context.Context) (Stats, error) {
	var s Stats
	err := p.pool.QueryRow(ctx, `
		SELECT
			(SELECT count(*) FROM enquiries),
			(SELECT count(*) FROM enquiries WHERE status = 'new'),
			(SELECT count(*) FROM enquiries WHERE created_at >= now() - interval '7 days'),
			(SELECT count(*) FROM enquiries WHERE created_at >= now() - interval '14 days' AND created_at < now() - interval '7 days'),
			(SELECT count(*) FROM newsletter_subscribers)`,
	).Scan(&s.TotalEnquiries, &s.NewEnquiries, &s.EnquiriesLast7, &s.EnquiriesPrev7, &s.TotalSubscribers)
	if err != nil {
		return s, err
	}

	// Daily counts for the last 30 days in Nepal time, including empty days.
	rows, err := p.pool.Query(ctx, `
		WITH days AS (
			SELECT generate_series(
				(now() AT TIME ZONE 'Asia/Kathmandu')::date - 29,
				(now() AT TIME ZONE 'Asia/Kathmandu')::date,
				interval '1 day')::date AS day
		)
		SELECT to_char(d.day, 'YYYY-MM-DD'), count(e.id)
		FROM days d
		LEFT JOIN enquiries e ON (e.created_at AT TIME ZONE 'Asia/Kathmandu')::date = d.day
		GROUP BY d.day ORDER BY d.day`)
	if err != nil {
		return s, err
	}
	s.Daily, err = pgx.CollectRows(rows, pgx.RowToStructByPos[DayCount])
	if err != nil {
		return s, err
	}

	breakdown := func(sql string) ([]LabelCount, error) {
		rows, err := p.pool.Query(ctx, sql)
		if err != nil {
			return nil, err
		}
		return pgx.CollectRows(rows, pgx.RowToStructByPos[LabelCount])
	}
	if s.ByStatus, err = breakdown(`SELECT status, count(*) FROM enquiries GROUP BY status`); err != nil {
		return s, err
	}
	if s.BySource, err = breakdown(`SELECT source, count(*) FROM enquiries GROUP BY source ORDER BY count(*) DESC`); err != nil {
		return s, err
	}
	if s.ByCountry, err = breakdown(`
		SELECT COALESCE(NULLIF(country, ''), 'Not specified'), count(*) FROM enquiries
		GROUP BY 1 ORDER BY count(*) DESC, 1 LIMIT 8`); err != nil {
		return s, err
	}
	// Where leads came from: the campaign tag, else the UTM source, else the referring site.
	if s.ByCampaign, err = breakdown(`
		SELECT COALESCE(NULLIF(campaign, ''), NULLIF(utm_source, ''), NULLIF(referrer_host, ''), 'Direct / not tracked'), count(*)
		FROM enquiries GROUP BY 1 ORDER BY count(*) DESC, 1 LIMIT 10`); err != nil {
		return s, err
	}
	s.ByForm, err = breakdown(`
		SELECT f.name, count(*) FROM enquiries e JOIN lead_forms f ON f.id = e.form_id
		GROUP BY f.name ORDER BY count(*) DESC, 1 LIMIT 10`)
	return s, err
}

func details(d []Detail) []Detail {
	if d == nil {
		return []Detail{}
	}
	return d
}
