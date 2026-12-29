package store

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
)

// MessageTemplate is a reusable email or SMS with {{placeholders}}.
type MessageTemplate struct {
	ID        int64     `json:"id"`
	Name      string    `json:"name"`
	Channel   string    `json:"channel"` // email | sms
	Subject   string    `json:"subject"`
	Body      string    `json:"body"`
	Archived  bool      `json:"archived"`
	UpdatedAt time.Time `json:"updatedAt"`
}

// Message is one email or SMS sent (or waiting to be sent) to a student.
type Message struct {
	ID           int64      `json:"id"`
	EnquiryID    *int64     `json:"enquiryId"`
	EnquiryName  string     `json:"enquiryName"`
	Channel      string     `json:"channel"`
	To           string     `json:"to"`
	Subject      string     `json:"subject"`
	Body         string     `json:"body"`
	TemplateID   *int64     `json:"templateId"`
	TemplateName string     `json:"templateName"`
	Status       string     `json:"status"`
	Error        string     `json:"error"`
	Segments     int        `json:"segments"`
	SentBy       *int64     `json:"sentBy"`
	SentByName   string     `json:"sentByName"`
	CreatedAt    time.Time  `json:"createdAt"`
	SentAt       *time.Time `json:"sentAt"`
	// AutomationID is set when a rule sent it; SentByName then names the rule.
	AutomationID *int64 `json:"automationId"`
	// ReplyTo is the sender's email, used when the message goes out. Not stored.
	ReplyTo string `json:"-"`
}

type MessageFilter struct {
	EnquiryID int64 // every message to this enquiry's person
	Status    string
	Channel   string
	Q         string
	Limit     int
	Offset    int
}

const msgTemplateCols = `id, name, channel, subject, body, archived, updated_at`

func scanMsgTemplate(row pgx.Row) (MessageTemplate, error) {
	var t MessageTemplate
	err := row.Scan(&t.ID, &t.Name, &t.Channel, &t.Subject, &t.Body, &t.Archived, &t.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return t, ErrNotFound
	}
	return t, err
}

func (p *Postgres) ListTemplates(ctx context.Context, archived bool) ([]MessageTemplate, error) {
	rows, err := p.pool.Query(ctx, `SELECT `+msgTemplateCols+` FROM message_templates WHERE archived = $1 ORDER BY channel, lower(name)`, archived)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []MessageTemplate{}
	for rows.Next() {
		t, err := scanMsgTemplate(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

func (p *Postgres) GetTemplate(ctx context.Context, id int64) (MessageTemplate, error) {
	return scanMsgTemplate(p.pool.QueryRow(ctx, `SELECT `+msgTemplateCols+` FROM message_templates WHERE id = $1`, id))
}

// SaveTemplate creates (ID 0) or updates a template. A clash with another
// live template of the same channel and name is a FieldError on name.
func (p *Postgres) SaveTemplate(ctx context.Context, t MessageTemplate, by int64) (MessageTemplate, error) {
	var out MessageTemplate
	var err error
	if t.ID == 0 {
		out, err = scanMsgTemplate(p.pool.QueryRow(ctx, `
			INSERT INTO message_templates (name, channel, subject, body, created_by, updated_by)
			VALUES ($1, $2, $3, $4, NULLIF($5, 0), NULLIF($5, 0)) RETURNING `+msgTemplateCols,
			t.Name, t.Channel, t.Subject, t.Body, by))
	} else {
		out, err = scanMsgTemplate(p.pool.QueryRow(ctx, `
			UPDATE message_templates SET name = $2, channel = $3, subject = $4, body = $5, archived = $6,
			       updated_by = NULLIF($7, 0), updated_at = now()
			 WHERE id = $1 RETURNING `+msgTemplateCols,
			t.ID, t.Name, t.Channel, t.Subject, t.Body, t.Archived, by))
	}
	if isUniqueViolation(err) {
		return out, &FieldError{"name", "There is already a template with this name."}
	}
	return out, err
}

const messageCols = `m.id, m.enquiry_id, coalesce(e.name, ''), m.channel, m.to_addr, m.subject, m.body,
	m.template_id, coalesce(t.name, ''), m.status, m.error, m.segments, m.sent_by, coalesce(u.name, 'Automation: ' || au.name, ''),
	m.created_at, m.sent_at, m.automation_id`
const messageFrom = ` FROM messages m
	LEFT JOIN enquiries e ON e.id = m.enquiry_id
	LEFT JOIN message_templates t ON t.id = m.template_id
	LEFT JOIN admin_users u ON u.id = m.sent_by
	LEFT JOIN automations au ON au.id = m.automation_id`

func scanMessage(row pgx.Row) (Message, error) {
	var m Message
	err := row.Scan(&m.ID, &m.EnquiryID, &m.EnquiryName, &m.Channel, &m.To, &m.Subject, &m.Body,
		&m.TemplateID, &m.TemplateName, &m.Status, &m.Error, &m.Segments, &m.SentBy, &m.SentByName,
		&m.CreatedAt, &m.SentAt, &m.AutomationID)
	if errors.Is(err, pgx.ErrNoRows) {
		return m, ErrNotFound
	}
	return m, err
}

func (p *Postgres) GetMessage(ctx context.Context, id int64) (Message, error) {
	return scanMessage(p.pool.QueryRow(ctx, `SELECT `+messageCols+messageFrom+` WHERE m.id = $1`, id))
}

// CreateMessage records a message with status queued or sending.
func (p *Postgres) CreateMessage(ctx context.Context, m Message) (Message, error) {
	var id int64
	err := p.pool.QueryRow(ctx, `
		INSERT INTO messages (enquiry_id, person_key, channel, to_addr, subject, body, template_id, status, segments, sent_by, automation_id)
		VALUES ($1, coalesce((SELECT person_key FROM enquiries WHERE id = $1), ''), $2, $3, $4, $5, $6, $7, $8, $9, $10)
		RETURNING id`,
		m.EnquiryID, m.Channel, m.To, m.Subject, m.Body, m.TemplateID, m.Status, m.Segments, m.SentBy, m.AutomationID).Scan(&id)
	if err != nil {
		return m, err
	}
	return p.GetMessage(ctx, id)
}

// FinishMessage records the outcome of a send attempt.
func (p *Postgres) FinishMessage(ctx context.Context, id int64, sendErr string) error {
	_, err := p.pool.Exec(ctx, `
		UPDATE messages SET status = CASE WHEN $2 = '' THEN 'sent' ELSE 'failed' END, error = $2,
		       sent_at = CASE WHEN $2 = '' THEN now() END
		 WHERE id = $1`, id, sendErr)
	return err
}

// MoveMessage changes status from one value to another: cancel (queued →
// cancelled) or retry (failed → sending). ErrConflict when it isn't in from.
func (p *Postgres) MoveMessage(ctx context.Context, id int64, from, to string) (Message, error) {
	tag, err := p.pool.Exec(ctx, `UPDATE messages SET status = $3, error = '' WHERE id = $1 AND status = $2`, id, from, to)
	if err != nil {
		return Message{}, err
	}
	m, err := p.GetMessage(ctx, id)
	if err == nil && tag.RowsAffected() == 0 {
		return m, ErrConflict
	}
	return m, err
}

func (p *Postgres) ListMessages(ctx context.Context, f MessageFilter) ([]Message, int, error) {
	var w whereBuilder
	if f.EnquiryID > 0 {
		w.add(`(m.enquiry_id = ? OR m.person_key <> '' AND m.person_key = (SELECT person_key FROM enquiries WHERE id = ?))`, f.EnquiryID, f.EnquiryID)
	}
	if f.Status != "" {
		w.add(`m.status = ?`, f.Status)
	}
	if f.Channel != "" {
		w.add(`m.channel = ?`, f.Channel)
	}
	if f.Q != "" {
		w.add(`(e.name ILIKE '%' || ? || '%' OR m.to_addr ILIKE '%' || ? || '%' OR m.subject ILIKE '%' || ? || '%')`, f.Q, f.Q, f.Q)
	}
	var total int
	if err := p.pool.QueryRow(ctx, `SELECT count(*)`+messageFrom+` `+w.sql(), w.args...).Scan(&total); err != nil {
		return nil, 0, err
	}
	if f.Limit <= 0 {
		f.Limit = 50
	}
	args := append(w.args, f.Limit, f.Offset)
	rows, err := p.pool.Query(ctx, `SELECT `+messageCols+messageFrom+` `+w.sql()+
		` ORDER BY m.created_at DESC, m.id DESC LIMIT $`+itoa(len(args)-1)+` OFFSET $`+itoa(len(args)), args...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	out := []Message{}
	for rows.Next() {
		m, err := scanMessage(rows)
		if err != nil {
			return nil, 0, err
		}
		out = append(out, m)
	}
	return out, total, rows.Err()
}

// ClaimQueuedMessages marks up to limit queued messages of a channel as
// sending and returns them, with the sender's email for Reply-To. Messages
// queued for more than seven days are expired instead: news that old would
// confuse the student.
func (p *Postgres) ClaimQueuedMessages(ctx context.Context, channel string, limit int) ([]Message, int, error) {
	tag, err := p.pool.Exec(ctx, `UPDATE messages SET status = 'expired' WHERE status = 'queued' AND channel = $1 AND created_at < now() - interval '7 days'`, channel)
	if err != nil {
		return nil, 0, err
	}
	rows, err := p.pool.Query(ctx, `
		UPDATE messages SET status = 'sending'
		 WHERE id IN (SELECT id FROM messages WHERE status = 'queued' AND channel = $1
		               ORDER BY created_at LIMIT $2 FOR UPDATE SKIP LOCKED)
		RETURNING id`, channel, limit)
	if err != nil {
		return nil, 0, err
	}
	ids, err := pgx.CollectRows(rows, pgx.RowTo[int64])
	if err != nil {
		return nil, 0, err
	}
	out := make([]Message, 0, len(ids))
	for _, id := range ids {
		m, err := p.GetMessage(ctx, id)
		if err != nil {
			return nil, 0, err
		}
		if m.SentBy != nil {
			m.ReplyTo, _, _ = p.StaffEmail(ctx, *m.SentBy)
		}
		out = append(out, m)
	}
	return out, int(tag.RowsAffected()), nil
}

// MessagesSentSince counts messages a staff member created since a time (a
// guard against a runaway script or a stolen session).
func (p *Postgres) MessagesSentSince(ctx context.Context, by int64, since time.Time) (int, error) {
	var n int
	err := p.pool.QueryRow(ctx, `SELECT count(*) FROM messages WHERE sent_by = $1 AND created_at >= $2`, by, since).Scan(&n)
	return n, err
}
