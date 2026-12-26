package store

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// ---------- Types ----------

// Service is something Kansas offers, e.g. "Student Visa" or "IELTS / PTE Classes".
type Service struct {
	ID          int64  `json:"id"`
	Name        string `json:"name"`
	Category    string `json:"category"`
	Description string `json:"description"`
	Public      bool   `json:"public"`
	Active      bool   `json:"active"`
	Sort        int    `json:"sort"`
	FeeNPR      *int64 `json:"feeNpr"` // Kansas's own price; nil = not priced yet
}

var (
	InterestStatuses  = []string{"interested", "discussed", "quoted", "converted", "on_hold", "dropped"}
	OpenInterest      = []string{"interested", "discussed", "quoted", "on_hold"}
	Priorities        = []string{"low", "normal", "high"}
	ApplicationStages = []string{"documents", "applied", "offer", "deposit", "cas_coe", "visa_lodged", "visa_granted", "ready_to_fly", "departed",
		"visa_refused", "enrolled", "withdrawn"}
	ServiceCategories = []string{"visa", "admission", "test-prep", "documentation", "other"}
)

// Interest is one thing a lead wants. Intake is "YYYY-MM", NextFollowUp "YYYY-MM-DD".
type Interest struct {
	ID            int64     `json:"id"`
	PersonKey     string    `json:"-"`
	EnquiryID     *int64    `json:"enquiryId"`
	ServiceID     int64     `json:"serviceId"`
	ServiceName   string    `json:"serviceName"`
	Country       string    `json:"country"`
	StudyLevel    string    `json:"studyLevel"`
	Course        string    `json:"course"`
	University    string    `json:"university"`
	Intake        *string   `json:"intake"`
	BudgetNPR     *int64    `json:"budgetNpr"`
	Priority      string    `json:"priority"`
	Status        string    `json:"status"`
	DropReason    string    `json:"dropReason"`
	OwnerID       *int64    `json:"ownerId"`
	OwnerName     string    `json:"ownerName"`
	NextFollowUp  *string   `json:"nextFollowUp"`
	Notes         string    `json:"notes"`
	AutoCreated   bool      `json:"autoCreated"`
	ApplicationID *int64    `json:"applicationId"`
	CreatedAt     time.Time `json:"createdAt"`
	UpdatedAt     time.Time `json:"updatedAt"`
	// The person, from their latest enquiry (lists only).
	Person *PersonRef `json:"person,omitempty"`
}

// PersonRef names the person behind an interest or application, from their latest enquiry.
type PersonRef struct {
	EnquiryID int64  `json:"enquiryId"`
	Name      string `json:"name"`
	Phone     string `json:"phone"`
	Email     string `json:"email"`
}

// InterestUpdate changes the fields that are non-nil. Empty strings clear
// Intake, NextFollowUp and OwnerID ("0"); BudgetNPR < 0 clears the budget.
type InterestUpdate struct {
	ServiceID    *int64
	Country      *string
	StudyLevel   *string
	Course       *string
	University   *string
	Intake       *string
	BudgetNPR    *int64
	Priority     *string
	Status       *string
	DropReason   *string
	OwnerID      *int64
	NextFollowUp *string
	Notes        *string
	Confirm      bool // staff checked an auto-created draft
}

type InterestFilter struct {
	Query     string
	Status    string // one status, or "open"
	ServiceID int64
	Country   string
	Intake    string // "YYYY-MM"
	OwnerID   int64  // -1: nobody
	Due       string // "today": due today or earlier; "week": within 7 days
	Drafts    bool
	Limit     int
	Offset    int
}

// Event is one logged change of an interest or application.
type Event struct {
	At    time.Time `json:"at"`
	By    string    `json:"by"`
	Field string    `json:"field"`
	Old   string    `json:"old"`
	New   string    `json:"new"`
}

// Application is an interest that became real work, moving through stages.
type Application struct {
	ID          int64      `json:"id"`
	InterestID  *int64     `json:"interestId"`
	PersonKey   string     `json:"-"`
	EnquiryID   *int64     `json:"enquiryId"`
	ServiceID   int64      `json:"serviceId"`
	ServiceName string     `json:"serviceName"`
	Country     string     `json:"country"`
	University  string     `json:"university"`
	Course      string     `json:"course"`
	Intake      *string    `json:"intake"`
	Stage       string     `json:"stage"`
	OwnerID     *int64     `json:"ownerId"`
	OwnerName   string     `json:"ownerName"`
	Notes       string     `json:"notes"`
	CreatedAt   time.Time  `json:"createdAt"`
	UpdatedAt   time.Time  `json:"updatedAt"`
	Person      *PersonRef `json:"person,omitempty"`
}

type ApplicationUpdate struct {
	Stage      *string
	OwnerID    *int64
	University *string
	Course     *string
	Intake     *string
	Notes      *string
	// Moving forward past stages whose required documents are not approved needs Override
	// and a reason; otherwise UpdateApplication returns *DocumentsMissingError.
	Override       bool
	OverrideReason string
}

type ApplicationFilter struct {
	Query   string
	Stage   string // one stage, or "open" (not granted/refused/enrolled/withdrawn)
	OwnerID int64
	Country string
	Docs    string // "waiting": required documents of the current stage not done; "review": uploads waiting for staff
	Limit   int
	Offset  int
}

// InterestStats feeds the "plan ahead" report.
type InterestStats struct {
	ByIntake      []LabelCount   `json:"byIntake"` // next 12 months, "YYYY-MM"
	ByCountry     []LabelCount   `json:"byCountry"`
	ByStatus      []LabelCount   `json:"byStatus"`
	DropReasons   []LabelCount   `json:"dropReasons"`
	ByService     []ServiceStats `json:"byService"`
	ByStage       []LabelCount   `json:"byStage"`
	Drafts        int            `json:"drafts"`
	DueToday      int            `json:"dueToday"`
	Overdue       int            `json:"overdue"`
	MyDueToday    int            `json:"myDueToday"`
	MyOverdue     int            `json:"myOverdue"`
	OpenInterests int            `json:"openInterests"`
}

type ServiceStats struct {
	Service   string `json:"service"`
	Total     int    `json:"total"`
	Converted int    `json:"converted"`
	Dropped   int    `json:"dropped"`
}

// ---------- Services ----------

func (p *Postgres) ListServices(ctx context.Context, onlyActive bool) ([]Service, error) {
	where := ""
	if onlyActive {
		where = "WHERE active"
	}
	rows, err := p.pool.Query(ctx, `SELECT id, name, category, description, public, active, sort, fee_npr FROM services `+where+` ORDER BY sort, name`)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[Service])
}

func (p *Postgres) SaveService(ctx context.Context, s *Service) error {
	var err error
	if s.ID == 0 {
		err = p.pool.QueryRow(ctx, `INSERT INTO services (name, category, description, public, active, sort, fee_npr)
			VALUES ($1, $2, $3, $4, $5, $6, $7) RETURNING id`, s.Name, s.Category, s.Description, s.Public, s.Active, s.Sort, s.FeeNPR).Scan(&s.ID)
	} else {
		var tag pgconn.CommandTag
		tag, err = p.pool.Exec(ctx, `UPDATE services SET name = $2, category = $3, description = $4, public = $5, active = $6, sort = $7,
			fee_npr = $8, updated_at = now() WHERE id = $1`, s.ID, s.Name, s.Category, s.Description, s.Public, s.Active, s.Sort, s.FeeNPR)
		if err == nil && tag.RowsAffected() == 0 {
			return ErrNotFound
		}
	}
	return uniqueErr(err)
}

func uniqueErr(err error) error {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" {
		return ErrConflict
	}
	return err
}

// ---------- Interests ----------

const interestCols = `i.id, i.person_key, i.enquiry_id, i.service_id, s.name, i.country, i.study_level, i.course, i.university,
	to_char(i.intake, 'YYYY-MM'), i.budget_npr, i.priority, i.status, i.drop_reason, i.owner_id, COALESCE(u.name, ''),
	to_char(i.next_follow_up, 'YYYY-MM-DD'), i.notes, i.auto_created, (SELECT a.id FROM applications a WHERE a.interest_id = i.id),
	i.created_at, i.updated_at`

const interestFrom = ` FROM lead_interests i JOIN services s ON s.id = i.service_id LEFT JOIN admin_users u ON u.id = i.owner_id `

// personJoin adds the latest enquiry of the person, for lists.
const personJoin = ` LEFT JOIN LATERAL (SELECT e.id, e.name, e.phone, e.email FROM enquiries e WHERE e.person_key = %s.person_key
	ORDER BY e.created_at DESC, e.id DESC LIMIT 1) pe ON true `

func scanInterest(row pgx.Row, withPerson bool) (Interest, error) {
	var i Interest
	dest := []any{&i.ID, &i.PersonKey, &i.EnquiryID, &i.ServiceID, &i.ServiceName, &i.Country, &i.StudyLevel, &i.Course, &i.University,
		&i.Intake, &i.BudgetNPR, &i.Priority, &i.Status, &i.DropReason, &i.OwnerID, &i.OwnerName,
		&i.NextFollowUp, &i.Notes, &i.AutoCreated, &i.ApplicationID, &i.CreatedAt, &i.UpdatedAt}
	var pid *int64
	var pname, pphone, pemail *string
	if withPerson {
		dest = append(dest, &pid, &pname, &pphone, &pemail)
	}
	err := row.Scan(dest...)
	if errors.Is(err, pgx.ErrNoRows) {
		return i, ErrNotFound
	}
	if pid != nil {
		i.Person = &PersonRef{EnquiryID: *pid, Name: deref(pname), Phone: deref(pphone), Email: deref(pemail)}
	}
	return i, err
}

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

// monthDate turns "YYYY-MM" into a date (first of the month); "" is NULL.
func monthDate(s *string) any {
	if s == nil || *s == "" {
		return nil
	}
	return *s + "-01"
}

func dayDate(s *string) any {
	if s == nil || *s == "" {
		return nil
	}
	return *s
}

func (p *Postgres) GetInterest(ctx context.Context, id int64) (Interest, error) {
	return scanInterest(p.pool.QueryRow(ctx, `SELECT `+interestCols+interestFrom+`WHERE i.id = $1`, id), false)
}

func (p *Postgres) InterestsByPerson(ctx context.Context, key string) ([]Interest, error) {
	rows, err := p.pool.Query(ctx, `SELECT `+interestCols+interestFrom+`WHERE i.person_key = $1
		ORDER BY (i.status IN ('converted', 'dropped')), i.created_at DESC, i.id DESC`, key)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []Interest{}
	for rows.Next() {
		i, err := scanInterest(rows, false)
		if err != nil {
			return nil, err
		}
		items = append(items, i)
	}
	return items, rows.Err()
}

// CreateInterest adds an interest. With i.AutoCreated set it is a draft from a
// form, and nothing is added (created=false) when the person already has an
// open interest in the same service and country.
func (p *Postgres) CreateInterest(ctx context.Context, i *Interest, by int64) (bool, error) {
	var id int64
	err := p.pool.QueryRow(ctx, `
		INSERT INTO lead_interests (person_key, enquiry_id, service_id, country, study_level, course, university, intake,
			budget_npr, priority, status, owner_id, next_follow_up, notes, auto_created, created_by)
		SELECT $1, $2, $3, $4, $5, $6, $7, $8::date, $9, $10, 'interested', $11, $12::date, $13, $14, NULLIF($15, 0)
		WHERE NOT $14 OR NOT EXISTS (
			SELECT 1 FROM lead_interests x WHERE x.person_key = $1 AND x.service_id = $3 AND lower(x.country) = lower($4)
			AND x.status IN ('interested', 'discussed', 'quoted', 'on_hold'))
		RETURNING id`,
		i.PersonKey, i.EnquiryID, i.ServiceID, i.Country, i.StudyLevel, i.Course, i.University, monthDate(i.Intake),
		i.BudgetNPR, i.Priority, i.OwnerID, dayDate(i.NextFollowUp), i.Notes, i.AutoCreated, by).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		// Already wanted: a draft nobody has checked yet takes the new details
		// where it has none. Values staff have confirmed are never touched.
		_, err = p.pool.Exec(ctx, `
			UPDATE lead_interests SET
				study_level = CASE WHEN study_level = '' THEN $4 ELSE study_level END,
				course = CASE WHEN course = '' THEN $5 ELSE course END,
				university = CASE WHEN university = '' THEN $6 ELSE university END,
				intake = COALESCE(intake, $7::date),
				enquiry_id = COALESCE(enquiry_id, $8),
				updated_at = now()
			WHERE person_key = $1 AND service_id = $2 AND lower(country) = lower($3) AND auto_created
			  AND status IN ('interested', 'discussed', 'quoted', 'on_hold')`,
			i.PersonKey, i.ServiceID, i.Country, i.StudyLevel, i.Course, i.University, monthDate(i.Intake), i.EnquiryID)
		return false, err
	}
	if err != nil {
		return false, err
	}
	saved, err := p.GetInterest(ctx, id)
	if err == nil {
		*i = saved
	}
	return true, err
}

func (p *Postgres) UpdateInterest(ctx context.Context, id int64, u InterestUpdate, by int64) (Interest, error) {
	tx, err := p.pool.Begin(ctx)
	if err != nil {
		return Interest{}, err
	}
	defer tx.Rollback(ctx) //nolint:errcheck
	old, err := scanInterest(tx.QueryRow(ctx, `SELECT `+interestCols+interestFrom+`WHERE i.id = $1 FOR UPDATE OF i`, id), false)
	if err != nil {
		return old, err
	}
	var owner any = "keep"
	if u.OwnerID != nil {
		owner = nil
		if *u.OwnerID > 0 {
			owner = *u.OwnerID
		}
	}
	var budget any = "keep"
	if u.BudgetNPR != nil {
		budget = nil
		if *u.BudgetNPR >= 0 {
			budget = *u.BudgetNPR
		}
	}
	_, err = tx.Exec(ctx, `
		UPDATE lead_interests SET
			service_id = COALESCE($2, service_id),
			country = COALESCE($3, country),
			study_level = COALESCE($4, study_level),
			course = COALESCE($5, course),
			university = COALESCE($6, university),
			intake = CASE WHEN $7 THEN $8::date ELSE intake END,
			budget_npr = CASE WHEN $9::text = 'keep' THEN budget_npr ELSE $10::bigint END,
			priority = COALESCE($11, priority),
			status = COALESCE($12, status),
			drop_reason = CASE WHEN COALESCE($12, status) = 'dropped' THEN COALESCE($13, drop_reason) ELSE '' END,
			owner_id = CASE WHEN $14::text = 'keep' THEN owner_id ELSE $15::bigint END,
			next_follow_up = CASE WHEN $16 THEN $17::date ELSE next_follow_up END,
			notes = COALESCE($18, notes),
			auto_created = auto_created AND NOT $19,
			updated_at = now()
		WHERE id = $1`,
		id, u.ServiceID, u.Country, u.StudyLevel, u.Course, u.University,
		u.Intake != nil, monthDate(u.Intake),
		keepFlag(budget), numOrNil(budget), u.Priority, u.Status, u.DropReason,
		keepFlag(owner), numOrNil(owner),
		u.NextFollowUp != nil, dayDate(u.NextFollowUp), u.Notes, u.Confirm || u.Status != nil)
	if err != nil {
		return old, err
	}
	now, err := scanInterest(tx.QueryRow(ctx, `SELECT `+interestCols+interestFrom+`WHERE i.id = $1`, id), false)
	if err != nil {
		return old, err
	}
	changes := [][3]string{
		{"status", old.Status, now.Status},
		{"owner", old.OwnerName, now.OwnerName},
		{"follow-up", deref(old.NextFollowUp), deref(now.NextFollowUp)},
		{"priority", old.Priority, now.Priority},
		{"service", old.ServiceName, now.ServiceName},
		{"intake", deref(old.Intake), deref(now.Intake)},
	}
	if err := logEvents(ctx, tx, "lead_interest_events", "interest_id", id, by, changes); err != nil {
		return old, err
	}
	return now, tx.Commit(ctx)
}

func keepFlag(v any) string {
	if v == "keep" {
		return "keep"
	}
	return "set"
}

func numOrNil(v any) any {
	if n, ok := v.(int64); ok {
		return n
	}
	return nil
}

func logEvents(ctx context.Context, tx pgx.Tx, table, col string, id, by int64, changes [][3]string) error {
	for _, c := range changes {
		if c[1] == c[2] {
			continue
		}
		if _, err := tx.Exec(ctx, fmt.Sprintf(`INSERT INTO %s (%s, by_user, field, old_value, new_value) VALUES ($1, NULLIF($2, 0), $3, $4, $5)`, table, col),
			id, by, c[0], c[1], c[2]); err != nil {
			return err
		}
	}
	return nil
}

func (p *Postgres) events(ctx context.Context, table, col string, id int64) ([]Event, error) {
	rows, err := p.pool.Query(ctx, fmt.Sprintf(`SELECT ev.at, COALESCE(u.name, ''), ev.field, ev.old_value, ev.new_value
		FROM %s ev LEFT JOIN admin_users u ON u.id = ev.by_user WHERE ev.%s = $1 ORDER BY ev.at DESC, ev.id DESC LIMIT 100`, table, col), id)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[Event])
}

func (p *Postgres) InterestEvents(ctx context.Context, id int64) ([]Event, error) {
	return p.events(ctx, "lead_interest_events", "interest_id", id)
}

func (p *Postgres) DeleteInterest(ctx context.Context, id int64) error {
	tag, err := p.pool.Exec(ctx, `DELETE FROM lead_interests WHERE id = $1 AND status <> 'converted'`, id)
	if err == nil && tag.RowsAffected() == 0 {
		if _, err := p.GetInterest(ctx, id); err != nil {
			return err
		}
		return ErrConflict
	}
	return err
}

// whereBuilder collects SQL conditions with numbered arguments.
type whereBuilder struct {
	conds []string
	args  []any
}

func (w *whereBuilder) add(cond string, v ...any) {
	for _, x := range v {
		w.args = append(w.args, x)
		cond = strings.Replace(cond, "?", "$"+strconv.Itoa(len(w.args)), 1)
	}
	w.conds = append(w.conds, cond)
}

func (w *whereBuilder) sql() string {
	if len(w.conds) == 0 {
		return ""
	}
	return "WHERE " + strings.Join(w.conds, " AND ")
}

func (p *Postgres) ListInterests(ctx context.Context, f InterestFilter) ([]Interest, int, error) {
	var w whereBuilder
	switch {
	case f.Status == "open":
		w.add(`i.status IN ('interested', 'discussed', 'quoted', 'on_hold')`)
	case f.Status != "":
		w.add(`i.status = ?`, f.Status)
	}
	if f.ServiceID != 0 {
		w.add(`i.service_id = ?`, f.ServiceID)
	}
	if f.Country != "" {
		w.add(`lower(i.country) = lower(?)`, f.Country)
	}
	if f.Intake != "" {
		w.add(`i.intake = ?::date`, f.Intake+"-01")
	}
	switch {
	case f.OwnerID == -1:
		w.add(`i.owner_id IS NULL`)
	case f.OwnerID > 0:
		w.add(`i.owner_id = ?`, f.OwnerID)
	}
	switch f.Due {
	case "today":
		w.add(`i.next_follow_up <= (now() AT TIME ZONE 'Asia/Kathmandu')::date AND i.status IN ('interested', 'discussed', 'quoted', 'on_hold')`)
	case "week":
		w.add(`i.next_follow_up <= (now() AT TIME ZONE 'Asia/Kathmandu')::date + 7 AND i.status IN ('interested', 'discussed', 'quoted', 'on_hold')`)
	}
	if f.Drafts {
		w.add(`i.auto_created`)
	}
	if f.Query != "" {
		w.add(`(pe.name ILIKE ? OR pe.phone ILIKE ? OR pe.email ILIKE ? OR i.course ILIKE ? OR i.university ILIKE ?)`,
			likePattern(f.Query), likePattern(f.Query), likePattern(f.Query), likePattern(f.Query), likePattern(f.Query))
	}
	from := interestFrom + fmt.Sprintf(personJoin, "i")
	var total int
	if err := p.pool.QueryRow(ctx, `SELECT count(*)`+from+w.sql(), w.args...).Scan(&total); err != nil {
		return nil, 0, err
	}
	args := append(w.args, f.Limit, f.Offset)
	order := `ORDER BY i.next_follow_up NULLS LAST, i.updated_at DESC, i.id DESC`
	rows, err := p.pool.Query(ctx, fmt.Sprintf(`SELECT %s, pe.id, pe.name, pe.phone, pe.email %s %s %s LIMIT $%d OFFSET $%d`,
		interestCols, from, w.sql(), order, len(args)-1, len(args)), args...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	items := []Interest{}
	for rows.Next() {
		i, err := scanInterest(rows, true)
		if err != nil {
			return nil, 0, err
		}
		items = append(items, i)
	}
	return items, total, rows.Err()
}

// ---------- Applications ----------

const appCols = `a.id, a.interest_id, a.person_key, a.enquiry_id, a.service_id, s.name, a.country, a.university, a.course,
	to_char(a.intake, 'YYYY-MM'), a.stage, a.owner_id, COALESCE(u.name, ''), a.notes, a.created_at, a.updated_at`

const appFrom = ` FROM applications a JOIN services s ON s.id = a.service_id LEFT JOIN admin_users u ON u.id = a.owner_id `

func scanApplication(row pgx.Row, withPerson bool) (Application, error) {
	var a Application
	dest := []any{&a.ID, &a.InterestID, &a.PersonKey, &a.EnquiryID, &a.ServiceID, &a.ServiceName, &a.Country, &a.University, &a.Course,
		&a.Intake, &a.Stage, &a.OwnerID, &a.OwnerName, &a.Notes, &a.CreatedAt, &a.UpdatedAt}
	var pid *int64
	var pname, pphone, pemail *string
	if withPerson {
		dest = append(dest, &pid, &pname, &pphone, &pemail)
	}
	err := row.Scan(dest...)
	if errors.Is(err, pgx.ErrNoRows) {
		return a, ErrNotFound
	}
	if pid != nil {
		a.Person = &PersonRef{EnquiryID: *pid, Name: deref(pname), Phone: deref(pphone), Email: deref(pemail)}
	}
	return a, err
}

func (p *Postgres) GetApplication(ctx context.Context, id int64) (Application, error) {
	return scanApplication(p.pool.QueryRow(ctx, `SELECT `+appCols+`, pe.id, pe.name, pe.phone, pe.email`+appFrom+fmt.Sprintf(personJoin, "a")+`WHERE a.id = $1`, id), true)
}

// ConvertInterest turns an open interest into an application, marks the
// interest and the enquiry it came from as converted. ErrConflict if it was converted already.
func (p *Postgres) ConvertInterest(ctx context.Context, id, by int64) (Application, error) {
	tx, err := p.pool.Begin(ctx)
	if err != nil {
		return Application{}, err
	}
	defer tx.Rollback(ctx) //nolint:errcheck
	i, err := scanInterest(tx.QueryRow(ctx, `SELECT `+interestCols+interestFrom+`WHERE i.id = $1 FOR UPDATE OF i`, id), false)
	if err != nil {
		return Application{}, err
	}
	if i.ApplicationID != nil || i.Status == "converted" {
		return Application{}, ErrConflict
	}
	owner := i.OwnerID
	if owner == nil && by > 0 {
		owner = &by
	}
	var appID int64
	if err := tx.QueryRow(ctx, `INSERT INTO applications (interest_id, person_key, enquiry_id, service_id, country, university, course, intake, owner_id)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8::date, $9) RETURNING id`,
		i.ID, i.PersonKey, i.EnquiryID, i.ServiceID, i.Country, i.University, i.Course, monthDate(i.Intake), owner).Scan(&appID); err != nil {
		return Application{}, uniqueErr(err)
	}
	if _, err := tx.Exec(ctx, `UPDATE lead_interests SET status = 'converted', auto_created = false, next_follow_up = NULL, updated_at = now() WHERE id = $1`, id); err != nil {
		return Application{}, err
	}
	if i.EnquiryID != nil {
		if _, err := tx.Exec(ctx, `UPDATE enquiries SET status = 'converted', updated_at = now() WHERE id = $1`, *i.EnquiryID); err != nil {
			return Application{}, err
		}
	}
	if err := logEvents(ctx, tx, "lead_interest_events", "interest_id", id, by, [][3]string{{"status", i.Status, "converted"}}); err != nil {
		return Application{}, err
	}
	if err := logEvents(ctx, tx, "application_events", "application_id", appID, by, [][3]string{{"stage", "", "documents"}}); err != nil {
		return Application{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return Application{}, err
	}
	return p.GetApplication(ctx, appID)
}

func (p *Postgres) UpdateApplication(ctx context.Context, id int64, u ApplicationUpdate, by int64) (Application, error) {
	tx, err := p.pool.Begin(ctx)
	if err != nil {
		return Application{}, err
	}
	defer tx.Rollback(ctx) //nolint:errcheck
	if old, err := updateApplicationTx(ctx, tx, id, u, by); err != nil {
		return old, err
	}
	if err := tx.Commit(ctx); err != nil {
		return Application{}, err
	}
	return p.GetApplication(ctx, id)
}

// updateApplicationTx applies u inside tx: the documents gate, history, and
// opening the visa record and departure when the stage gets there.
func updateApplicationTx(ctx context.Context, tx pgx.Tx, id int64, u ApplicationUpdate, by int64) (Application, error) {
	old, err := scanApplication(tx.QueryRow(ctx, `SELECT `+appCols+appFrom+`WHERE a.id = $1 FOR UPDATE OF a`, id), false)
	if err != nil {
		return old, err
	}
	var overridden []string
	if u.Stage != nil && *u.Stage != old.Stage && stageIndex(*u.Stage) > stageIndex(old.Stage) {
		missing, err := missingForStage(ctx, tx, id, *u.Stage)
		if err != nil {
			return old, err
		}
		if len(missing) > 0 && !u.Override {
			return old, &DocumentsMissingError{Missing: missing}
		}
		overridden = missing
	}
	var owner any = "keep"
	if u.OwnerID != nil {
		owner = nil
		if *u.OwnerID > 0 {
			owner = *u.OwnerID
		}
	}
	if _, err := tx.Exec(ctx, `UPDATE applications SET
			stage = COALESCE($2, stage),
			owner_id = CASE WHEN $3::text = 'keep' THEN owner_id ELSE $4::bigint END,
			university = COALESCE($5, university),
			course = COALESCE($6, course),
			intake = CASE WHEN $7 THEN $8::date ELSE intake END,
			notes = COALESCE($9, notes),
			updated_at = now()
		WHERE id = $1`, id, u.Stage, keepFlag(owner), numOrNil(owner), u.University, u.Course, u.Intake != nil, monthDate(u.Intake), u.Notes); err != nil {
		return old, err
	}
	now, err := scanApplication(tx.QueryRow(ctx, `SELECT `+appCols+appFrom+`WHERE a.id = $1`, id), false)
	if err != nil {
		return old, err
	}
	if err := logEvents(ctx, tx, "application_events", "application_id", id, by, [][3]string{
		{"stage", old.Stage, now.Stage}, {"owner", old.OwnerName, now.OwnerName},
		{"university", old.University, now.University}, {"intake", deref(old.Intake), deref(now.Intake)},
	}); err != nil {
		return old, err
	}
	if len(overridden) > 0 {
		if err := logEvents(ctx, tx, "application_events", "application_id", id, by, [][3]string{
			{"moved on without documents", strings.Join(overridden, ", "), u.OverrideReason}}); err != nil {
			return old, err
		}
	}
	// From the visa onwards the student is getting ready to fly: open their departure.
	if slices.Contains(PostVisaStages, now.Stage) {
		if _, err := tx.Exec(ctx, `INSERT INTO departures (application_id, person_key, country) VALUES ($1, $2, $3)
			ON CONFLICT (application_id) DO NOTHING`, id, now.PersonKey, now.Country); err != nil {
			return old, err
		}
	}
	// From CAS / CoE the visa is being prepared: open its record. Lodging sets the date.
	if slices.Contains(VisaStages, now.Stage) {
		if _, err := tx.Exec(ctx, `INSERT INTO visas (application_id, person_key) VALUES ($1, $2)
			ON CONFLICT (application_id) DO NOTHING`, id, now.PersonKey); err != nil {
			return old, err
		}
		if now.Stage == "visa_lodged" && old.Stage != "visa_lodged" {
			if _, err := tx.Exec(ctx, `UPDATE visas SET lodged_on = COALESCE(lodged_on, `+nepalToday+`), updated_at = now()
				WHERE application_id = $1`, id); err != nil {
				return old, err
			}
		}
	}
	return now, nil
}

func (p *Postgres) ApplicationEvents(ctx context.Context, id int64) ([]Event, error) {
	return p.events(ctx, "application_events", "application_id", id)
}

func (p *Postgres) ListApplications(ctx context.Context, f ApplicationFilter) ([]Application, int, error) {
	var w whereBuilder
	switch {
	case f.Stage == "open":
		w.add(`a.stage NOT IN ('visa_granted', 'ready_to_fly', 'departed', 'visa_refused', 'enrolled', 'withdrawn')`)
	case f.Stage != "":
		w.add(`a.stage = ?`, f.Stage)
	}
	if f.OwnerID > 0 {
		w.add(`a.owner_id = ?`, f.OwnerID)
	}
	if f.Country != "" {
		w.add(`lower(a.country) = lower(?)`, f.Country)
	}
	switch f.Docs {
	case "review":
		w.add(`EXISTS (SELECT 1 FROM application_documents x WHERE x.application_id = a.id AND x.status = 'uploaded')`)
	case "waiting":
		w.add(`EXISTS (SELECT 1 FROM document_checklist_items i
			LEFT JOIN application_documents x ON x.application_id = a.id AND x.type_id = i.type_id
			WHERE i.checklist_id = kansas_app_checklist(a.country, a.service_id) AND i.required
			  AND array_position(?::text[], i.stage) <= array_position(?::text[], a.stage)
			  AND COALESCE(x.status, 'missing') NOT IN ('approved', 'not_needed'))`, StagePath, StagePath)
	}
	if f.Query != "" {
		q := likePattern(f.Query)
		w.add(`(pe.name ILIKE ? OR pe.phone ILIKE ? OR a.university ILIKE ? OR a.course ILIKE ?)`, q, q, q, q)
	}
	from := appFrom + fmt.Sprintf(personJoin, "a")
	var total int
	if err := p.pool.QueryRow(ctx, `SELECT count(*)`+from+w.sql(), w.args...).Scan(&total); err != nil {
		return nil, 0, err
	}
	args := append(w.args, f.Limit, f.Offset)
	rows, err := p.pool.Query(ctx, fmt.Sprintf(`SELECT %s, pe.id, pe.name, pe.phone, pe.email %s %s ORDER BY a.updated_at DESC, a.id DESC LIMIT $%d OFFSET $%d`,
		appCols, from, w.sql(), len(args)-1, len(args)), args...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	items := []Application{}
	for rows.Next() {
		a, err := scanApplication(rows, true)
		if err != nil {
			return nil, 0, err
		}
		items = append(items, a)
	}
	return items, total, rows.Err()
}

func (p *Postgres) ApplicationsByPerson(ctx context.Context, key string) ([]Application, error) {
	rows, err := p.pool.Query(ctx, `SELECT `+appCols+appFrom+`WHERE a.person_key = $1 ORDER BY a.created_at DESC`, key)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []Application{}
	for rows.Next() {
		a, err := scanApplication(rows, false)
		if err != nil {
			return nil, err
		}
		items = append(items, a)
	}
	return items, rows.Err()
}

// ---------- People ----------

// PersonEnquiries lists every enquiry of one person, newest first.
func (p *Postgres) PersonEnquiries(ctx context.Context, key string) ([]Enquiry, error) {
	rows, err := p.pool.Query(ctx, `SELECT `+enquiryCols+` FROM enquiries WHERE person_key = $1 ORDER BY created_at DESC, id DESC LIMIT 50`, key)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []Enquiry{}
	for rows.Next() {
		e, err := scanEnquiry(rows)
		if err != nil {
			return nil, err
		}
		items = append(items, e)
	}
	return items, rows.Err()
}

// PersonKeyFor computes the person key the way the database does.
func (p *Postgres) PersonKeyFor(ctx context.Context, email, phone string) (string, error) {
	var key string
	err := p.pool.QueryRow(ctx, `SELECT kansas_person_key($1, $2)`, email, phone).Scan(&key)
	return key, err
}

// DeletePerson removes all enquiries, interests and applications of one person.
func (p *Postgres) DeletePerson(ctx context.Context, key string) (int64, error) {
	if key == "" {
		return 0, ErrNotFound
	}
	tx, err := p.pool.Begin(ctx)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback(ctx) //nolint:errcheck
	for _, q := range []string{`DELETE FROM quotations WHERE person_key = $1`, `DELETE FROM person_documents WHERE person_key = $1`, `DELETE FROM departures WHERE person_key = $1`, `DELETE FROM applications WHERE person_key = $1`,
		`DELETE FROM lead_interests WHERE person_key = $1`} {
		if _, err := tx.Exec(ctx, q, key); err != nil {
			return 0, err
		}
	}
	tag, err := tx.Exec(ctx, `DELETE FROM enquiries WHERE person_key = $1`, key)
	if err != nil {
		return 0, err
	}
	return tag.RowsAffected(), tx.Commit(ctx)
}

// ---------- Stats ----------

func (p *Postgres) InterestStats(ctx context.Context, me int64) (InterestStats, error) {
	var s InterestStats
	err := p.pool.QueryRow(ctx, `
		WITH t AS (SELECT (now() AT TIME ZONE 'Asia/Kathmandu')::date AS today),
		open AS (SELECT * FROM lead_interests WHERE status IN ('interested', 'discussed', 'quoted', 'on_hold'))
		SELECT
			(SELECT count(*) FROM lead_interests WHERE auto_created AND status IN ('interested', 'discussed', 'quoted', 'on_hold')),
			(SELECT count(*) FROM open, t WHERE next_follow_up = t.today),
			(SELECT count(*) FROM open, t WHERE next_follow_up < t.today),
			(SELECT count(*) FROM open, t WHERE next_follow_up = t.today AND owner_id = $1),
			(SELECT count(*) FROM open, t WHERE next_follow_up < t.today AND owner_id = $1),
			(SELECT count(*) FROM open)`, me).Scan(&s.Drafts, &s.DueToday, &s.Overdue, &s.MyDueToday, &s.MyOverdue, &s.OpenInterests)
	if err != nil {
		return s, err
	}
	labels := func(sql string, args ...any) ([]LabelCount, error) {
		rows, err := p.pool.Query(ctx, sql, args...)
		if err != nil {
			return nil, err
		}
		return pgx.CollectRows(rows, pgx.RowToStructByPos[LabelCount])
	}
	if s.ByIntake, err = labels(`
		WITH m AS (SELECT generate_series(date_trunc('month', now() AT TIME ZONE 'Asia/Kathmandu')::date,
			(date_trunc('month', now() AT TIME ZONE 'Asia/Kathmandu') + interval '11 months')::date, interval '1 month')::date AS month)
		SELECT to_char(m.month, 'YYYY-MM'), count(i.id) FROM m
		LEFT JOIN lead_interests i ON i.intake = m.month AND i.status IN ('interested', 'discussed', 'quoted', 'on_hold', 'converted')
		GROUP BY m.month ORDER BY m.month`); err != nil {
		return s, err
	}
	if s.ByCountry, err = labels(`SELECT COALESCE(NULLIF(country, ''), 'Not specified'), count(*) FROM lead_interests
		WHERE status IN ('interested', 'discussed', 'quoted', 'on_hold') GROUP BY 1 ORDER BY 2 DESC, 1 LIMIT 10`); err != nil {
		return s, err
	}
	if s.ByStatus, err = labels(`SELECT status, count(*) FROM lead_interests GROUP BY status`); err != nil {
		return s, err
	}
	if s.DropReasons, err = labels(`SELECT COALESCE(NULLIF(drop_reason, ''), 'No reason given'), count(*) FROM lead_interests
		WHERE status = 'dropped' GROUP BY 1 ORDER BY 2 DESC LIMIT 10`); err != nil {
		return s, err
	}
	if s.ByStage, err = labels(`SELECT stage, count(*) FROM applications GROUP BY stage`); err != nil {
		return s, err
	}
	rows, err := p.pool.Query(ctx, `SELECT s.name, count(i.id), count(i.id) FILTER (WHERE i.status = 'converted'),
		count(i.id) FILTER (WHERE i.status = 'dropped')
		FROM services s JOIN lead_interests i ON i.service_id = s.id GROUP BY s.id, s.name, s.sort ORDER BY count(i.id) DESC, s.sort`)
	if err != nil {
		return s, err
	}
	s.ByService, err = pgx.CollectRows(rows, pgx.RowToStructByPos[ServiceStats])
	return s, err
}
