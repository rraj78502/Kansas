package store

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

// Tasks: staff to-dos. See docs/plans/tasks.md.

var (
	TaskKinds      = []string{"todo", "call", "email", "meeting", "document", "payment"}
	TaskPriorities = []string{"low", "normal", "high"}
	TaskRepeats    = []string{"", "daily", "weekly", "monthly"}
)

type TaskComment struct {
	ID        int64     `json:"id"`
	Body      string    `json:"body"`
	Author    string    `json:"author"`
	AuthorID  *int64    `json:"authorId"`
	CreatedAt time.Time `json:"createdAt"`
}

type Task struct {
	ID            int64         `json:"id"`
	Title         string        `json:"title"`
	Details       string        `json:"details"`
	Kind          string        `json:"kind"`
	Priority      string        `json:"priority"`
	Status        string        `json:"status"`
	PersonKey     string        `json:"-"`
	PersonName    string        `json:"personName"`
	EnquiryID     *int64        `json:"enquiryId"`
	ApplicationID *int64        `json:"applicationId"`
	Application   string        `json:"application"` // university · course
	AssigneeID    *int64        `json:"assigneeId"`
	AssigneeName  string        `json:"assigneeName"`
	DueOn         *string       `json:"dueOn"`
	DueTime       *string       `json:"dueTime"`
	Repeat        string        `json:"repeat"`
	DoneAt        *time.Time    `json:"doneAt"`
	DoneBy        string        `json:"doneBy"`
	NextTaskID    *int64        `json:"nextTaskId"`
	CreatedByID   *int64        `json:"createdById"`
	CreatedBy     string        `json:"createdBy"`
	CreatedAt     time.Time     `json:"createdAt"`
	UpdatedAt     time.Time     `json:"updatedAt"`
	Overdue       bool          `json:"overdue"`
	CommentCount  int           `json:"commentCount"`
	Comments      []TaskComment `json:"comments,omitempty"`
}

const taskCols = `t.id, t.title, t.details, t.kind, t.priority, t.status, t.person_key, COALESCE(pe.name, ''), pe.id, t.application_id,
	COALESCE(NULLIF(concat_ws(' · ', NULLIF(a.university, ''), NULLIF(a.course, '')), ''), CASE WHEN a.id IS NOT NULL THEN 'Application' ELSE '' END),
	t.assignee_id, COALESCE(NULLIF(au.name, ''), au.email, ''), to_char(t.due_on, 'YYYY-MM-DD'), to_char(t.due_time, 'HH24:MI'), t.repeat,
	t.done_at, COALESCE(du.name, ''), t.next_task_id, t.created_by, COALESCE(cu.name, ''), t.created_at, t.updated_at,
	(t.status = 'open' AND t.due_on < ` + nepalToday + `) IS TRUE,
	(SELECT count(*)::int FROM task_comments c WHERE c.task_id = t.id)`

const taskFrom = ` FROM tasks t
	LEFT JOIN applications a ON a.id = t.application_id
	LEFT JOIN admin_users au ON au.id = t.assignee_id
	LEFT JOIN admin_users du ON du.id = t.done_by
	LEFT JOIN admin_users cu ON cu.id = t.created_by
	LEFT JOIN LATERAL (SELECT e.id, e.name FROM enquiries e WHERE t.person_key <> '' AND e.person_key = t.person_key
		ORDER BY e.created_at DESC, e.id DESC LIMIT 1) pe ON true `

func scanTask(row pgx.Row) (Task, error) {
	var t Task
	err := row.Scan(&t.ID, &t.Title, &t.Details, &t.Kind, &t.Priority, &t.Status, &t.PersonKey, &t.PersonName, &t.EnquiryID, &t.ApplicationID,
		&t.Application, &t.AssigneeID, &t.AssigneeName, &t.DueOn, &t.DueTime, &t.Repeat,
		&t.DoneAt, &t.DoneBy, &t.NextTaskID, &t.CreatedByID, &t.CreatedBy, &t.CreatedAt, &t.UpdatedAt, &t.Overdue, &t.CommentCount)
	if errors.Is(err, pgx.ErrNoRows) {
		return t, ErrNotFound
	}
	return t, err
}

type TaskFilter struct {
	Status        string // open (default), done, cancelled, all
	When          string // overdue, today, week, later, nodate
	AssigneeID    int64  // >0 one person, -1 unassigned
	VisibleTo     int64  // >0: only tasks assigned to or created by this user, or unassigned
	PersonKey     string
	ApplicationID int64
	Query         string
	Limit, Offset int
}

func (p *Postgres) ListTasks(ctx context.Context, f TaskFilter) ([]Task, int, error) {
	var w whereBuilder
	switch f.Status {
	case "", "open":
		w.add(`t.status = 'open'`)
	case "all":
	default:
		w.add(`t.status = ?`, f.Status)
	}
	switch f.When {
	case "overdue":
		w.add(`t.due_on < ` + nepalToday)
	case "today":
		w.add(`t.due_on = ` + nepalToday)
	case "week":
		w.add(`t.due_on > ` + nepalToday + ` AND t.due_on <= ` + nepalToday + ` + 7`)
	case "later":
		w.add(`t.due_on > ` + nepalToday + ` + 7`)
	case "nodate":
		w.add(`t.due_on IS NULL`)
	}
	switch {
	case f.AssigneeID > 0:
		w.add(`t.assignee_id = ?`, f.AssigneeID)
	case f.AssigneeID == -1:
		w.add(`t.assignee_id IS NULL`)
	}
	if f.VisibleTo > 0 {
		w.add(`(t.assignee_id = ? OR t.created_by = ? OR t.assignee_id IS NULL)`, f.VisibleTo, f.VisibleTo)
	}
	if f.PersonKey != "" {
		w.add(`(t.person_key = ? OR a.person_key = ?)`, f.PersonKey, f.PersonKey)
	}
	if f.ApplicationID > 0 {
		w.add(`t.application_id = ?`, f.ApplicationID)
	}
	if q := strings.TrimSpace(f.Query); q != "" {
		w.add(`(t.title ILIKE '%' || ? || '%' OR t.details ILIKE '%' || ? || '%' OR pe.name ILIKE '%' || ? || '%')`, q, q, q)
	}
	where, args := w.sql(), w.args
	var total int
	if err := p.pool.QueryRow(ctx, `SELECT count(*)`+taskFrom+where, args...).Scan(&total); err != nil {
		return nil, 0, err
	}
	if f.Limit <= 0 {
		f.Limit = 100
	}
	order := `t.due_on ASC NULLS LAST, t.due_time ASC NULLS LAST, CASE t.priority WHEN 'high' THEN 0 WHEN 'normal' THEN 1 ELSE 2 END, t.id`
	if f.Status == "done" || f.Status == "cancelled" || f.Status == "all" {
		order = `t.status = 'open' DESC, COALESCE(t.done_at, t.updated_at) DESC, t.id DESC`
	}
	args = append(args, f.Limit, f.Offset)
	rows, err := p.pool.Query(ctx, `SELECT `+taskCols+taskFrom+where+fmt.Sprintf(` ORDER BY %s LIMIT $%d OFFSET $%d`, order, len(args)-1, len(args)), args...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	out := []Task{}
	for rows.Next() {
		t, err := scanTask(rows)
		if err != nil {
			return nil, 0, err
		}
		out = append(out, t)
	}
	return out, total, rows.Err()
}

type TaskCounts struct {
	Overdue int `json:"overdue"`
	Today   int `json:"today"`
	Week    int `json:"week"`
	NoDate  int `json:"noDate"`
}

// MyTaskCounts counts a user's open tasks by when they are due.
func (p *Postgres) MyTaskCounts(ctx context.Context, userID int64) (TaskCounts, error) {
	var c TaskCounts
	err := p.pool.QueryRow(ctx, `SELECT
			count(*) FILTER (WHERE due_on < `+nepalToday+`)::int,
			count(*) FILTER (WHERE due_on = `+nepalToday+`)::int,
			count(*) FILTER (WHERE due_on > `+nepalToday+` AND due_on <= `+nepalToday+` + 7)::int,
			count(*) FILTER (WHERE due_on IS NULL)::int
		FROM tasks WHERE status = 'open' AND assignee_id = $1`, userID).Scan(&c.Overdue, &c.Today, &c.Week, &c.NoDate)
	return c, err
}

type TeamLoad struct {
	UserID  *int64 `json:"userId"`
	Name    string `json:"name"`
	Open    int    `json:"open"`
	Overdue int    `json:"overdue"`
	Today   int    `json:"today"`
	Done7   int    `json:"done7"`
}

// TeamTaskLoad is open, overdue and recently done tasks per staff member (and unassigned).
func (p *Postgres) TeamTaskLoad(ctx context.Context) ([]TeamLoad, error) {
	rows, err := p.pool.Query(ctx, `SELECT t.assignee_id, COALESCE(NULLIF(u.name, ''), u.email, 'Nobody yet'),
			count(*) FILTER (WHERE t.status = 'open')::int,
			count(*) FILTER (WHERE t.status = 'open' AND t.due_on < `+nepalToday+`)::int,
			count(*) FILTER (WHERE t.status = 'open' AND t.due_on = `+nepalToday+`)::int,
			count(*) FILTER (WHERE t.status = 'done' AND t.done_at > now() - interval '7 days')::int
		FROM tasks t LEFT JOIN admin_users u ON u.id = t.assignee_id
		WHERE t.status = 'open' OR (t.status = 'done' AND t.done_at > now() - interval '7 days')
		GROUP BY 1, 2 ORDER BY 4 DESC, 3 DESC, 2`)
	if err != nil {
		return nil, err
	}
	out, err := pgx.CollectRows(rows, pgx.RowToStructByPos[TeamLoad])
	if out == nil {
		out = []TeamLoad{}
	}
	return out, err
}

func (p *Postgres) GetTask(ctx context.Context, id int64) (Task, error) {
	t, err := scanTask(p.pool.QueryRow(ctx, `SELECT `+taskCols+taskFrom+`WHERE t.id = $1`, id))
	if err != nil {
		return t, err
	}
	rows, err := p.pool.Query(ctx, `SELECT c.id, c.body, COALESCE(NULLIF(u.name, ''), u.email, ''), c.author_id, c.created_at
		FROM task_comments c LEFT JOIN admin_users u ON u.id = c.author_id WHERE c.task_id = $1 ORDER BY c.created_at, c.id`, id)
	if err != nil {
		return t, err
	}
	t.Comments, err = pgx.CollectRows(rows, pgx.RowToStructByPos[TaskComment])
	if t.Comments == nil {
		t.Comments = []TaskComment{}
	}
	return t, err
}

func (p *Postgres) TaskEvents(ctx context.Context, id int64) ([]Event, error) {
	return p.events(ctx, "task_events", "task_id", id)
}

// TaskLink resolves what a new task is about: an enquiry (its person) or an application.
type TaskLink struct {
	EnquiryID     int64
	ApplicationID int64
}

func (p *Postgres) resolveTaskLink(ctx context.Context, q pgx.Tx, l TaskLink) (string, *int64, error) {
	if l.ApplicationID > 0 {
		var key string
		if err := q.QueryRow(ctx, `SELECT person_key FROM applications WHERE id = $1`, l.ApplicationID).Scan(&key); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return "", nil, &FieldError{Field: "applicationId", Msg: "Unknown application."}
			}
			return "", nil, err
		}
		id := l.ApplicationID
		return key, &id, nil
	}
	if l.EnquiryID > 0 {
		var key string
		if err := q.QueryRow(ctx, `SELECT person_key FROM enquiries WHERE id = $1`, l.EnquiryID).Scan(&key); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return "", nil, &FieldError{Field: "enquiryId", Msg: "Unknown enquiry."}
			}
			return "", nil, err
		}
		return key, nil, nil
	}
	return "", nil, nil
}

func (p *Postgres) CreateTask(ctx context.Context, t *Task, link TaskLink, by int64) error {
	tx, err := p.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx) //nolint:errcheck
	if t.PersonKey, t.ApplicationID, err = p.resolveTaskLink(ctx, tx, link); err != nil {
		return err
	}
	err = tx.QueryRow(ctx, `INSERT INTO tasks (title, details, kind, priority, person_key, application_id, assignee_id, due_on, due_time, repeat, created_by)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9::time, $10, NULLIF($11, 0)) RETURNING id`,
		t.Title, t.Details, t.Kind, t.Priority, t.PersonKey, t.ApplicationID, t.AssigneeID, dateOrNil(t.DueOn), timeOrNil(t.DueTime), t.Repeat, by).Scan(&t.ID)
	if err != nil {
		if isFK(err) {
			return &FieldError{Field: "assigneeId", Msg: "Unknown staff member."}
		}
		return err
	}
	if err := logEvents(ctx, tx, "task_events", "task_id", t.ID, by, [][3]string{{"task", "", "created"}}); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func timeOrNil(s *string) any {
	if s == nil || *s == "" {
		return nil
	}
	return *s
}

type TaskUpdate struct {
	Title, Details, Kind, Priority, Repeat *string
	AssigneeID                             *int64 // 0 = nobody
	DueOn, DueTime                         *string
}

// UpdateTask changes an open task's fields and records what changed.
func (p *Postgres) UpdateTask(ctx context.Context, id int64, u TaskUpdate, by int64) (Task, Task, error) {
	before, err := p.GetTask(ctx, id)
	if err != nil {
		return before, before, err
	}
	tx, err := p.pool.Begin(ctx)
	if err != nil {
		return before, before, err
	}
	defer tx.Rollback(ctx) //nolint:errcheck
	var assignee any = "keep"
	if u.AssigneeID != nil {
		assignee = nil
		if *u.AssigneeID > 0 {
			assignee = *u.AssigneeID
		}
	}
	dueOn, dueTime := before.DueOn, before.DueTime
	if u.DueOn != nil {
		dueOn = u.DueOn
		if *u.DueOn == "" {
			dueTime = nil
		}
	}
	if u.DueTime != nil {
		dueTime = u.DueTime
	}
	repeat := before.Repeat
	if u.Repeat != nil {
		repeat = *u.Repeat
	}
	if (dueOn == nil || *dueOn == "") && (repeat != "" || (dueTime != nil && *dueTime != "")) {
		return before, before, &FieldError{Field: "dueOn", Msg: "A time or a repeat needs a due date."}
	}
	_, err = tx.Exec(ctx, `UPDATE tasks SET title = COALESCE($2, title), details = COALESCE($3, details), kind = COALESCE($4, kind),
			priority = COALESCE($5, priority), repeat = $6,
			assignee_id = CASE WHEN $7::text = 'keep' THEN assignee_id ELSE $8::bigint END,
			due_on = $9, due_time = $10::time, reminded_on = CASE WHEN due_on IS DISTINCT FROM $9::date THEN NULL ELSE reminded_on END,
			updated_at = now() WHERE id = $1`,
		id, u.Title, u.Details, u.Kind, u.Priority, repeat, keepFlag(assignee), numOrNil(assignee), dateOrNil(dueOn), timeOrNil(dueTime))
	if err != nil {
		if isFK(err) {
			return before, before, &FieldError{Field: "assigneeId", Msg: "Unknown staff member."}
		}
		return before, before, err
	}
	if err := tx.Commit(ctx); err != nil {
		return before, before, err
	}
	after, err := p.GetTask(ctx, id)
	if err != nil {
		return before, after, err
	}
	d := func(s *string) string {
		if s == nil {
			return ""
		}
		return *s
	}
	changes := [][3]string{
		{"title", before.Title, after.Title}, {"type", before.Kind, after.Kind}, {"priority", before.Priority, after.Priority},
		{"assigned to", before.AssigneeName, after.AssigneeName}, {"due", strings.TrimSpace(d(before.DueOn) + " " + d(before.DueTime)),
			strings.TrimSpace(d(after.DueOn) + " " + d(after.DueTime))}, {"repeats", before.Repeat, after.Repeat},
	}
	if before.Details != after.Details {
		changes = append(changes, [3]string{"details", "", "edited"})
	}
	tx2, err := p.pool.Begin(ctx)
	if err != nil {
		return before, after, err
	}
	defer tx2.Rollback(ctx) //nolint:errcheck
	if err := logEvents(ctx, tx2, "task_events", "task_id", id, by, changes); err != nil {
		return before, after, err
	}
	return before, after, tx2.Commit(ctx)
}

// nextDue moves a date on by a repeat, keeping month-end sensible.
func nextDue(day, repeat string) (string, error) {
	t, err := time.Parse("2006-01-02", day)
	if err != nil {
		return "", err
	}
	switch repeat {
	case "daily":
		t = t.AddDate(0, 0, 1)
	case "weekly":
		t = t.AddDate(0, 0, 7)
	case "monthly":
		n := t.AddDate(0, 1, 0)
		if n.Day() != t.Day() { // 31 Jan → 28/29 Feb, not 2/3 Mar
			n = n.AddDate(0, 0, -n.Day())
		}
		t = n
	}
	return t.Format("2006-01-02"), nil
}

// SetTaskStatus marks a task done, cancelled or open again. Finishing a
// repeating task creates the next one (once).
func (p *Postgres) SetTaskStatus(ctx context.Context, id int64, status string, by int64, today string) (*int64, error) {
	tx, err := p.pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx) //nolint:errcheck
	var old, repeat string
	var due *string
	var next *int64
	if err := tx.QueryRow(ctx, `SELECT status, repeat, to_char(due_on, 'YYYY-MM-DD'), next_task_id FROM tasks WHERE id = $1 FOR UPDATE`, id).
		Scan(&old, &repeat, &due, &next); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	if old == status {
		return next, nil
	}
	if _, err := tx.Exec(ctx, `UPDATE tasks SET status = $2,
			done_at = CASE WHEN $2 = 'done' THEN now() END, done_by = CASE WHEN $2 = 'done' THEN NULLIF($3, 0) END, updated_at = now()
		WHERE id = $1`, id, status, by); err != nil {
		return nil, err
	}
	changes := [][3]string{{"status", old, status}}
	if status == "done" && repeat != "" && due != nil && next == nil {
		nd, err := nextDue(*due, repeat)
		if err != nil {
			return nil, err
		}
		for nd < today { // a late finish doesn't create tasks already overdue
			if nd, err = nextDue(nd, repeat); err != nil {
				return nil, err
			}
		}
		var nid int64
		if err := tx.QueryRow(ctx, `INSERT INTO tasks (title, details, kind, priority, person_key, application_id, assignee_id, due_on, due_time, repeat, created_by)
			SELECT title, details, kind, priority, person_key, application_id, assignee_id, $2, due_time, repeat, created_by FROM tasks WHERE id = $1
			RETURNING id`, id, nd).Scan(&nid); err != nil {
			return nil, err
		}
		if _, err := tx.Exec(ctx, `UPDATE tasks SET next_task_id = $2 WHERE id = $1`, id, nid); err != nil {
			return nil, err
		}
		if err := logEvents(ctx, tx, "task_events", "task_id", nid, by, [][3]string{{"task", "", fmt.Sprintf("repeated from #%d", id)}}); err != nil {
			return nil, err
		}
		changes = append(changes, [3]string{"next", "", nd})
		next = &nid
	}
	if err := logEvents(ctx, tx, "task_events", "task_id", id, by, changes); err != nil {
		return nil, err
	}
	return next, tx.Commit(ctx)
}

func (p *Postgres) AddTaskComment(ctx context.Context, taskID int64, body string, by int64) error {
	_, err := p.pool.Exec(ctx, `INSERT INTO task_comments (task_id, body, author_id) VALUES ($1, $2, NULLIF($3, 0))`, taskID, body, by)
	if isFK(err) {
		return ErrNotFound
	}
	if err == nil {
		_, err = p.pool.Exec(ctx, `UPDATE tasks SET updated_at = now() WHERE id = $1`, taskID)
	}
	return err
}

// DeleteTaskComment removes a comment written by the user (or anyone's, when any is true).
func (p *Postgres) DeleteTaskComment(ctx context.Context, taskID, commentID, by int64, anyAuthor bool) error {
	tag, err := p.pool.Exec(ctx, `DELETE FROM task_comments WHERE id = $1 AND task_id = $2 AND ($4 OR author_id = $3)`, commentID, taskID, by, anyAuthor)
	if err == nil && tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return err
}

type FollowUp struct {
	InterestID int64  `json:"interestId"`
	EnquiryID  *int64 `json:"enquiryId"`
	PersonName string `json:"personName"`
	Service    string `json:"service"`
	Country    string `json:"country"`
	Status     string `json:"status"`
	NextFollow string `json:"nextFollowUp"`
	Overdue    bool   `json:"overdue"`
}

// FollowUpsDue lists open interests owned by the user with a follow-up date in the next `days` days (or overdue).
func (p *Postgres) FollowUpsDue(ctx context.Context, ownerID int64, days int) ([]FollowUp, error) {
	rows, err := p.pool.Query(ctx, `SELECT i.id, pe.id, COALESCE(pe.name, 'Someone'), COALESCE(s.name, ''), i.country, i.status,
			to_char(i.next_follow_up, 'YYYY-MM-DD'), i.next_follow_up < `+nepalToday+`
		FROM lead_interests i LEFT JOIN services s ON s.id = i.service_id
		LEFT JOIN LATERAL (SELECT e.id, e.name FROM enquiries e WHERE e.person_key = i.person_key ORDER BY e.created_at DESC LIMIT 1) pe ON true
		WHERE i.owner_id = $1 AND i.status IN ('interested', 'discussed', 'quoted', 'on_hold')
		  AND i.next_follow_up <= `+nepalToday+` + $2::int
		ORDER BY i.next_follow_up, i.id LIMIT 50`, ownerID, days)
	if err != nil {
		return nil, err
	}
	out, err := pgx.CollectRows(rows, pgx.RowToStructByPos[FollowUp])
	if out == nil {
		out = []FollowUp{}
	}
	return out, err
}

type TaskDigest struct {
	UserID int64
	Email  string
	Name   string
	Tasks  []Task
}

// TaskDigests groups every open task due today or earlier by its assignee.
func (p *Postgres) TaskDigests(ctx context.Context) ([]TaskDigest, error) {
	rows, err := p.pool.Query(ctx, `SELECT `+taskCols+`, au.email`+taskFrom+`
		WHERE t.status = 'open' AND t.assignee_id IS NOT NULL AND t.due_on <= `+nepalToday+`
		ORDER BY t.assignee_id, t.due_on, t.due_time NULLS LAST, t.id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []TaskDigest
	for rows.Next() {
		var t Task
		var email string
		if err := rows.Scan(&t.ID, &t.Title, &t.Details, &t.Kind, &t.Priority, &t.Status, &t.PersonKey, &t.PersonName, &t.EnquiryID, &t.ApplicationID,
			&t.Application, &t.AssigneeID, &t.AssigneeName, &t.DueOn, &t.DueTime, &t.Repeat,
			&t.DoneAt, &t.DoneBy, &t.NextTaskID, &t.CreatedByID, &t.CreatedBy, &t.CreatedAt, &t.UpdatedAt, &t.Overdue, &t.CommentCount, &email); err != nil {
			return nil, err
		}
		if n := len(out); n == 0 || out[n-1].UserID != *t.AssigneeID {
			out = append(out, TaskDigest{UserID: *t.AssigneeID, Email: email, Name: t.AssigneeName})
		}
		out[len(out)-1].Tasks = append(out[len(out)-1].Tasks, t)
	}
	return out, rows.Err()
}

// StaffEmail returns a staff member's email and name.
func (p *Postgres) StaffEmail(ctx context.Context, id int64) (string, string, error) {
	var email, name string
	err := p.pool.QueryRow(ctx, `SELECT email, name FROM admin_users WHERE id = $1`, id).Scan(&email, &name)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", "", ErrNotFound
	}
	return email, name, err
}
