package store

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

// Visa stage: appointments, requests from the visa office, the decision and the
// funds check. See docs/plans/visa-stage.md.

var (
	// Stages at which an application has a visa record opened by itself.
	VisaStages       = []string{"cas_coe", "visa_lodged"}
	AppointmentKinds = []string{"biometrics", "medical", "submission", "interview", "other"}
	AppointmentState = []string{"booked", "attended", "missed", "rescheduled", "cancelled"}
	VisaDecisions    = map[string]string{"granted": "visa_granted", "refused": "visa_refused", "withdrawn": "withdrawn"}
)

var appointmentWords = map[string]string{"biometrics": "Biometrics", "medical": "Medical / TB test", "submission": "Document submission",
	"interview": "Visa interview", "other": "Appointment"}

func AppointmentWord(kind string) string { return appointmentWords[kind] }

// FundsInput is what staff type into the funds box: the funding calculator's inputs.
type FundsInput struct {
	Scheme   string  `json:"scheme"` // "uk", "au" or "" (notes only)
	London   bool    `json:"london"`
	Months   float64 `json:"months"`
	Fee      float64 `json:"fee"`
	Paid     float64 `json:"paid"`
	AuFee    float64 `json:"auFee"`
	Travel   float64 `json:"travel"`
	Partner  bool    `json:"partner"`
	Children float64 `json:"children"`
}

type Visa struct {
	ID             int64             `json:"id"`
	ApplicationID  int64             `json:"applicationId"`
	PersonKey      string            `json:"-"`
	LodgedOn       *string           `json:"lodgedOn"`
	Reference      string            `json:"reference"`
	PlannedLodgeOn *string           `json:"plannedLodgeOn"`
	Funds          FundsInput        `json:"funds"`
	FundsNote      string            `json:"fundsNote"`
	FundsCheckedBy string            `json:"fundsCheckedBy"`
	FundsCheckedAt *time.Time        `json:"fundsCheckedAt"`
	Decision       string            `json:"decision"`
	DecidedOn      *string           `json:"decidedOn"`
	ValidFrom      *string           `json:"validFrom"`
	ValidTo        *string           `json:"validTo"`
	EnterBy        *string           `json:"enterBy"`
	Conditions     string            `json:"conditions"`
	RefusalReason  string            `json:"refusalReason"`
	ReviewPossible bool              `json:"reviewPossible"`
	ReviewDeadline *string           `json:"reviewDeadline"`
	Notes          string            `json:"notes"`
	CreatedAt      time.Time         `json:"createdAt"`
	UpdatedAt      time.Time         `json:"updatedAt"`
	Stage          string            `json:"stage"`
	Country        string            `json:"country"`
	UsualDays      *int              `json:"usualDays"`
	Appointments   []VisaAppointment `json:"appointments"`
	Requests       []VisaRequest     `json:"requests"`
}

type VisaAppointment struct {
	ID          int64     `json:"id"`
	VisaID      int64     `json:"visaId"`
	Kind        string    `json:"kind"`
	StartsAt    time.Time `json:"startsAt"`
	Place       string    `json:"place"`
	Bring       string    `json:"bring"`
	StudentNote string    `json:"studentNote"`
	Status      string    `json:"status"`
	CreatedAt   time.Time `json:"createdAt"`
	UpdatedAt   time.Time `json:"updatedAt"`
}

type VisaRequest struct {
	ID          int64     `json:"id"`
	VisaID      int64     `json:"visaId"`
	ReceivedOn  string    `json:"receivedOn"`
	DueOn       string    `json:"dueOn"`
	Summary     string    `json:"summary"`
	StudentText string    `json:"studentText"`
	Status      string    `json:"status"`
	AnsweredOn  *string   `json:"answeredOn"`
	TypeIDs     []int64   `json:"typeIds"`
	TypeNames   []string  `json:"typeNames"`
	CreatedAt   time.Time `json:"createdAt"`
}

// VisaUpdate changes the non-nil fields. Empty date strings clear a date.
type VisaUpdate struct {
	LodgedOn, PlannedLodgeOn    *string
	Reference, FundsNote, Notes *string
	Funds                       *FundsInput
	FundsChecked                *bool
}

type VisaDecision struct {
	Decision       string  `json:"decision"`
	DecidedOn      string  `json:"decidedOn"`
	ValidFrom      *string `json:"validFrom"`
	ValidTo        *string `json:"validTo"`
	EnterBy        *string `json:"enterBy"`
	Conditions     string  `json:"conditions"`
	RefusalReason  string  `json:"refusalReason"`
	ReviewPossible bool    `json:"reviewPossible"`
	ReviewDeadline *string `json:"reviewDeadline"`
}

const visaCols = `v.id, v.application_id, v.person_key, to_char(v.lodged_on, 'YYYY-MM-DD'), v.reference, to_char(v.planned_lodge_on, 'YYYY-MM-DD'),
	v.funds, v.funds_note, COALESCE(fu.name, ''), v.funds_checked_at, v.decision, to_char(v.decided_on, 'YYYY-MM-DD'),
	to_char(v.valid_from, 'YYYY-MM-DD'), to_char(v.valid_to, 'YYYY-MM-DD'), to_char(v.enter_by, 'YYYY-MM-DD'), v.conditions,
	v.refusal_reason, v.review_possible, to_char(v.review_deadline, 'YYYY-MM-DD'), v.notes, v.created_at, v.updated_at,
	a.stage, a.country, (SELECT w.usual_days FROM visa_waits w WHERE kansas_country(w.country) = kansas_country(a.country))`

const visaFrom = ` FROM visas v JOIN applications a ON a.id = v.application_id LEFT JOIN admin_users fu ON fu.id = v.funds_checked_by `

func scanVisa(row pgx.Row) (Visa, error) {
	var v Visa
	var funds []byte
	err := row.Scan(&v.ID, &v.ApplicationID, &v.PersonKey, &v.LodgedOn, &v.Reference, &v.PlannedLodgeOn, &funds, &v.FundsNote,
		&v.FundsCheckedBy, &v.FundsCheckedAt, &v.Decision, &v.DecidedOn, &v.ValidFrom, &v.ValidTo, &v.EnterBy, &v.Conditions,
		&v.RefusalReason, &v.ReviewPossible, &v.ReviewDeadline, &v.Notes, &v.CreatedAt, &v.UpdatedAt, &v.Stage, &v.Country, &v.UsualDays)
	if errors.Is(err, pgx.ErrNoRows) {
		return v, ErrNotFound
	}
	if err == nil && len(funds) > 0 {
		_ = json.Unmarshal(funds, &v.Funds)
	}
	return v, err
}

func (p *Postgres) loadVisa(ctx context.Context, where string, arg any) (Visa, error) {
	v, err := scanVisa(p.pool.QueryRow(ctx, `SELECT `+visaCols+visaFrom+`WHERE `+where, arg))
	if err != nil {
		return v, err
	}
	if v.Appointments, err = p.visaAppointments(ctx, `ap.visa_id = $1`, v.ID); err != nil {
		return v, err
	}
	v.Requests, err = p.visaRequests(ctx, `r.visa_id = $1`, v.ID)
	return v, err
}

func (p *Postgres) GetVisa(ctx context.Context, id int64) (Visa, error) {
	return p.loadVisa(ctx, `v.id = $1`, id)
}

// VisaForApplication returns the application's visa record, ErrNotFound if it has none.
func (p *Postgres) VisaForApplication(ctx context.Context, appID int64) (Visa, error) {
	return p.loadVisa(ctx, `v.application_id = $1`, appID)
}

// EnsureVisa opens the application's visa record if it has none ("Start visa").
func (p *Postgres) EnsureVisa(ctx context.Context, appID int64) (Visa, error) {
	tag, err := p.pool.Exec(ctx, `INSERT INTO visas (application_id, person_key) SELECT id, person_key FROM applications WHERE id = $1
		ON CONFLICT (application_id) DO NOTHING`, appID)
	if err != nil {
		return Visa{}, err
	}
	_ = tag
	return p.VisaForApplication(ctx, appID)
}

// VisasByPerson returns the student's visa records on applications that are still going.
func (p *Postgres) VisasByPerson(ctx context.Context, key string) ([]Visa, error) {
	rows, err := p.pool.Query(ctx, `SELECT v.id`+visaFrom+`WHERE v.person_key = $1 AND a.stage <> 'withdrawn' ORDER BY v.id`, key)
	if err != nil {
		return nil, err
	}
	ids, err := pgx.CollectRows(rows, pgx.RowTo[int64])
	if err != nil {
		return nil, err
	}
	out := []Visa{}
	for _, id := range ids {
		v, err := p.GetVisa(ctx, id)
		if err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, nil
}

func (p *Postgres) visaAppointments(ctx context.Context, where string, args ...any) ([]VisaAppointment, error) {
	rows, err := p.pool.Query(ctx, `SELECT ap.id, ap.visa_id, ap.kind, ap.starts_at, ap.place, ap.bring, ap.student_note, ap.status, ap.created_at, ap.updated_at
		FROM visa_appointments ap WHERE `+where+` ORDER BY ap.starts_at, ap.id`, args...)
	if err != nil {
		return nil, err
	}
	out, err := pgx.CollectRows(rows, pgx.RowToStructByPos[VisaAppointment])
	if out == nil {
		out = []VisaAppointment{}
	}
	return out, err
}

func (p *Postgres) visaRequests(ctx context.Context, where string, args ...any) ([]VisaRequest, error) {
	rows, err := p.pool.Query(ctx, `SELECT r.id, r.visa_id, to_char(r.received_on, 'YYYY-MM-DD'), to_char(r.due_on, 'YYYY-MM-DD'), r.summary, r.student_text,
			r.status, to_char(r.answered_on, 'YYYY-MM-DD'),
			COALESCE(array_agg(t.id ORDER BY t.sort, t.name) FILTER (WHERE t.id IS NOT NULL), '{}'),
			COALESCE(array_agg(t.name ORDER BY t.sort, t.name) FILTER (WHERE t.id IS NOT NULL), '{}'), r.created_at
		FROM visa_requests r
		LEFT JOIN visa_request_documents rd ON rd.request_id = r.id
		LEFT JOIN document_types t ON t.id = rd.type_id
		WHERE `+where+` GROUP BY r.id ORDER BY r.status = 'open' DESC, r.due_on, r.id`, args...)
	if err != nil {
		return nil, err
	}
	out, err := pgx.CollectRows(rows, pgx.RowToStructByPos[VisaRequest])
	if out == nil {
		out = []VisaRequest{}
	}
	return out, err
}

func (p *Postgres) GetVisaAppointment(ctx context.Context, id int64) (VisaAppointment, error) {
	list, err := p.visaAppointments(ctx, `ap.id = $1`, id)
	if err != nil {
		return VisaAppointment{}, err
	}
	if len(list) == 0 {
		return VisaAppointment{}, ErrNotFound
	}
	return list[0], nil
}

func (p *Postgres) GetVisaRequest(ctx context.Context, id int64) (VisaRequest, error) {
	list, err := p.visaRequests(ctx, `r.id = $1`, id)
	if err != nil {
		return VisaRequest{}, err
	}
	if len(list) == 0 {
		return VisaRequest{}, ErrNotFound
	}
	return list[0], nil
}

// visaApp returns the application id of a visa record, locking the visa row.
func visaApp(ctx context.Context, tx pgx.Tx, visaID int64) (int64, error) {
	var appID int64
	err := tx.QueryRow(ctx, `SELECT application_id FROM visas WHERE id = $1 FOR UPDATE`, visaID).Scan(&appID)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, ErrNotFound
	}
	return appID, err
}

func logApp(ctx context.Context, tx pgx.Tx, appID, by int64, changes [][3]string) error {
	return logEvents(ctx, tx, "application_events", "application_id", appID, by, changes)
}

func nz(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

func (p *Postgres) UpdateVisa(ctx context.Context, id int64, u VisaUpdate, by int64) (Visa, error) {
	tx, err := p.pool.Begin(ctx)
	if err != nil {
		return Visa{}, err
	}
	defer tx.Rollback(ctx) //nolint:errcheck
	old, err := scanVisa(tx.QueryRow(ctx, `SELECT `+visaCols+visaFrom+`WHERE v.id = $1 FOR UPDATE OF v`, id))
	if err != nil {
		return old, err
	}
	var funds any
	if u.Funds != nil {
		b, _ := json.Marshal(u.Funds)
		funds = string(b)
	}
	checked := "keep"
	if u.FundsChecked != nil {
		checked = map[bool]string{true: "set", false: "clear"}[*u.FundsChecked]
	}
	if _, err := tx.Exec(ctx, `UPDATE visas SET
			lodged_on = CASE WHEN $2 THEN $3::date ELSE lodged_on END,
			planned_lodge_on = CASE WHEN $4 THEN $5::date ELSE planned_lodge_on END,
			reference = COALESCE($6, reference),
			funds_note = COALESCE($7, funds_note),
			notes = COALESCE($8, notes),
			funds = COALESCE($9::jsonb, funds),
			funds_checked_by = CASE $10 WHEN 'set' THEN NULLIF($11, 0) WHEN 'clear' THEN NULL ELSE funds_checked_by END,
			funds_checked_at = CASE $10 WHEN 'set' THEN now() WHEN 'clear' THEN NULL ELSE funds_checked_at END,
			updated_at = now()
		WHERE id = $1`, id, u.LodgedOn != nil, dateOrNil(u.LodgedOn), u.PlannedLodgeOn != nil, dateOrNil(u.PlannedLodgeOn),
		u.Reference, u.FundsNote, u.Notes, funds, checked, by); err != nil {
		return old, err
	}
	changes := [][3]string{}
	if u.LodgedOn != nil {
		changes = append(changes, [3]string{"visa lodged on", nz(old.LodgedOn), *u.LodgedOn})
	}
	if u.PlannedLodgeOn != nil {
		changes = append(changes, [3]string{"planned visa date", nz(old.PlannedLodgeOn), *u.PlannedLodgeOn})
	}
	if u.FundsChecked != nil && *u.FundsChecked != (old.FundsCheckedAt != nil) {
		changes = append(changes, [3]string{"funds", map[bool]string{true: "checked", false: "not checked"}[old.FundsCheckedAt != nil],
			map[bool]string{true: "checked", false: "not checked"}[*u.FundsChecked]})
	}
	if err := logApp(ctx, tx, old.ApplicationID, by, changes); err != nil {
		return old, err
	}
	if err := tx.Commit(ctx); err != nil {
		return old, err
	}
	return p.GetVisa(ctx, id)
}

func appointmentText(a VisaAppointment) string {
	s := AppointmentWord(a.Kind) + ", " + a.StartsAt.In(nepalLoc).Format("2 Jan 2006 15:04")
	if a.Place != "" {
		s += " at " + a.Place
	}
	return s
}

var nepalLoc = func() *time.Location {
	l, err := time.LoadLocation("Asia/Kathmandu")
	if err != nil {
		return time.FixedZone("NPT", 5*3600+45*60)
	}
	return l
}()

// SaveVisaAppointment adds (ID 0) or changes an appointment. Changing the time
// of a booked appointment resets its reminders.
func (p *Postgres) SaveVisaAppointment(ctx context.Context, a *VisaAppointment, by int64) error {
	tx, err := p.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx) //nolint:errcheck
	appID, err := visaApp(ctx, tx, a.VisaID)
	if err != nil {
		return err
	}
	var change [3]string
	if a.ID == 0 {
		err = tx.QueryRow(ctx, `INSERT INTO visa_appointments (visa_id, kind, starts_at, place, bring, student_note, status, created_by)
			VALUES ($1, $2, $3, $4, $5, $6, $7, NULLIF($8, 0)) RETURNING id`, a.VisaID, a.Kind, a.StartsAt, a.Place, a.Bring, a.StudentNote, a.Status, by).Scan(&a.ID)
		change = [3]string{"appointment", "", appointmentText(*a)}
	} else {
		var old VisaAppointment
		err = tx.QueryRow(ctx, `SELECT id, visa_id, kind, starts_at, place, bring, student_note, status, created_at, updated_at
			FROM visa_appointments WHERE id = $1 AND visa_id = $2 FOR UPDATE`, a.ID, a.VisaID).Scan(&old.ID, &old.VisaID, &old.Kind, &old.StartsAt,
			&old.Place, &old.Bring, &old.StudentNote, &old.Status, &old.CreatedAt, &old.UpdatedAt)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `UPDATE visa_appointments SET kind = $2, starts_at = $3, place = $4, bring = $5, student_note = $6, status = $7,
				reminders = CASE WHEN starts_at <> $3 THEN 0 ELSE reminders END, updated_at = now() WHERE id = $1`,
			a.ID, a.Kind, a.StartsAt, a.Place, a.Bring, a.StudentNote, a.Status)
		oldText, newText := appointmentText(old), appointmentText(*a)
		if old.Status != a.Status {
			oldText += " (" + old.Status + ")"
			newText += " (" + a.Status + ")"
		}
		change = [3]string{"appointment", oldText, newText}
	}
	if err != nil {
		return err
	}
	if err := logApp(ctx, tx, appID, by, [][3]string{change}); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func (p *Postgres) DeleteVisaAppointment(ctx context.Context, id, by int64) error {
	tx, err := p.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx) //nolint:errcheck
	var a VisaAppointment
	var appID int64
	err = tx.QueryRow(ctx, `DELETE FROM visa_appointments ap USING visas v WHERE ap.id = $1 AND v.id = ap.visa_id
		RETURNING ap.kind, ap.starts_at, ap.place, v.application_id`, id).Scan(&a.Kind, &a.StartsAt, &a.Place, &appID)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return err
	}
	if err := logApp(ctx, tx, appID, by, [][3]string{{"appointment", appointmentText(a), "removed"}}); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// SaveVisaRequest adds (ID 0) or changes a request from the visa office. Document
// types newly linked to it are asked of the student: missing stays missing, and
// one already approved or not needed becomes "please send a new copy".
func (p *Postgres) SaveVisaRequest(ctx context.Context, r *VisaRequest, by int64) error {
	tx, err := p.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx) //nolint:errcheck
	appID, err := visaApp(ctx, tx, r.VisaID)
	if err != nil {
		return err
	}
	changes := [][3]string{}
	if r.ID == 0 {
		if err := tx.QueryRow(ctx, `INSERT INTO visa_requests (visa_id, received_on, due_on, summary, student_text, created_by)
			VALUES ($1, $2, $3, $4, $5, NULLIF($6, 0)) RETURNING id`, r.VisaID, r.ReceivedOn, r.DueOn, r.Summary, r.StudentText, by).Scan(&r.ID); err != nil {
			return err
		}
		changes = append(changes, [3]string{"visa office request", "", "due " + r.DueOn + ": " + r.Summary})
	} else {
		var oldStatus, oldDue string
		err := tx.QueryRow(ctx, `SELECT status, to_char(due_on, 'YYYY-MM-DD') FROM visa_requests WHERE id = $1 AND visa_id = $2 FOR UPDATE`, r.ID, r.VisaID).Scan(&oldStatus, &oldDue)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE visa_requests SET received_on = $2, due_on = $3, summary = $4, student_text = $5, status = $6,
				answered_on = CASE WHEN $6 = 'open' THEN NULL ELSE COALESCE($7::date, answered_on, `+nepalToday+`) END,
				reminders = CASE WHEN due_on <> $3::date THEN 0 ELSE reminders END, updated_at = now() WHERE id = $1`,
			r.ID, r.ReceivedOn, r.DueOn, r.Summary, r.StudentText, r.Status, dateOrNil(r.AnsweredOn)); err != nil {
			return err
		}
		changes = append(changes, [3]string{"visa office request", oldStatus + ", due " + oldDue, r.Status + ", due " + r.DueOn})
	}
	// Linked documents
	var before []int64
	rows, err := tx.Query(ctx, `SELECT type_id FROM visa_request_documents WHERE request_id = $1`, r.ID)
	if err != nil {
		return err
	}
	if before, err = pgx.CollectRows(rows, pgx.RowTo[int64]); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `DELETE FROM visa_request_documents WHERE request_id = $1`, r.ID); err != nil {
		return err
	}
	had := map[int64]bool{}
	for _, t := range before {
		had[t] = true
	}
	reason := "The visa office asked for this."
	if r.StudentText != "" {
		reason = "The visa office asked for this: " + r.StudentText
	}
	for _, t := range r.TypeIDs {
		if _, err := tx.Exec(ctx, `INSERT INTO visa_request_documents (request_id, type_id) VALUES ($1, $2) ON CONFLICT DO NOTHING`, r.ID, t); err != nil {
			if isFK(err) {
				return &FieldError{Field: "typeIds", Msg: "Unknown document type."}
			}
			return err
		}
		if had[t] || r.Status != "open" {
			continue
		}
		var name, oldStatus string
		if err := tx.QueryRow(ctx, `SELECT t.name, COALESCE(ad.status, 'missing') FROM document_types t
			LEFT JOIN application_documents ad ON ad.application_id = $1 AND ad.type_id = t.id WHERE t.id = $2`, appID, t).Scan(&name, &oldStatus); err != nil {
			return err
		}
		newStatus := oldStatus
		if oldStatus == "approved" || oldStatus == "not_needed" {
			newStatus = "rejected"
		}
		if _, err := tx.Exec(ctx, `INSERT INTO application_documents (application_id, type_id, status, reason, reviewed_by, reviewed_at)
				VALUES ($1, $2, $3, $4, NULLIF($5, 0), now())
			ON CONFLICT (application_id, type_id) DO UPDATE SET status = EXCLUDED.status,
				reason = CASE WHEN EXCLUDED.status = 'rejected' THEN EXCLUDED.reason ELSE application_documents.reason END,
				reviewed_by = EXCLUDED.reviewed_by, reviewed_at = now(), updated_at = now()`, appID, t, newStatus, reason, by); err != nil {
			return err
		}
		changes = append(changes, [3]string{"document: " + name, statusWords[oldStatus], "asked by the visa office"})
	}
	if err := logApp(ctx, tx, appID, by, changes); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// FieldError reports a bad value in one field.
type FieldError struct{ Field, Msg string }

func (e *FieldError) Error() string { return e.Field + ": " + e.Msg }

func isFK(err error) bool {
	return err != nil && strings.Contains(err.Error(), "SQLSTATE 23503")
}

// RecordVisaDecision saves the decision and moves the application's stage to
// match (visa_granted, visa_refused or withdrawn). A recorded decision is a
// fact, so the documents gate is noted in the history but does not block it.
func (p *Postgres) RecordVisaDecision(ctx context.Context, visaID int64, d VisaDecision, by int64) (Visa, error) {
	stage, ok := VisaDecisions[d.Decision]
	if !ok {
		return Visa{}, &FieldError{Field: "decision", Msg: "Choose granted, refused or withdrawn."}
	}
	tx, err := p.pool.Begin(ctx)
	if err != nil {
		return Visa{}, err
	}
	defer tx.Rollback(ctx) //nolint:errcheck
	appID, err := visaApp(ctx, tx, visaID)
	if err != nil {
		return Visa{}, err
	}
	var oldDecision string
	if err := tx.QueryRow(ctx, `SELECT decision FROM visas WHERE id = $1`, visaID).Scan(&oldDecision); err != nil {
		return Visa{}, err
	}
	if d.Decision != "refused" {
		d.RefusalReason, d.ReviewPossible, d.ReviewDeadline = "", false, nil
	}
	if d.Decision != "granted" {
		d.ValidFrom, d.ValidTo, d.EnterBy, d.Conditions = nil, nil, nil, ""
	}
	if _, err := tx.Exec(ctx, `UPDATE visas SET decision = $2, decided_on = $3, valid_from = $4, valid_to = $5, enter_by = $6, conditions = $7,
			refusal_reason = $8, review_possible = $9, review_deadline = $10, updated_at = now() WHERE id = $1`,
		visaID, d.Decision, d.DecidedOn, dateOrNil(d.ValidFrom), dateOrNil(d.ValidTo), dateOrNil(d.EnterBy), d.Conditions,
		d.RefusalReason, d.ReviewPossible, dateOrNil(d.ReviewDeadline)); err != nil {
		return Visa{}, err
	}
	// Close open requests: the decision answers them.
	if _, err := tx.Exec(ctx, `UPDATE visa_requests SET status = 'closed', answered_on = COALESCE(answered_on, $2::date), updated_at = now()
		WHERE visa_id = $1 AND status = 'open'`, visaID, d.DecidedOn); err != nil {
		return Visa{}, err
	}
	if err := logApp(ctx, tx, appID, by, [][3]string{{"visa decision", oldDecision, d.Decision + " on " + d.DecidedOn}}); err != nil {
		return Visa{}, err
	}
	if _, err := updateApplicationTx(ctx, tx, appID, ApplicationUpdate{Stage: &stage, Override: true,
		OverrideReason: "visa decision recorded"}, by); err != nil {
		return Visa{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return Visa{}, err
	}
	return p.GetVisa(ctx, visaID)
}

// ---------- Waiting times ----------

type VisaWait struct {
	Country   string `json:"country"`
	UsualDays int    `json:"usualDays"`
}

func (p *Postgres) ListVisaWaits(ctx context.Context) ([]VisaWait, error) {
	rows, err := p.pool.Query(ctx, `SELECT country, usual_days FROM visa_waits ORDER BY country`)
	if err != nil {
		return nil, err
	}
	out, err := pgx.CollectRows(rows, pgx.RowToStructByPos[VisaWait])
	if out == nil {
		out = []VisaWait{}
	}
	return out, err
}

// SaveVisaWaits replaces the whole list.
func (p *Postgres) SaveVisaWaits(ctx context.Context, list []VisaWait) error {
	tx, err := p.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx) //nolint:errcheck
	if _, err := tx.Exec(ctx, `DELETE FROM visa_waits`); err != nil {
		return err
	}
	for _, w := range list {
		if _, err := tx.Exec(ctx, `INSERT INTO visa_waits (country, usual_days) VALUES ($1, $2)`, w.Country, w.UsualDays); err != nil {
			return uniqueErr(err)
		}
	}
	return tx.Commit(ctx)
}

// ---------- Board flags and the week view ----------

type VisaFlag struct {
	NextAppointment *time.Time `json:"nextAppointment"`
	NextKind        string     `json:"nextKind"`
	RequestDue      *string    `json:"requestDue"`
	WaitingDays     *int       `json:"waitingDays"`
	Delayed         bool       `json:"delayed"`
}

// VisaFlags returns, per application, its next booked appointment, the earliest
// open request deadline, and days waiting since lodging (only with a usual wait set).
func (p *Postgres) VisaFlags(ctx context.Context, appIDs []int64) (map[int64]VisaFlag, error) {
	out := map[int64]VisaFlag{}
	if len(appIDs) == 0 {
		return out, nil
	}
	rows, err := p.pool.Query(ctx, `SELECT v.application_id,
			(SELECT ap.starts_at FROM visa_appointments ap WHERE ap.visa_id = v.id AND ap.status = 'booked' AND ap.starts_at > now() - interval '12 hours'
				ORDER BY ap.starts_at LIMIT 1),
			COALESCE((SELECT ap.kind FROM visa_appointments ap WHERE ap.visa_id = v.id AND ap.status = 'booked' AND ap.starts_at > now() - interval '12 hours'
				ORDER BY ap.starts_at LIMIT 1), ''),
			(SELECT to_char(min(r.due_on), 'YYYY-MM-DD') FROM visa_requests r WHERE r.visa_id = v.id AND r.status = 'open'),
			CASE WHEN a.stage = 'visa_lodged' AND v.lodged_on IS NOT NULL AND w.usual_days IS NOT NULL THEN (`+nepalToday+` - v.lodged_on) END,
			COALESCE(a.stage = 'visa_lodged' AND v.lodged_on IS NOT NULL AND w.usual_days IS NOT NULL AND `+nepalToday+` - v.lodged_on > w.usual_days, false)
		FROM visas v JOIN applications a ON a.id = v.application_id
		LEFT JOIN visa_waits w ON kansas_country(w.country) = kansas_country(a.country)
		WHERE v.application_id = ANY($1)`, appIDs)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var id int64
		var f VisaFlag
		if err := rows.Scan(&id, &f.NextAppointment, &f.NextKind, &f.RequestDue, &f.WaitingDays, &f.Delayed); err != nil {
			return nil, err
		}
		if f.NextAppointment != nil || f.RequestDue != nil || f.WaitingDays != nil {
			out[id] = f
		}
	}
	return out, rows.Err()
}

type WeekAppointment struct {
	ID            int64     `json:"id"`
	ApplicationID int64     `json:"applicationId"`
	Name          string    `json:"name"`
	Country       string    `json:"country"`
	Kind          string    `json:"kind"`
	StartsAt      time.Time `json:"startsAt"`
	Place         string    `json:"place"`
	Status        string    `json:"status"`
	OwnerName     string    `json:"ownerName"`
}

type WeekRequest struct {
	ID            int64  `json:"id"`
	ApplicationID int64  `json:"applicationId"`
	Name          string `json:"name"`
	Country       string `json:"country"`
	DueOn         string `json:"dueOn"`
	Summary       string `json:"summary"`
	OwnerName     string `json:"ownerName"`
}

type WeekWaiting struct {
	ApplicationID int64  `json:"applicationId"`
	Name          string `json:"name"`
	Country       string `json:"country"`
	LodgedOn      string `json:"lodgedOn"`
	Days          int    `json:"days"`
	UsualDays     int    `json:"usualDays"`
	OwnerName     string `json:"ownerName"`
}

type WeekDecision struct {
	ApplicationID int64  `json:"applicationId"`
	Name          string `json:"name"`
	Country       string `json:"country"`
	Decision      string `json:"decision"`
	DecidedOn     string `json:"decidedOn"`
	OwnerName     string `json:"ownerName"`
}

type VisaWeek struct {
	Appointments []WeekAppointment `json:"appointments"`
	Missed       []WeekAppointment `json:"missed"`
	Requests     []WeekRequest     `json:"requests"`
	Delayed      []WeekWaiting     `json:"delayed"`
	Refused      []WeekDecision    `json:"refused"`
}

const visaPersonName = ` LEFT JOIN LATERAL (SELECT e.name FROM enquiries e WHERE e.person_key = a.person_key ORDER BY e.created_at DESC, e.id DESC LIMIT 1) pe ON true
	LEFT JOIN admin_users u ON u.id = a.owner_id `

// VisaWeekView lists booked appointments in [from, to), still-booked ones from
// the past (missed?), open requests due before `to` (overdue included), delayed
// applications and refusals of the last 14 days. owner > 0 keeps one owner's.
func (p *Postgres) VisaWeekView(ctx context.Context, from, to time.Time, owner int64) (VisaWeek, error) {
	var w VisaWeek
	ownerCond := ` AND ($3::bigint = 0 OR a.owner_id = $3)`
	appt := func(where string, args ...any) ([]WeekAppointment, error) {
		rows, err := p.pool.Query(ctx, `SELECT ap.id, a.id, COALESCE(pe.name, 'Someone'), a.country, ap.kind, ap.starts_at, ap.place, ap.status, COALESCE(u.name, '')
			FROM visa_appointments ap JOIN visas v ON v.id = ap.visa_id JOIN applications a ON a.id = v.application_id`+visaPersonName+
			`WHERE `+where+ownerCond+` ORDER BY ap.starts_at`, args...)
		if err != nil {
			return nil, err
		}
		out, err := pgx.CollectRows(rows, pgx.RowToStructByPos[WeekAppointment])
		if out == nil {
			out = []WeekAppointment{}
		}
		return out, err
	}
	var err error
	if w.Appointments, err = appt(`ap.status IN ('booked', 'attended') AND ap.starts_at >= $1 AND ap.starts_at < $2`, from, to, owner); err != nil {
		return w, err
	}
	if w.Missed, err = appt(`ap.status = 'booked' AND ap.starts_at < $1 AND ap.starts_at > $1::timestamptz - interval '60 days' AND $2::timestamptz IS NOT NULL`,
		time.Now().Add(-12*time.Hour), from, owner); err != nil {
		return w, err
	}
	rows, err := p.pool.Query(ctx, `SELECT r.id, a.id, COALESCE(pe.name, 'Someone'), a.country, to_char(r.due_on, 'YYYY-MM-DD'), r.summary, COALESCE(u.name, '')
		FROM visa_requests r JOIN visas v ON v.id = r.visa_id JOIN applications a ON a.id = v.application_id`+visaPersonName+
		`WHERE r.status = 'open' AND r.due_on < ($2::timestamptz AT TIME ZONE 'Asia/Kathmandu')::date + 1 AND $1::timestamptz IS NOT NULL`+ownerCond+` ORDER BY r.due_on`, from, to, owner)
	if err != nil {
		return w, err
	}
	if w.Requests, err = pgx.CollectRows(rows, pgx.RowToStructByPos[WeekRequest]); err != nil {
		return w, err
	}
	rows, err = p.pool.Query(ctx, `SELECT a.id, COALESCE(pe.name, 'Someone'), a.country, to_char(v.lodged_on, 'YYYY-MM-DD'),
			(`+nepalToday+` - v.lodged_on)::int, wt.usual_days, COALESCE(u.name, '')
		FROM visas v JOIN applications a ON a.id = v.application_id
		JOIN visa_waits wt ON kansas_country(wt.country) = kansas_country(a.country)`+visaPersonName+`
		WHERE a.stage = 'visa_lodged' AND v.lodged_on IS NOT NULL AND `+nepalToday+` - v.lodged_on > wt.usual_days
			AND $1::timestamptz IS NOT NULL AND $2::timestamptz IS NOT NULL`+ownerCond+` ORDER BY v.lodged_on`, from, to, owner)
	if err != nil {
		return w, err
	}
	if w.Delayed, err = pgx.CollectRows(rows, pgx.RowToStructByPos[WeekWaiting]); err != nil {
		return w, err
	}
	rows, err = p.pool.Query(ctx, `SELECT a.id, COALESCE(pe.name, 'Someone'), a.country, v.decision, to_char(v.decided_on, 'YYYY-MM-DD'), COALESCE(u.name, '')
		FROM visas v JOIN applications a ON a.id = v.application_id`+visaPersonName+`
		WHERE v.decision = 'refused' AND v.decided_on >= `+nepalToday+` - 14
			AND $1::timestamptz IS NOT NULL AND $2::timestamptz IS NOT NULL`+ownerCond+` ORDER BY v.decided_on DESC`, from, to, owner)
	if err != nil {
		return w, err
	}
	if w.Refused, err = pgx.CollectRows(rows, pgx.RowToStructByPos[WeekDecision]); err != nil {
		return w, err
	}
	for _, l := range []*[]WeekRequest{&w.Requests} {
		if *l == nil {
			*l = []WeekRequest{}
		}
	}
	if w.Delayed == nil {
		w.Delayed = []WeekWaiting{}
	}
	if w.Refused == nil {
		w.Refused = []WeekDecision{}
	}
	return w, nil
}

// ---------- Reminders ----------

type VisaReminder struct {
	ID       int64
	Kind     string // appointment kind, or "request"
	Bit      int16
	Email    string
	Name     string
	StartsAt time.Time // appointments
	Place    string
	Bring    string
	DueOn    string // requests
	Text     string
	Docs     []string
}

// DueVisaReminders: booked appointments 3 days (bit 1) and 1 day (bit 2) ahead,
// open requests 5 days (bit 1) and 2 days (bit 2) before the deadline. Only
// students with an email on their latest enquiry.
func (p *Postgres) DueVisaReminders(ctx context.Context, now time.Time) ([]VisaReminder, error) {
	out := []VisaReminder{}
	rows, err := p.pool.Query(ctx, `SELECT ap.id, ap.kind,
			CASE WHEN ap.starts_at <= $1::timestamptz + interval '1 day' THEN 2 ELSE 1 END::smallint,
			pe.email, pe.name, ap.starts_at, ap.place, ap.bring, ap.student_note
		FROM visa_appointments ap JOIN visas v ON v.id = ap.visa_id JOIN applications a ON a.id = v.application_id
		JOIN LATERAL (SELECT e.name, e.email FROM enquiries e WHERE e.person_key = a.person_key AND e.email <> '' ORDER BY e.created_at DESC, e.id DESC LIMIT 1) pe ON true
		WHERE ap.status = 'booked' AND ap.starts_at > $1 AND ap.starts_at <= $1::timestamptz + interval '3 days'
			AND a.stage NOT IN ('withdrawn', 'visa_refused')
			AND (ap.reminders & (CASE WHEN ap.starts_at <= $1::timestamptz + interval '1 day' THEN 2 ELSE 1 END)) = 0`, now)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var r VisaReminder
		if err := rows.Scan(&r.ID, &r.Kind, &r.Bit, &r.Email, &r.Name, &r.StartsAt, &r.Place, &r.Bring, &r.Text); err != nil {
			rows.Close()
			return nil, err
		}
		out = append(out, r)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	rows, err = p.pool.Query(ctx, `SELECT r.id, 'request',
			CASE WHEN r.due_on <= ($1::timestamptz AT TIME ZONE 'Asia/Kathmandu')::date + 2 THEN 2 ELSE 1 END::smallint,
			pe.email, pe.name, to_char(r.due_on, 'YYYY-MM-DD'), r.student_text,
			COALESCE((SELECT array_agg(t.name ORDER BY t.sort) FROM visa_request_documents rd JOIN document_types t ON t.id = rd.type_id
				WHERE rd.request_id = r.id), '{}')
		FROM visa_requests r JOIN visas v ON v.id = r.visa_id JOIN applications a ON a.id = v.application_id
		JOIN LATERAL (SELECT e.name, e.email FROM enquiries e WHERE e.person_key = a.person_key AND e.email <> '' ORDER BY e.created_at DESC, e.id DESC LIMIT 1) pe ON true
		WHERE r.status = 'open' AND r.due_on >= ($1::timestamptz AT TIME ZONE 'Asia/Kathmandu')::date
			AND r.due_on <= ($1::timestamptz AT TIME ZONE 'Asia/Kathmandu')::date + 5
			AND (r.reminders & (CASE WHEN r.due_on <= ($1::timestamptz AT TIME ZONE 'Asia/Kathmandu')::date + 2 THEN 2 ELSE 1 END)) = 0`, now)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var r VisaReminder
		if err := rows.Scan(&r.ID, &r.Kind, &r.Bit, &r.Email, &r.Name, &r.DueOn, &r.Text, &r.Docs); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// MarkVisaReminded records a sent reminder. A later reminder also counts as the
// earlier one, so a booking made 2 days ahead gets only the 1-day email.
func (p *Postgres) MarkVisaReminded(ctx context.Context, r VisaReminder) error {
	table := "visa_appointments"
	if r.Kind == "request" {
		table = "visa_requests"
	}
	bits := r.Bit
	if bits == 2 {
		bits = 3
	}
	_, err := p.pool.Exec(ctx, fmt.Sprintf(`UPDATE %s SET reminders = reminders | $2 WHERE id = $1`, table), r.ID, bits)
	return err
}

type VisaDigest struct {
	Email string
	Name  string
	Items []string
}

// VisaDigests lists, per owner, today's appointments, missed ones and requests
// due within 7 days or overdue.
func (p *Postgres) VisaDigests(ctx context.Context) ([]VisaDigest, error) {
	rows, err := p.pool.Query(ctx, `
		SELECT u.email, u.name, array_agg(item ORDER BY sort_at)
		FROM (
			SELECT a.owner_id, ap.starts_at AS sort_at,
				CASE WHEN ap.starts_at < now() - interval '12 hours' THEN 'Missed? ' ELSE 'Today ' END
				|| to_char(ap.starts_at AT TIME ZONE 'Asia/Kathmandu', 'HH24:MI') || ': ' || COALESCE(pe.name, 'Someone') || ', ' || ap.kind AS item
			FROM visa_appointments ap JOIN visas v ON v.id = ap.visa_id JOIN applications a ON a.id = v.application_id`+visaPersonName+`
			WHERE ap.status = 'booked' AND ((ap.starts_at AT TIME ZONE 'Asia/Kathmandu')::date = `+nepalToday+`
				OR (ap.starts_at < now() - interval '12 hours' AND ap.starts_at > now() - interval '14 days'))
			UNION ALL
			SELECT a.owner_id, r.due_on::timestamptz, 'Request due ' || to_char(r.due_on, 'DD Mon') || ': ' || COALESCE(pe.name, 'Someone') || ', ' || r.summary
			FROM visa_requests r JOIN visas v ON v.id = r.visa_id JOIN applications a ON a.id = v.application_id`+visaPersonName+`
			WHERE r.status = 'open' AND r.due_on <= `+nepalToday+` + 7
		) x JOIN admin_users u ON u.id = x.owner_id
		GROUP BY u.email, u.name`)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[VisaDigest])
}

// RefusalRecipients returns the emails of Managers (and full admins) plus the
// application's owner, for the refusal alert.
func (p *Postgres) RefusalRecipients(ctx context.Context, appID int64) ([]string, error) {
	rows, err := p.pool.Query(ctx, `SELECT DISTINCT u.email FROM admin_users u JOIN admin_roles r ON r.id = u.role_id
		WHERE r.name = 'Manager' OR '*' = ANY (r.permissions)
			OR u.id = (SELECT owner_id FROM applications WHERE id = $1)`, appID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[string])
}
