package store

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
)

// Office check-in. See docs/plans/office-checkin.md.

var VisitReasons = []string{"counselling", "documents", "application", "visa", "classes", "payment", "other"}

type OfficeVisit struct {
	ID            int64      `json:"id"`
	Day           string     `json:"day"`
	Number        int        `json:"number"`
	Token         string     `json:"-"`
	Name          string     `json:"name"`
	Phone         string     `json:"phone"`
	Email         string     `json:"email"`
	PersonKey     string     `json:"-"`
	EnquiryID     *int64     `json:"enquiryId"`
	Returning     bool       `json:"returning"`
	Reason        string     `json:"reason"`
	Note          string     `json:"note"`
	Via           string     `json:"via"`
	Status        string     `json:"status"`
	AssignedTo    *int64     `json:"assignedTo"`
	AssignedName  string     `json:"assignedName"`
	Outcome       string     `json:"outcome"`
	CreatedAt     time.Time  `json:"createdAt"`
	CalledAt      *time.Time `json:"calledAt"`
	FinishedAt    *time.Time `json:"finishedAt"`
	Applications  int        `json:"applications"`  // open applications of the person
	Owner         string     `json:"owner"`         // who looks after their latest interest
	OwnerID       *int64     `json:"ownerId"`       //
	PreviousVisit *string    `json:"previousVisit"` // date of their last visit before this one
	Existing      bool       `json:"-"`             // CreateVisit found them already queued
}

const visitCols = `v.id, to_char(v.day, 'YYYY-MM-DD'), v.number, v.token, v.name, v.phone, v.email, v.person_key, v.enquiry_id, v.is_returning,
	v.reason, v.note, v.via, v.status, v.assigned_to, COALESCE(NULLIF(u.name, ''), u.email, ''), v.outcome, v.created_at, v.called_at, v.finished_at,
	(SELECT count(*)::int FROM applications a WHERE a.person_key = v.person_key AND a.stage NOT IN ('enrolled', 'withdrawn', 'visa_refused')),
	COALESCE(ow.name, ''), ow.id,
	(SELECT to_char(max(p.day), 'YYYY-MM-DD') FROM office_visits p WHERE p.person_key = v.person_key AND p.day < v.day)`

const visitFrom = ` FROM office_visits v
	LEFT JOIN admin_users u ON u.id = v.assigned_to
	LEFT JOIN LATERAL (SELECT ou.id, COALESCE(NULLIF(ou.name, ''), ou.email) AS name FROM lead_interests i JOIN admin_users ou ON ou.id = i.owner_id
		WHERE i.person_key = v.person_key ORDER BY i.updated_at DESC LIMIT 1) ow ON true `

func scanVisit(row pgx.Row) (OfficeVisit, error) {
	var v OfficeVisit
	err := row.Scan(&v.ID, &v.Day, &v.Number, &v.Token, &v.Name, &v.Phone, &v.Email, &v.PersonKey, &v.EnquiryID, &v.Returning,
		&v.Reason, &v.Note, &v.Via, &v.Status, &v.AssignedTo, &v.AssignedName, &v.Outcome, &v.CreatedAt, &v.CalledAt, &v.FinishedAt,
		&v.Applications, &v.Owner, &v.OwnerID, &v.PreviousVisit)
	if errors.Is(err, pgx.ErrNoRows) {
		return v, ErrNotFound
	}
	return v, err
}

// CreateVisit queues a visitor for today. They are matched to their existing
// enquiries by email or phone; a first-time visitor becomes a walk-in enquiry.
func (p *Postgres) CreateVisit(ctx context.Context, v *OfficeVisit, by int64) error {
	tx, err := p.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx) //nolint:errcheck
	if err := tx.QueryRow(ctx, `SELECT kansas_person_key($1, $2), to_char(`+nepalToday+`, 'YYYY-MM-DD')`, v.Email, v.Phone).Scan(&v.PersonKey, &v.Day); err != nil {
		return err
	}
	// Already in today's queue (a double tap, or a second scan): give back the same number.
	err = tx.QueryRow(ctx, `SELECT id, number, token, created_at FROM office_visits
		WHERE day = $1::date AND person_key = $2 AND status IN ('waiting', 'with_staff') ORDER BY id LIMIT 1`, v.Day, v.PersonKey).
		Scan(&v.ID, &v.Number, &v.Token, &v.CreatedAt)
	if err == nil {
		v.Existing = true
		return nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return err
	}
	err = tx.QueryRow(ctx, `SELECT id FROM enquiries WHERE person_key = $1 ORDER BY created_at DESC, id DESC LIMIT 1`, v.PersonKey).Scan(&v.EnquiryID)
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		var id int64
		msg := fmt.Sprintf("Visited the office (%s).", v.Reason)
		if v.Note != "" {
			msg += " " + v.Note
		}
		if err := tx.QueryRow(ctx, `INSERT INTO enquiries (name, email, phone, message, source, person_key) VALUES ($1, $2, $3, $4, 'walk-in', $5) RETURNING id`,
			v.Name, v.Email, v.Phone, msg, v.PersonKey).Scan(&id); err != nil {
			return err
		}
		v.EnquiryID = &id
		var seen bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM office_visits WHERE person_key = $1)`, v.PersonKey).Scan(&seen); err != nil {
			return err
		}
		v.Returning = seen
	case err != nil:
		return err
	default:
		v.Returning = true
	}
	if err := tx.QueryRow(ctx, `INSERT INTO checkin_counters (day, last) VALUES ($1::date, 1)
		ON CONFLICT (day) DO UPDATE SET last = checkin_counters.last + 1 RETURNING last`, v.Day).Scan(&v.Number); err != nil {
		return err
	}
	if err := tx.QueryRow(ctx, `INSERT INTO office_visits (day, number, token, name, phone, email, person_key, enquiry_id, is_returning, reason, note, via, created_by)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, NULLIF($13, 0)) RETURNING id, created_at`,
		v.Day, v.Number, v.Token, v.Name, v.Phone, v.Email, v.PersonKey, v.EnquiryID, v.Returning, v.Reason, v.Note, v.Via, by).Scan(&v.ID, &v.CreatedAt); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// ListVisits returns one day's visits (queue order), or a person's visits when personKey is set.
func (p *Postgres) ListVisits(ctx context.Context, day, personKey string) ([]OfficeVisit, error) {
	where, arg := `v.day = $1::date ORDER BY v.number`, any(day)
	if personKey != "" {
		where, arg = `v.person_key = $1 ORDER BY v.day DESC, v.number DESC LIMIT 50`, personKey
	}
	rows, err := p.pool.Query(ctx, `SELECT `+visitCols+visitFrom+`WHERE `+where, arg)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []OfficeVisit{}
	for rows.Next() {
		v, err := scanVisit(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, rows.Err()
}

func (p *Postgres) GetVisit(ctx context.Context, id int64) (OfficeVisit, error) {
	return scanVisit(p.pool.QueryRow(ctx, `SELECT `+visitCols+visitFrom+`WHERE v.id = $1`, id))
}

// VisitAction moves a visit along the queue.
type VisitAction struct {
	Action   string // call, assign, done, left, wait
	Assignee *int64 // assign: 0 = nobody
	Outcome  string
}

func (p *Postgres) UpdateVisit(ctx context.Context, id int64, a VisitAction, by int64) error {
	var q string
	args := []any{id}
	switch a.Action {
	case "call": // the person taking them in is the one clicking
		q = `UPDATE office_visits SET status = 'with_staff', assigned_to = NULLIF($2, 0), called_at = COALESCE(called_at, now()) WHERE id = $1 AND status IN ('waiting', 'with_staff')`
		args = append(args, by)
	case "assign":
		var who any
		if a.Assignee != nil && *a.Assignee > 0 {
			who = *a.Assignee
		}
		q = `UPDATE office_visits SET assigned_to = $2 WHERE id = $1 AND status IN ('waiting', 'with_staff')`
		args = append(args, who)
	case "done":
		q = `UPDATE office_visits SET status = 'done', outcome = $2, finished_at = now(), called_at = COALESCE(called_at, now()),
			assigned_to = COALESCE(assigned_to, NULLIF($3, 0)) WHERE id = $1 AND status IN ('waiting', 'with_staff')`
		args = append(args, a.Outcome, by)
	case "left":
		q = `UPDATE office_visits SET status = 'left', outcome = $2, finished_at = now() WHERE id = $1 AND status = 'waiting'`
		args = append(args, a.Outcome)
	case "wait": // undo a call or a close on the same day
		q = `UPDATE office_visits SET status = 'waiting', called_at = NULL, finished_at = NULL, outcome = ''
			WHERE id = $1 AND day = ` + nepalToday
	default:
		return &FieldError{Field: "action", Msg: "Unknown action."}
	}
	tag, err := p.pool.Exec(ctx, q, args...)
	if isFK(err) {
		return &FieldError{Field: "assignee", Msg: "Unknown staff member."}
	}
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		if _, err := p.GetVisit(ctx, id); err != nil {
			return err
		}
		return ErrConflict
	}
	return nil
}

// VisitorStatus is what a visitor sees on their phone: no other visitors' details.
type VisitorStatus struct {
	Number   int    `json:"number"`
	Status   string `json:"status"`
	Ahead    int    `json:"ahead"`
	With     string `json:"with"` // first name of the staff member
	Today    bool   `json:"today"`
	Reason   string `json:"reason"`
	Returned bool   `json:"returning"`
}

func (p *Postgres) VisitByToken(ctx context.Context, token string) (VisitorStatus, error) {
	var s VisitorStatus
	err := p.pool.QueryRow(ctx, `SELECT v.number, v.status,
			(SELECT count(*)::int FROM office_visits o WHERE o.day = v.day AND o.status = 'waiting' AND o.number < v.number),
			split_part(COALESCE(NULLIF(u.name, ''), ''), ' ', 1), v.day = `+nepalToday+`, v.reason, v.is_returning
		FROM office_visits v LEFT JOIN admin_users u ON u.id = v.assigned_to WHERE v.token = $1`, token).
		Scan(&s.Number, &s.Status, &s.Ahead, &s.With, &s.Today, &s.Reason, &s.Returned)
	if errors.Is(err, pgx.ErrNoRows) {
		return s, ErrNotFound
	}
	return s, err
}

type VisitStats struct {
	Visits      int          `json:"visits"`
	New         int          `json:"new"`
	Waiting     int          `json:"waiting"`
	WithStaff   int          `json:"withStaff"`
	Done        int          `json:"done"`
	Left        int          `json:"left"`
	AvgWaitMin  *float64     `json:"avgWaitMin"`
	AvgVisitMin *float64     `json:"avgVisitMin"`
	ByReason    []LabelCount `json:"byReason"`
	ByDay       []LabelCount `json:"byDay"`
}

// VisitStatsBetween summarises visits from..to (inclusive dates).
func (p *Postgres) VisitStatsBetween(ctx context.Context, from, to string) (VisitStats, error) {
	var s VisitStats
	err := p.pool.QueryRow(ctx, `SELECT count(*)::int, count(*) FILTER (WHERE NOT is_returning)::int,
			count(*) FILTER (WHERE status = 'waiting')::int, count(*) FILTER (WHERE status = 'with_staff')::int,
			count(*) FILTER (WHERE status = 'done')::int, count(*) FILTER (WHERE status = 'left')::int,
			round((avg(extract(epoch FROM called_at - created_at)) / 60)::numeric, 1)::float8,
			round((avg(extract(epoch FROM finished_at - called_at)) FILTER (WHERE status = 'done') / 60)::numeric, 1)::float8,
			COALESCE((SELECT json_agg(json_build_object('label', reason, 'count', n) ORDER BY n DESC) FROM (SELECT reason, count(*)::int n FROM office_visits
				WHERE day BETWEEN $1::date AND $2::date GROUP BY reason) r), '[]'),
			COALESCE((SELECT json_agg(json_build_object('label', to_char(day, 'YYYY-MM-DD'), 'count', n) ORDER BY day) FROM (SELECT day, count(*)::int n FROM office_visits
				WHERE day BETWEEN $1::date AND $2::date GROUP BY day) d), '[]')
		FROM office_visits WHERE day BETWEEN $1::date AND $2::date`, from, to).
		Scan(&s.Visits, &s.New, &s.Waiting, &s.WithStaff, &s.Done, &s.Left, &s.AvgWaitMin, &s.AvgVisitMin, &s.ByReason, &s.ByDay)
	return s, err
}

// CloseOldVisits ends visits left open on earlier days: still waiting → left, with staff → done.
func (p *Postgres) CloseOldVisits(ctx context.Context) (int64, error) {
	tag, err := p.pool.Exec(ctx, `UPDATE office_visits SET
			status = CASE status WHEN 'waiting' THEN 'left' ELSE 'done' END,
			outcome = CASE WHEN outcome = '' THEN 'Closed automatically at the end of the day.' ELSE outcome END,
			finished_at = COALESCE(finished_at, (day + 1)::timestamp AT TIME ZONE 'Asia/Kathmandu')
		WHERE day < `+nepalToday+` AND status IN ('waiting', 'with_staff')`)
	if err != nil {
		return 0, err
	}
	return tag.RowsAffected(), nil
}
