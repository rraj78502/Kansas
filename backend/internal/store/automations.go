package store

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

// Automations: "when this happens, do that". See docs/plans/automations.md.

var AutomationTriggers = []string{"new_enquiry", "stage"}

type AutomationConditions struct {
	Sources   []string `json:"sources"`   // new_enquiry: empty = any source
	FormID    int64    `json:"formId"`    // new_enquiry: 0 = any form
	Countries []string `json:"countries"` // empty = any country
	Stages    []string `json:"stages"`    // stage: at least one
}

type AutomationStep struct {
	Type string `json:"type"` // assign | task | message
	// assign: one person, or several in turn.
	StaffIDs []int64 `json:"staffIds,omitempty"`
	// task
	Title      string `json:"title,omitempty"`
	Kind       string `json:"kind,omitempty"`
	Priority   string `json:"priority,omitempty"`
	DueDays    int    `json:"dueDays,omitempty"`
	AssigneeID int64  `json:"assigneeId,omitempty"` // 0 = the owner
	// message
	TemplateID int64 `json:"templateId,omitempty"`
}

type Automation struct {
	ID          int64                `json:"id"`
	Name        string               `json:"name"`
	Trigger     string               `json:"trigger"`
	Conditions  AutomationConditions `json:"conditions"`
	Steps       []AutomationStep     `json:"steps"`
	Enabled     bool                 `json:"enabled"`
	ActiveSince *time.Time           `json:"activeSince"`
	UpdatedBy   string               `json:"updatedBy"`
	UpdatedAt   time.Time            `json:"updatedAt"`
	Runs30      int                  `json:"runs30"`
	Problems30  int                  `json:"problems30"`
	LastRun     *time.Time           `json:"lastRun"`
}

type RunStep struct {
	Type    string `json:"type"`
	Outcome string `json:"outcome"` // done | skipped | failed
	Note    string `json:"note"`
}

type AutomationRun struct {
	ID            int64     `json:"id"`
	EnquiryID     *int64    `json:"enquiryId"`
	ApplicationID *int64    `json:"applicationId"`
	PersonName    string    `json:"personName"`
	Status        string    `json:"status"`
	Steps         []RunStep `json:"steps"`
	CreatedAt     time.Time `json:"createdAt"`
}

// AutomationMatch is one record a rule still has to handle.
type AutomationMatch struct {
	EnquiryID     int64
	ApplicationID int64
	Stage         string
}

type AutomationStore interface {
	ListAutomations(ctx context.Context) ([]Automation, error)
	GetAutomation(ctx context.Context, id int64) (Automation, error)
	SaveAutomation(ctx context.Context, a Automation, by int64) (Automation, error)
	SetAutomationEnabled(ctx context.Context, id int64, on bool, by int64) (Automation, error)
	DeleteAutomation(ctx context.Context, id int64) error
	AutomationRuns(ctx context.Context, id int64, limit int) ([]AutomationRun, error)
	AutomationWouldRun(ctx context.Context, trigger string, c AutomationConditions) (int, error)
	PendingAutomationMatches(ctx context.Context, a Automation, limit int) ([]AutomationMatch, error)
	StartAutomationRun(ctx context.Context, automationID int64, m AutomationMatch) (int64, bool, error)
	FinishAutomationRun(ctx context.Context, runID int64, status string, steps []RunStep) error
	NextAutomationTurn(ctx context.Context, id int64) (int, error)
	EnquiryOwner(ctx context.Context, enquiryID int64) (*int64, error)
	AssignEnquiry(ctx context.Context, enquiryID, staffID int64) (int, error)
	AssignApplication(ctx context.Context, appID, staffID int64) (bool, error)
	TemplateSentSince(ctx context.Context, templateID int64, to string, since time.Time) (bool, error)
}

const automationCols = `a.id, a.name, a.trigger, a.conditions, a.steps, a.enabled, a.active_since, COALESCE(u.name, ''), a.updated_at,
	(SELECT count(*) FROM automation_runs r WHERE r.automation_id = a.id AND r.created_at > now() - interval '30 days'),
	(SELECT count(*) FROM automation_runs r WHERE r.automation_id = a.id AND r.created_at > now() - interval '30 days' AND r.status IN ('partly', 'failed')),
	(SELECT max(r.created_at) FROM automation_runs r WHERE r.automation_id = a.id)`
const automationFrom = ` FROM automations a LEFT JOIN admin_users u ON u.id = a.updated_by `

func scanAutomation(row pgx.Row) (Automation, error) {
	var a Automation
	err := row.Scan(&a.ID, &a.Name, &a.Trigger, &a.Conditions, &a.Steps, &a.Enabled, &a.ActiveSince, &a.UpdatedBy, &a.UpdatedAt,
		&a.Runs30, &a.Problems30, &a.LastRun)
	if errors.Is(err, pgx.ErrNoRows) {
		return a, ErrNotFound
	}
	if a.Steps == nil {
		a.Steps = []AutomationStep{}
	}
	return a, err
}

func (p *Postgres) ListAutomations(ctx context.Context) ([]Automation, error) {
	rows, err := p.pool.Query(ctx, `SELECT `+automationCols+automationFrom+`ORDER BY a.enabled DESC, lower(a.name), a.id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Automation{}
	for rows.Next() {
		a, err := scanAutomation(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

func (p *Postgres) GetAutomation(ctx context.Context, id int64) (Automation, error) {
	return scanAutomation(p.pool.QueryRow(ctx, `SELECT `+automationCols+automationFrom+`WHERE a.id = $1`, id))
}

// SaveAutomation creates (ID 0, switched off) or edits a rule. Editing doesn't
// change whether it is on or since when.
func (p *Postgres) SaveAutomation(ctx context.Context, a Automation, by int64) (Automation, error) {
	var err error
	if a.ID == 0 {
		err = p.pool.QueryRow(ctx, `INSERT INTO automations (name, trigger, conditions, steps, created_by, updated_by)
			VALUES ($1, $2, $3, $4, NULLIF($5, 0), NULLIF($5, 0)) RETURNING id`, a.Name, a.Trigger, a.Conditions, a.Steps, by).Scan(&a.ID)
	} else {
		var tag interface{ RowsAffected() int64 }
		tag, err = p.pool.Exec(ctx, `UPDATE automations SET name = $2, trigger = $3, conditions = $4, steps = $5,
			updated_by = NULLIF($6, 0), updated_at = now() WHERE id = $1`, a.ID, a.Name, a.Trigger, a.Conditions, a.Steps, by)
		if err == nil && tag.RowsAffected() == 0 {
			return a, ErrNotFound
		}
	}
	if err != nil {
		return a, err
	}
	return p.GetAutomation(ctx, a.ID)
}

// SetAutomationEnabled switches a rule on (from now on) or off.
func (p *Postgres) SetAutomationEnabled(ctx context.Context, id int64, on bool, by int64) (Automation, error) {
	tag, err := p.pool.Exec(ctx, `UPDATE automations SET
			active_since = CASE WHEN $2 AND NOT enabled THEN now() ELSE active_since END,
			enabled = $2, updated_by = NULLIF($3, 0), updated_at = now()
		WHERE id = $1`, id, on, by)
	if err != nil {
		return Automation{}, err
	}
	if tag.RowsAffected() == 0 {
		return Automation{}, ErrNotFound
	}
	return p.GetAutomation(ctx, id)
}

func (p *Postgres) DeleteAutomation(ctx context.Context, id int64) error {
	tag, err := p.pool.Exec(ctx, `DELETE FROM automations WHERE id = $1`, id)
	if err == nil && tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return err
}

func (p *Postgres) AutomationRuns(ctx context.Context, id int64, limit int) ([]AutomationRun, error) {
	rows, err := p.pool.Query(ctx, `
		SELECT r.id, r.enquiry_id, r.application_id,
		       COALESCE((SELECT e.name FROM enquiries e WHERE e.id = r.enquiry_id),
		                (SELECT e.name FROM applications ap JOIN enquiries e ON e.person_key = ap.person_key
		                  WHERE ap.id = r.application_id ORDER BY e.created_at DESC LIMIT 1), ''),
		       r.status, r.steps, r.created_at
		  FROM automation_runs r WHERE r.automation_id = $1 ORDER BY r.created_at DESC, r.id DESC LIMIT $2`, id, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []AutomationRun{}
	for rows.Next() {
		var r AutomationRun
		if err := rows.Scan(&r.ID, &r.EnquiryID, &r.ApplicationID, &r.PersonName, &r.Status, &r.Steps, &r.CreatedAt); err != nil {
			return nil, err
		}
		if r.Steps == nil {
			r.Steps = []RunStep{}
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

func lowerAll(list []string) []string {
	out := make([]string, 0, len(list))
	for _, s := range list {
		out = append(out, strings.ToLower(strings.TrimSpace(s)))
	}
	return out
}

// matchSQL returns the query for records a rule matches, with created/at
// after $1 and before $2. $3.. are the conditions. extra is added to the WHERE.
func matchSQL(trigger, extra string) string {
	if trigger == "stage" {
		return `SELECT DISTINCT ON (ap.id) 0::bigint, ap.id, ev.new_value
			  FROM application_events ev JOIN applications ap ON ap.id = ev.application_id
			 WHERE ev.field = 'stage' AND ev.at > $1 AND ev.at <= $2
			   AND ev.new_value = ANY ($3::text[])
			   AND (cardinality($4::text[]) = 0 OR kansas_country(ap.country) IN (SELECT kansas_country(x) FROM unnest($4::text[]) x))
			   ` + extra + `
			 ORDER BY ap.id, ev.id`
	}
	return `SELECT e.id, 0::bigint, ''
		  FROM enquiries e
		 WHERE e.created_at > $1 AND e.created_at <= $2
		   AND (cardinality($3::text[]) = 0 OR e.source = ANY ($3::text[]))
		   AND (cardinality($4::text[]) = 0 OR kansas_country(e.country) IN (SELECT kansas_country(x) FROM unnest($4::text[]) x))
		   AND ($5::bigint = 0 OR e.form_id = $5)
		   ` + extra + `
		 ORDER BY e.id`
}

func matchArgs(trigger string, c AutomationConditions, from, to time.Time) []any {
	countries := lowerAll(c.Countries)
	if trigger == "stage" {
		stages := c.Stages
		if stages == nil {
			stages = []string{}
		}
		return []any{from, to, stages, countries}
	}
	sources := c.Sources
	if sources == nil {
		sources = []string{}
	}
	return []any{from, to, sources, countries, c.FormID}
}

// AutomationWouldRun counts the records the conditions match in the last 30 days.
func (p *Postgres) AutomationWouldRun(ctx context.Context, trigger string, c AutomationConditions) (int, error) {
	var n int
	now := time.Now()
	err := p.pool.QueryRow(ctx, `SELECT count(*) FROM (`+matchSQL(trigger, "")+`) m`,
		matchArgs(trigger, c, now.Add(-30*24*time.Hour), now)...).Scan(&n)
	return n, err
}

// PendingAutomationMatches lists records an enabled rule matches and hasn't
// handled: saved since it was switched on, within two days, and more than 5
// seconds ago (so what is saved alongside them exists).
func (p *Postgres) PendingAutomationMatches(ctx context.Context, a Automation, limit int) ([]AutomationMatch, error) {
	if !a.Enabled || a.ActiveSince == nil {
		return nil, nil
	}
	now := time.Now()
	from := now.Add(-48 * time.Hour)
	if a.ActiveSince.After(from) {
		from = *a.ActiveSince
	}
	args := matchArgs(a.Trigger, a.Conditions, from, now.Add(-5*time.Second))
	n := len(args)
	args = append(args, a.ID)
	subject := `'enquiry:' || e.id`
	if a.Trigger == "stage" {
		subject = `'application:' || ap.id`
	}
	extra := `AND NOT EXISTS (SELECT 1 FROM automation_runs r WHERE r.automation_id = $` + strconv.Itoa(n+1) + ` AND r.subject = ` + subject + `)`
	rows, err := p.pool.Query(ctx, matchSQL(a.Trigger, extra)+` LIMIT `+strconv.Itoa(limit), args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []AutomationMatch
	for rows.Next() {
		var m AutomationMatch
		if err := rows.Scan(&m.EnquiryID, &m.ApplicationID, &m.Stage); err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

// StartAutomationRun claims a record for a rule; false if it was already handled.
func (p *Postgres) StartAutomationRun(ctx context.Context, automationID int64, m AutomationMatch) (int64, bool, error) {
	subject := "enquiry:" + strconv.FormatInt(m.EnquiryID, 10)
	var enq, app *int64
	if m.ApplicationID > 0 {
		subject, app = "application:"+strconv.FormatInt(m.ApplicationID, 10), &m.ApplicationID
	} else {
		enq = &m.EnquiryID
	}
	var id int64
	err := p.pool.QueryRow(ctx, `INSERT INTO automation_runs (automation_id, enquiry_id, application_id, subject)
		VALUES ($1, $2, $3, $4) ON CONFLICT (automation_id, subject) DO NOTHING RETURNING id`, automationID, enq, app, subject).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, false, nil
	}
	return id, err == nil, err
}

func (p *Postgres) FinishAutomationRun(ctx context.Context, runID int64, status string, steps []RunStep) error {
	_, err := p.pool.Exec(ctx, `UPDATE automation_runs SET status = $2, steps = $3 WHERE id = $1`, runID, status, steps)
	return err
}

// NextAutomationTurn returns a counter that goes up by one each call, for "in turn".
func (p *Postgres) NextAutomationTurn(ctx context.Context, id int64) (int, error) {
	var n int
	err := p.pool.QueryRow(ctx, `UPDATE automations SET turn = turn + 1 WHERE id = $1 RETURNING turn - 1`, id).Scan(&n)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, ErrNotFound
	}
	return n, err
}

// EnquiryOwner is the owner of the interest the enquiry made, else of the
// person's most recently changed owned interest; nil if nobody.
func (p *Postgres) EnquiryOwner(ctx context.Context, enquiryID int64) (*int64, error) {
	var owner *int64
	err := p.pool.QueryRow(ctx, `
		SELECT i.owner_id FROM lead_interests i JOIN enquiries e ON e.id = $1
		 WHERE i.owner_id IS NOT NULL AND (i.enquiry_id = e.id OR (e.person_key <> '' AND i.person_key = e.person_key))
		 ORDER BY (i.enquiry_id = e.id) DESC, i.updated_at DESC LIMIT 1`, enquiryID).Scan(&owner)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	return owner, err
}

// AssignEnquiry gives the enquiry's open interests without an owner to staffID:
// the one it made, or else the person's others. Returns how many changed.
func (p *Postgres) AssignEnquiry(ctx context.Context, enquiryID, staffID int64) (int, error) {
	tx, err := p.pool.Begin(ctx)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback(ctx) //nolint:errcheck
	var name string
	if err := tx.QueryRow(ctx, `SELECT name FROM admin_users WHERE id = $1`, staffID).Scan(&name); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return 0, &FieldError{Field: "staffIds", Msg: "That staff member no longer exists."}
		}
		return 0, err
	}
	rows, err := tx.Query(ctx, `
		WITH mine AS (SELECT i.id FROM lead_interests i WHERE i.enquiry_id = $1 AND i.status NOT IN ('converted', 'dropped')),
		     person AS (SELECT i.id FROM lead_interests i JOIN enquiries e ON e.id = $1
		                 WHERE e.person_key <> '' AND i.person_key = e.person_key AND i.status NOT IN ('converted', 'dropped'))
		UPDATE lead_interests SET owner_id = $2, updated_at = now()
		 WHERE owner_id IS NULL AND id IN (SELECT id FROM mine UNION ALL SELECT id FROM person WHERE NOT EXISTS (SELECT 1 FROM mine))
		RETURNING id`, enquiryID, staffID)
	if err != nil {
		return 0, err
	}
	var ids []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return 0, err
		}
		ids = append(ids, id)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return 0, err
	}
	for _, id := range ids {
		if err := logEvents(ctx, tx, "lead_interest_events", "interest_id", id, 0, [][3]string{{"owner", "", name + " (automation)"}}); err != nil {
			return 0, err
		}
	}
	return len(ids), tx.Commit(ctx)
}

// AssignApplication sets the owner if the application has none; false if it had one.
func (p *Postgres) AssignApplication(ctx context.Context, appID, staffID int64) (bool, error) {
	tx, err := p.pool.Begin(ctx)
	if err != nil {
		return false, err
	}
	defer tx.Rollback(ctx) //nolint:errcheck
	var name string
	if err := tx.QueryRow(ctx, `SELECT name FROM admin_users WHERE id = $1`, staffID).Scan(&name); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return false, &FieldError{Field: "staffIds", Msg: "That staff member no longer exists."}
		}
		return false, err
	}
	tag, err := tx.Exec(ctx, `UPDATE applications SET owner_id = $2, updated_at = now() WHERE id = $1 AND owner_id IS NULL`, appID, staffID)
	if err != nil || tag.RowsAffected() == 0 {
		return false, err
	}
	if err := logEvents(ctx, tx, "application_events", "application_id", appID, 0, [][3]string{{"owner", "", name + " (automation)"}}); err != nil {
		return false, err
	}
	return true, tx.Commit(ctx)
}

// TemplateSentSince is true if the template went (or is waiting to go) to the address since then.
func (p *Postgres) TemplateSentSince(ctx context.Context, templateID int64, to string, since time.Time) (bool, error) {
	var ok bool
	err := p.pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM messages WHERE template_id = $1 AND lower(to_addr) = lower($2)
		AND created_at > $3 AND status IN ('queued', 'sending', 'sent'))`, templateID, to, since).Scan(&ok)
	return ok, err
}
