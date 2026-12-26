package store

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

// Pre-departure: getting students with a visa ready to fly.
// See docs/plans/pre-departure.md.

var (
	DepartureSections = []string{"documents", "travel", "money", "health", "packing", "arrival"}
	GuideSections     = []string{"weather", "transport", "emergency", "healthcare", "work", "money_sim"}
	AirportPickups    = []string{"", "university", "arranged", "self", "not_needed"}
	// Stages from which a student is getting ready to fly (a departure exists).
	PostVisaStages = []string{"visa_granted", "ready_to_fly", "departed", "enrolled"}
)

// Departure is one student's journey for one application. Dates are "YYYY-MM-DD".
type Departure struct {
	ID               int64      `json:"id"`
	ApplicationID    int64      `json:"applicationId"`
	PersonKey        string     `json:"-"`
	Country          string     `json:"country"`
	City             string     `json:"city"`
	FlightDate       *string    `json:"flightDate"`
	FlightDetails    string     `json:"flightDetails"`
	ArrivalDate      *string    `json:"arrivalDate"`
	Accommodation    string     `json:"accommodation"`
	AirportPickup    string     `json:"airportPickup"`
	EnrolmentDate    *string    `json:"enrolmentDate"`
	EmergencyContact string     `json:"emergencyContact"`
	BriefingID       *int64     `json:"briefingId"`
	BriefingTitle    string     `json:"briefingTitle"`
	BriefingAt       *time.Time `json:"briefingAt"`
	BriefingPlace    string     `json:"briefingPlace"`
	BriefingAttended bool       `json:"briefingAttended"`
	OwnerID          *int64     `json:"ownerId"`
	OwnerName        string     `json:"ownerName"`
	Notes            string     `json:"notes"`
	CreatedAt        time.Time  `json:"createdAt"`
	UpdatedAt        time.Time  `json:"updatedAt"`
	// From the application
	Stage       string  `json:"stage"`
	ServiceName string  `json:"serviceName"`
	University  string  `json:"university"`
	Course      string  `json:"course"`
	Intake      *string `json:"intake"`
	EnquiryID   *int64  `json:"enquiryId"`
	// Readiness: required tasks done out of required tasks.
	RequiredTotal int        `json:"requiredTotal"`
	RequiredDone  int        `json:"requiredDone"`
	NextTask      string     `json:"nextTask"`
	NextDue       *string    `json:"nextDue"`
	Overdue       int        `json:"overdue"`
	Person        *PersonRef `json:"person,omitempty"`
}

// DepartureUpdate changes the fields that are non-nil. Empty date strings clear
// the date; OwnerID or BriefingID 0 clears them.
type DepartureUpdate struct {
	Country, City, FlightDetails, Accommodation, AirportPickup, EmergencyContact, Notes *string
	FlightDate, ArrivalDate, EnrolmentDate                                              *string
	OwnerID, BriefingID                                                                 *int64
	BriefingAttended                                                                    *bool
}

type DepartureFilter struct {
	Days     int    // flying within this many days (0 = any)
	OwnerID  int64  // -1 = nobody
	Country  string // compared with kansas_country
	Briefing string // "none", "attended", "not_attended", or a briefing id
	Low      bool   // under 70% ready with 14 days or less to go
	NoDate   bool   // no flight date yet
	Query    string
	Limit    int
	Offset   int
}

type DepartureTask struct {
	ID       int64  `json:"id"`
	Key      string `json:"key"`
	Country  string `json:"country"`
	Section  string `json:"section"`
	Label    string `json:"label"`
	Help     string `json:"help"`
	DueDays  *int   `json:"dueDays"`
	Required bool   `json:"required"`
	Active   bool   `json:"active"`
	Sort     int    `json:"sort"`
}

// TaskState is a task as it applies to one departure.
type TaskState struct {
	DepartureTask
	DueDate *string    `json:"dueDate"`
	Done    bool       `json:"done"`
	DoneAt  *time.Time `json:"doneAt"`
	DoneBy  string     `json:"doneBy"` // staff name; "" = the student
}

type GuideSection struct {
	Country       string     `json:"country"`
	Section       string     `json:"section"`
	Body          string     `json:"body"`
	Sources       string     `json:"sources"`
	CheckedOn     *string    `json:"checkedOn"`
	UpdatedByName string     `json:"updatedByName"`
	UpdatedAt     *time.Time `json:"updatedAt"`
}

type GuideCountry struct {
	Country       string  `json:"country"`
	Sections      int     `json:"sections"`
	OldestChecked *string `json:"oldestChecked"`
}

type Briefing struct {
	ID        int64     `json:"id"`
	Title     string    `json:"title"`
	StartsAt  time.Time `json:"startsAt"`
	Place     string    `json:"place"`
	Notes     string    `json:"notes"`
	Invited   int       `json:"invited"`
	Attended  int       `json:"attended"`
	CreatedAt time.Time `json:"createdAt"`
}

// ---------- Departures ----------

// readiness works out, per departure, the required tasks and how many are done,
// the next open task and how many required tasks are overdue.
const departureCols = `d.id, d.application_id, d.person_key, d.country, d.city, to_char(d.flight_date, 'YYYY-MM-DD'), d.flight_details,
	to_char(d.arrival_date, 'YYYY-MM-DD'), d.accommodation, d.airport_pickup, to_char(d.enrolment_date, 'YYYY-MM-DD'), d.emergency_contact,
	d.briefing_id, COALESCE(b.title, ''), b.starts_at, COALESCE(b.place, ''), d.briefing_attended, d.owner_id, COALESCE(u.name, ''),
	d.notes, d.created_at, d.updated_at,
	a.stage, s.name, a.university, a.course, to_char(a.intake, 'YYYY-MM'), a.enquiry_id,
	rd.total, rd.done, COALESCE(rd.next_label, ''), to_char(rd.next_due, 'YYYY-MM-DD'), rd.overdue`

const departureFrom = ` FROM departures d
	JOIN applications a ON a.id = d.application_id
	JOIN services s ON s.id = a.service_id
	LEFT JOIN departure_briefings b ON b.id = d.briefing_id
	LEFT JOIN admin_users u ON u.id = d.owner_id
	LEFT JOIN LATERAL (
		SELECT count(*) FILTER (WHERE t.required)::int AS total,
			count(*) FILTER (WHERE t.required AND pr.task_key IS NOT NULL)::int AS done,
			count(*) FILTER (WHERE t.required AND pr.task_key IS NULL AND t.due_days IS NOT NULL AND d.flight_date IS NOT NULL
				AND d.flight_date + t.due_days < ` + nepalToday + `)::int AS overdue,
			(array_agg(t.label ORDER BY t.due_days NULLS LAST, t.sort) FILTER (WHERE pr.task_key IS NULL))[1] AS next_label,
			(array_agg(d.flight_date + t.due_days ORDER BY t.due_days NULLS LAST, t.sort) FILTER (WHERE pr.task_key IS NULL))[1] AS next_due
		FROM departure_tasks t
		LEFT JOIN departure_progress pr ON pr.departure_id = d.id AND pr.task_key = t.key
		WHERE t.active AND (t.country = '' OR kansas_country(t.country) = kansas_country(d.country))
	) rd ON true `

func scanDeparture(row pgx.Row, withPerson bool) (Departure, error) {
	var d Departure
	dest := []any{&d.ID, &d.ApplicationID, &d.PersonKey, &d.Country, &d.City, &d.FlightDate, &d.FlightDetails,
		&d.ArrivalDate, &d.Accommodation, &d.AirportPickup, &d.EnrolmentDate, &d.EmergencyContact,
		&d.BriefingID, &d.BriefingTitle, &d.BriefingAt, &d.BriefingPlace, &d.BriefingAttended, &d.OwnerID, &d.OwnerName,
		&d.Notes, &d.CreatedAt, &d.UpdatedAt,
		&d.Stage, &d.ServiceName, &d.University, &d.Course, &d.Intake, &d.EnquiryID,
		&d.RequiredTotal, &d.RequiredDone, &d.NextTask, &d.NextDue, &d.Overdue}
	var pid *int64
	var pname, pphone, pemail *string
	if withPerson {
		dest = append(dest, &pid, &pname, &pphone, &pemail)
	}
	err := row.Scan(dest...)
	if errors.Is(err, pgx.ErrNoRows) {
		return d, ErrNotFound
	}
	if pid != nil {
		d.Person = &PersonRef{EnquiryID: *pid, Name: deref(pname), Phone: deref(pphone), Email: deref(pemail)}
	}
	return d, err
}

const departurePerson = ` LEFT JOIN LATERAL (SELECT e.id, e.name, e.phone, e.email FROM enquiries e WHERE e.person_key = d.person_key
	ORDER BY e.created_at DESC, e.id DESC LIMIT 1) pe ON true `

func (p *Postgres) GetDeparture(ctx context.Context, id int64) (Departure, error) {
	return scanDeparture(p.pool.QueryRow(ctx, `SELECT `+departureCols+`, pe.id, pe.name, pe.phone, pe.email`+departureFrom+departurePerson+
		`WHERE d.id = $1`, id), true)
}

// EnsureDeparture opens the departure for an application if it has none, and returns it.
func (p *Postgres) EnsureDeparture(ctx context.Context, applicationID int64) (Departure, error) {
	var id int64
	err := p.pool.QueryRow(ctx, `WITH ins AS (
			INSERT INTO departures (application_id, person_key, country)
			SELECT id, person_key, country FROM applications WHERE id = $1
			ON CONFLICT (application_id) DO NOTHING RETURNING id)
		SELECT id FROM ins UNION ALL SELECT id FROM departures WHERE application_id = $1`, applicationID).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return Departure{}, ErrNotFound
	}
	if err != nil {
		return Departure{}, err
	}
	return p.GetDeparture(ctx, id)
}

func (p *Postgres) DepartureIDForApplication(ctx context.Context, applicationID int64) (int64, error) {
	var id int64
	err := p.pool.QueryRow(ctx, `SELECT id FROM departures WHERE application_id = $1`, applicationID).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, ErrNotFound
	}
	return id, err
}

func (p *Postgres) DeparturesByPerson(ctx context.Context, key string) ([]Departure, error) {
	rows, err := p.pool.Query(ctx, `SELECT `+departureCols+departureFrom+`WHERE d.person_key = $1
		AND a.stage NOT IN ('withdrawn', 'visa_refused') ORDER BY d.flight_date NULLS LAST, d.id`, key)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Departure{}
	for rows.Next() {
		d, err := scanDeparture(rows, false)
		if err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	return out, rows.Err()
}

func (p *Postgres) ListDepartures(ctx context.Context, f DepartureFilter) ([]Departure, int, error) {
	var w whereBuilder
	w.add("a.stage NOT IN ('withdrawn', 'visa_refused')")
	if f.Days > 0 {
		w.add("d.flight_date BETWEEN "+nepalToday+" - 14 AND "+nepalToday+" + ?::int", f.Days)
	}
	if f.NoDate {
		w.add("d.flight_date IS NULL")
	}
	switch {
	case f.OwnerID == -1:
		w.add("d.owner_id IS NULL")
	case f.OwnerID > 0:
		w.add("d.owner_id = ?", f.OwnerID)
	}
	if f.Country != "" {
		w.add("kansas_country(d.country) = kansas_country(?)", f.Country)
	}
	switch f.Briefing {
	case "":
	case "none":
		w.add("d.briefing_id IS NULL")
	case "not_attended":
		w.add("NOT d.briefing_attended")
	case "attended":
		w.add("d.briefing_attended")
	default:
		if id, err := strconv.ParseInt(f.Briefing, 10, 64); err == nil {
			w.add("d.briefing_id = ?", id)
		}
	}
	if f.Low {
		w.add("d.flight_date <= " + nepalToday + " + 14 AND rd.total > 0 AND rd.done * 10 < rd.total * 7")
	}
	if f.Query != "" {
		like := "%" + f.Query + "%"
		w.add("(pe.name ILIKE ? OR pe.phone ILIKE ? OR pe.email ILIKE ? OR a.university ILIKE ? OR d.city ILIKE ?)", like, like, like, like, like)
	}
	from := departureFrom + departurePerson
	var total int
	if err := p.pool.QueryRow(ctx, `SELECT count(*)`+from+w.sql(), w.args...).Scan(&total); err != nil {
		return nil, 0, err
	}
	limit := f.Limit
	if limit <= 0 {
		limit = 50
	}
	n := len(w.args)
	rows, err := p.pool.Query(ctx, `SELECT `+departureCols+`, pe.id, pe.name, pe.phone, pe.email`+from+w.sql()+
		` ORDER BY d.flight_date NULLS LAST, d.id LIMIT $`+strconv.Itoa(n+1)+` OFFSET $`+strconv.Itoa(n+2), append(w.args, limit, f.Offset)...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	out := []Departure{}
	for rows.Next() {
		d, err := scanDeparture(rows, true)
		if err != nil {
			return nil, 0, err
		}
		out = append(out, d)
	}
	return out, total, rows.Err()
}

func dateOrNil(s *string) any {
	if s == nil || *s == "" {
		return nil
	}
	return *s
}

// UpdateDeparture changes the given fields and logs the ones staff care about.
// by = 0 means the student made the change.
func (p *Postgres) UpdateDeparture(ctx context.Context, id int64, u DepartureUpdate, by int64) (Departure, error) {
	tx, err := p.pool.Begin(ctx)
	if err != nil {
		return Departure{}, err
	}
	defer tx.Rollback(ctx) //nolint:errcheck
	old, err := scanDeparture(tx.QueryRow(ctx, `SELECT `+departureCols+departureFrom+`WHERE d.id = $1 FOR UPDATE OF d`, id), false)
	if err != nil {
		return old, err
	}
	idOrKeep := func(v *int64) (string, any) {
		if v == nil {
			return "keep", nil
		}
		if *v <= 0 {
			return "set", nil
		}
		return "set", *v
	}
	ownerFlag, owner := idOrKeep(u.OwnerID)
	briefFlag, brief := idOrKeep(u.BriefingID)
	if _, err := tx.Exec(ctx, `UPDATE departures SET
			country = COALESCE($2, country), city = COALESCE($3, city), flight_details = COALESCE($4, flight_details),
			accommodation = COALESCE($5, accommodation), airport_pickup = COALESCE($6, airport_pickup),
			emergency_contact = COALESCE($7, emergency_contact), notes = COALESCE($8, notes),
			flight_date = CASE WHEN $9 THEN $10::date ELSE flight_date END,
			arrival_date = CASE WHEN $11 THEN $12::date ELSE arrival_date END,
			enrolment_date = CASE WHEN $13 THEN $14::date ELSE enrolment_date END,
			owner_id = CASE WHEN $15::text = 'keep' THEN owner_id ELSE $16::bigint END,
			briefing_id = CASE WHEN $17::text = 'keep' THEN briefing_id ELSE $18::bigint END,
			briefing_attended = COALESCE($19, briefing_attended),
			updated_at = now()
		WHERE id = $1`, id, u.Country, u.City, u.FlightDetails, u.Accommodation, u.AirportPickup, u.EmergencyContact, u.Notes,
		u.FlightDate != nil, dateOrNil(u.FlightDate), u.ArrivalDate != nil, dateOrNil(u.ArrivalDate),
		u.EnrolmentDate != nil, dateOrNil(u.EnrolmentDate), ownerFlag, owner, briefFlag, brief, u.BriefingAttended); err != nil {
		return old, err
	}
	now, err := scanDeparture(tx.QueryRow(ctx, `SELECT `+departureCols+departureFrom+`WHERE d.id = $1`, id), false)
	if err != nil {
		return old, err
	}
	yes := func(b bool) string {
		if b {
			return "yes"
		}
		return "no"
	}
	if err := logEvents(ctx, tx, "departure_events", "departure_id", id, by, [][3]string{
		{"flight date", deref(old.FlightDate), deref(now.FlightDate)},
		{"flight", old.FlightDetails, now.FlightDetails},
		{"arrival date", deref(old.ArrivalDate), deref(now.ArrivalDate)},
		{"accommodation", old.Accommodation, now.Accommodation},
		{"airport pickup", old.AirportPickup, now.AirportPickup},
		{"owner", old.OwnerName, now.OwnerName},
		{"briefing", old.BriefingTitle, now.BriefingTitle},
		{"briefing attended", yes(old.BriefingAttended), yes(now.BriefingAttended)},
		{"country", old.Country, now.Country},
	}); err != nil {
		return old, err
	}
	if err := tx.Commit(ctx); err != nil {
		return old, err
	}
	return p.GetDeparture(ctx, id)
}

func (p *Postgres) DepartureEvents(ctx context.Context, id int64) ([]Event, error) {
	return p.events(ctx, "departure_events", "departure_id", id)
}

// DepartureTaskStates lists the tasks that apply to a departure, with due dates and ticks.
func (p *Postgres) DepartureTaskStates(ctx context.Context, id int64) ([]TaskState, error) {
	rows, err := p.pool.Query(ctx, `SELECT t.id, t.key, t.country, t.section, t.label, t.help, t.due_days, t.required, t.active, t.sort,
			to_char(d.flight_date + t.due_days, 'YYYY-MM-DD'), pr.task_key IS NOT NULL, pr.done_at, COALESCE(u.name, '')
		FROM departures d
		JOIN departure_tasks t ON t.active AND (t.country = '' OR kansas_country(t.country) = kansas_country(d.country))
		LEFT JOIN departure_progress pr ON pr.departure_id = d.id AND pr.task_key = t.key
		LEFT JOIN admin_users u ON u.id = pr.by_staff
		WHERE d.id = $1
		ORDER BY array_position($2::text[], t.section), t.due_days NULLS LAST, t.sort, t.id`, id, DepartureSections)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []TaskState{}
	for rows.Next() {
		var t TaskState
		if err := rows.Scan(&t.ID, &t.Key, &t.Country, &t.Section, &t.Label, &t.Help, &t.DueDays, &t.Required, &t.Active, &t.Sort,
			&t.DueDate, &t.Done, &t.DoneAt, &t.DoneBy); err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

// SetDepartureTask ticks or unticks a task. by = 0 means the student.
// ErrNotFound if the task does not apply to this departure.
func (p *Postgres) SetDepartureTask(ctx context.Context, id int64, key string, done bool, by int64) error {
	tx, err := p.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx) //nolint:errcheck
	var label string
	err = tx.QueryRow(ctx, `SELECT t.label FROM departures d JOIN departure_tasks t ON t.key = $2 AND t.active
		AND (t.country = '' OR kansas_country(t.country) = kansas_country(d.country)) WHERE d.id = $1`, id, key).Scan(&label)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return err
	}
	var changed int64
	if done {
		tag, err := tx.Exec(ctx, `INSERT INTO departure_progress (departure_id, task_key, by_staff) VALUES ($1, $2, NULLIF($3, 0))
			ON CONFLICT DO NOTHING`, id, key, by)
		if err != nil {
			return err
		}
		changed = tag.RowsAffected()
	} else {
		tag, err := tx.Exec(ctx, `DELETE FROM departure_progress WHERE departure_id = $1 AND task_key = $2`, id, key)
		if err != nil {
			return err
		}
		changed = tag.RowsAffected()
	}
	if changed > 0 {
		was, now := "done", "not done"
		if done {
			was, now = now, was
		}
		if err := logEvents(ctx, tx, "departure_events", "departure_id", id, by, [][3]string{{"task: " + label, was, now}}); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE departures SET updated_at = now() WHERE id = $1`, id); err != nil {
			return err
		}
	}
	return tx.Commit(ctx)
}

// ---------- Task lists ----------

func (p *Postgres) ListDepartureTasks(ctx context.Context) ([]DepartureTask, error) {
	rows, err := p.pool.Query(ctx, `SELECT id, key, country, section, label, help, due_days, required, active, sort FROM departure_tasks
		ORDER BY country <> '', kansas_country(country), array_position($1::text[], section), due_days NULLS LAST, sort, id`, DepartureSections)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[DepartureTask])
}

// SaveDepartureTask adds a task or edits one. A task's key never changes once saved.
func (p *Postgres) SaveDepartureTask(ctx context.Context, t *DepartureTask) error {
	if t.ID == 0 {
		err := p.pool.QueryRow(ctx, `INSERT INTO departure_tasks (key, country, section, label, help, due_days, required, active, sort)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9) RETURNING id`,
			t.Key, t.Country, t.Section, t.Label, t.Help, t.DueDays, t.Required, t.Active, t.Sort).Scan(&t.ID)
		return uniqueErr(err)
	}
	err := p.pool.QueryRow(ctx, `UPDATE departure_tasks SET country = $2, section = $3, label = $4, help = $5, due_days = $6,
		required = $7, active = $8, sort = $9 WHERE id = $1 RETURNING key`,
		t.ID, t.Country, t.Section, t.Label, t.Help, t.DueDays, t.Required, t.Active, t.Sort).Scan(&t.Key)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	}
	return err
}

// ---------- Country guides ----------

func (p *Postgres) CountryGuide(ctx context.Context, country string) ([]GuideSection, error) {
	rows, err := p.pool.Query(ctx, `SELECT g.country, g.section, g.body, g.sources, to_char(g.checked_on, 'YYYY-MM-DD'), COALESCE(u.name, ''), g.updated_at
		FROM country_guides g LEFT JOIN admin_users u ON u.id = g.updated_by
		WHERE g.country = kansas_country($1) ORDER BY array_position($2::text[], g.section)`, country, GuideSections)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[GuideSection])
}

func (p *Postgres) SaveGuideSection(ctx context.Context, g GuideSection, by int64) error {
	_, err := p.pool.Exec(ctx, `INSERT INTO country_guides (country, section, body, sources, checked_on, updated_by)
		VALUES (kansas_country($1), $2, $3, $4, $5::date, NULLIF($6, 0))
		ON CONFLICT (country, section) DO UPDATE SET body = EXCLUDED.body, sources = EXCLUDED.sources, checked_on = EXCLUDED.checked_on,
			updated_by = EXCLUDED.updated_by, updated_at = now()`, g.Country, g.Section, g.Body, g.Sources, dateOrNil(g.CheckedOn), by)
	return err
}

// GuideCountries lists the countries that have a guide or a departure, with how complete each guide is.
func (p *Postgres) GuideCountries(ctx context.Context) ([]GuideCountry, error) {
	rows, err := p.pool.Query(ctx, `
		WITH c AS (SELECT DISTINCT kansas_country(country) AS country FROM departures WHERE country <> ''
			UNION SELECT country FROM country_guides)
		SELECT c.country, count(g.section) FILTER (WHERE g.body <> '')::int, to_char(min(g.checked_on), 'YYYY-MM-DD')
		FROM c LEFT JOIN country_guides g ON g.country = c.country GROUP BY c.country ORDER BY c.country`)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[GuideCountry])
}

// ---------- Briefings ----------

const briefingCols = `b.id, b.title, b.starts_at, b.place, b.notes,
	(SELECT count(*) FROM departures d WHERE d.briefing_id = b.id)::int,
	(SELECT count(*) FROM departures d WHERE d.briefing_id = b.id AND d.briefing_attended)::int, b.created_at`

func (p *Postgres) ListBriefings(ctx context.Context) ([]Briefing, error) {
	rows, err := p.pool.Query(ctx, `SELECT `+briefingCols+` FROM departure_briefings b
		ORDER BY (b.starts_at < now() - interval '1 day'), CASE WHEN b.starts_at >= now() - interval '1 day' THEN b.starts_at END,
			b.starts_at DESC LIMIT 100`)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[Briefing])
}

func (p *Postgres) GetBriefing(ctx context.Context, id int64) (Briefing, error) {
	rows, err := p.pool.Query(ctx, `SELECT `+briefingCols+` FROM departure_briefings b WHERE b.id = $1`, id)
	if err != nil {
		return Briefing{}, err
	}
	b, err := pgx.CollectExactlyOneRow(rows, pgx.RowToStructByPos[Briefing])
	if errors.Is(err, pgx.ErrNoRows) {
		return b, ErrNotFound
	}
	return b, err
}

func (p *Postgres) SaveBriefing(ctx context.Context, b *Briefing, by int64) error {
	if b.ID == 0 {
		return p.pool.QueryRow(ctx, `INSERT INTO departure_briefings (title, starts_at, place, notes, created_by)
			VALUES ($1, $2, $3, $4, NULLIF($5, 0)) RETURNING id`, b.Title, b.StartsAt, b.Place, b.Notes, by).Scan(&b.ID)
	}
	tag, err := p.pool.Exec(ctx, `UPDATE departure_briefings SET title = $2, starts_at = $3, place = $4, notes = $5, updated_at = now()
		WHERE id = $1`, b.ID, b.Title, b.StartsAt, b.Place, b.Notes)
	if err == nil && tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return err
}

func (p *Postgres) DeleteBriefing(ctx context.Context, id int64) error {
	tag, err := p.pool.Exec(ctx, `DELETE FROM departure_briefings WHERE id = $1`, id)
	if err == nil && tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return err
}

// InviteToBriefing puts departures on a briefing's list (moving them from any other).
func (p *Postgres) InviteToBriefing(ctx context.Context, briefingID int64, departureIDs []int64, by int64) (int64, error) {
	tx, err := p.pool.Begin(ctx)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback(ctx) //nolint:errcheck
	var title string
	if err := tx.QueryRow(ctx, `SELECT title FROM departure_briefings WHERE id = $1`, briefingID).Scan(&title); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return 0, ErrNotFound
		}
		return 0, err
	}
	rows, err := tx.Query(ctx, `UPDATE departures x SET briefing_id = $1, briefing_attended = false, updated_at = now()
		FROM departures o LEFT JOIN departure_briefings ob ON ob.id = o.briefing_id
		WHERE x.id = o.id AND x.id = ANY($2) AND x.briefing_id IS DISTINCT FROM $1 RETURNING x.id, COALESCE(ob.title, '')`, briefingID, departureIDs)
	if err != nil {
		return 0, err
	}
	type moved struct {
		ID  int64
		Old string
	}
	list, err := pgx.CollectRows(rows, pgx.RowToStructByPos[moved])
	if err != nil {
		return 0, err
	}
	for _, m := range list {
		if err := logEvents(ctx, tx, "departure_events", "departure_id", m.ID, by, [][3]string{{"briefing", m.Old, title}}); err != nil {
			return 0, err
		}
	}
	return int64(len(list)), tx.Commit(ctx)
}

// normaliseCountry mirrors kansas_country in SQL, for display and validation.
func NormaliseCountry(c string) string {
	c = strings.ToLower(strings.TrimSpace(c))
	switch c {
	case "uk", "gb", "great britain", "england", "scotland", "wales":
		return "united kingdom"
	case "us", "united states", "united states of america", "america":
		return "usa"
	case "au":
		return "australia"
	case "ca":
		return "canada"
	case "nz":
		return "new zealand"
	}
	return c
}
