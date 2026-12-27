package store

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
)

// CampaignAudience says who a campaign goes to.
type CampaignAudience struct {
	Kind      string   `json:"kind"` // enquiries | subscribers
	Statuses  []string `json:"statuses"`
	Sources   []string `json:"sources"`
	Country   string   `json:"country"`
	ServiceID int64    `json:"serviceId"`
	From      string   `json:"from"` // YYYY-MM-DD, enquiry received on or after
	To        string   `json:"to"`   // YYYY-MM-DD, on or before
}

type CampaignCounts struct {
	Total        int `json:"total"`
	Queued       int `json:"queued"`
	Sent         int `json:"sent"`
	Failed       int `json:"failed"`
	Skipped      int `json:"skipped"`
	Cancelled    int `json:"cancelled"`
	Unsubscribed int `json:"unsubscribed"`
}

type Campaign struct {
	ID            int64            `json:"id"`
	Name          string           `json:"name"`
	Channel       string           `json:"channel"`
	Audience      CampaignAudience `json:"audience"`
	Subject       string           `json:"subject"`
	Body          string           `json:"body"`
	Status        string           `json:"status"`
	CreatedByName string           `json:"createdByName"`
	SentBy        *int64           `json:"sentBy"`
	SentByName    string           `json:"sentByName"`
	CreatedAt     time.Time        `json:"createdAt"`
	UpdatedAt     time.Time        `json:"updatedAt"`
	StartedAt     *time.Time       `json:"startedAt"`
	FinishedAt    *time.Time       `json:"finishedAt"`
	Counts        CampaignCounts   `json:"counts"`
}

// AudiencePerson is one person a campaign could reach (their latest enquiry,
// or a newsletter subscriber).
type AudiencePerson struct {
	EnquiryID *int64
	Name      string
	Country   string
	Course    string
	Email     string
	Phone     string
}

type Recipient struct {
	ID             int64      `json:"id"`
	CampaignID     int64      `json:"campaignId"`
	EnquiryID      *int64     `json:"enquiryId"`
	Name           string     `json:"name"`
	Country        string     `json:"-"`
	Course         string     `json:"-"`
	Address        string     `json:"address"`
	Token          string     `json:"-"`
	Status         string     `json:"status"`
	Error          string     `json:"error"`
	SentAt         *time.Time `json:"sentAt"`
	UnsubscribedAt *time.Time `json:"unsubscribedAt"`
}

type OptOut struct {
	ID        int64     `json:"id"`
	Address   string    `json:"address"`
	Channel   string    `json:"channel"`
	Via       string    `json:"via"`
	Note      string    `json:"note"`
	ByName    string    `json:"byName"`
	CreatedAt time.Time `json:"createdAt"`
}

const campaignCols = `c.id, c.name, c.channel, c.audience, c.subject, c.body, c.status,
	coalesce(cu.name, ''), c.sent_by, coalesce(su.name, ''), c.created_at, c.updated_at, c.started_at, c.finished_at,
	coalesce(r.total, 0), coalesce(r.queued, 0), coalesce(r.sent, 0), coalesce(r.failed, 0), coalesce(r.skipped, 0),
	coalesce(r.cancelled, 0), coalesce(r.unsub, 0)`
const campaignFrom = ` FROM campaigns c
	LEFT JOIN admin_users cu ON cu.id = c.created_by
	LEFT JOIN admin_users su ON su.id = c.sent_by
	LEFT JOIN LATERAL (
		SELECT count(*)::int AS total,
		       count(*) FILTER (WHERE status IN ('queued', 'sending'))::int AS queued,
		       count(*) FILTER (WHERE status = 'sent')::int AS sent,
		       count(*) FILTER (WHERE status = 'failed')::int AS failed,
		       count(*) FILTER (WHERE status = 'skipped')::int AS skipped,
		       count(*) FILTER (WHERE status = 'cancelled')::int AS cancelled,
		       count(*) FILTER (WHERE unsubscribed_at IS NOT NULL)::int AS unsub
		  FROM campaign_recipients WHERE campaign_id = c.id) r ON true`

func scanCampaign(row pgx.Row) (Campaign, error) {
	var c Campaign
	var aud []byte
	n := &c.Counts
	err := row.Scan(&c.ID, &c.Name, &c.Channel, &aud, &c.Subject, &c.Body, &c.Status,
		&c.CreatedByName, &c.SentBy, &c.SentByName, &c.CreatedAt, &c.UpdatedAt, &c.StartedAt, &c.FinishedAt,
		&n.Total, &n.Queued, &n.Sent, &n.Failed, &n.Skipped, &n.Cancelled, &n.Unsubscribed)
	if errors.Is(err, pgx.ErrNoRows) {
		return c, ErrNotFound
	}
	if err == nil {
		err = json.Unmarshal(aud, &c.Audience)
	}
	return c, err
}

func (p *Postgres) ListCampaigns(ctx context.Context) ([]Campaign, error) {
	rows, err := p.pool.Query(ctx, `SELECT `+campaignCols+campaignFrom+` ORDER BY c.created_at DESC LIMIT 200`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Campaign{}
	for rows.Next() {
		c, err := scanCampaign(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

func (p *Postgres) GetCampaign(ctx context.Context, id int64) (Campaign, error) {
	return scanCampaign(p.pool.QueryRow(ctx, `SELECT `+campaignCols+campaignFrom+` WHERE c.id = $1`, id))
}

// SaveCampaign creates a draft (ID 0) or changes one. A campaign that has
// started can't be changed: ErrConflict.
func (p *Postgres) SaveCampaign(ctx context.Context, c Campaign, by int64) (Campaign, error) {
	aud, _ := json.Marshal(c.Audience)
	var id int64
	var err error
	if c.ID == 0 {
		err = p.pool.QueryRow(ctx, `
			INSERT INTO campaigns (name, channel, audience, subject, body, created_by)
			VALUES ($1, $2, $3, $4, $5, NULLIF($6, 0)) RETURNING id`,
			c.Name, c.Channel, aud, c.Subject, c.Body, by).Scan(&id)
	} else {
		err = p.pool.QueryRow(ctx, `
			UPDATE campaigns SET name = $2, channel = $3, audience = $4, subject = $5, body = $6, updated_at = now()
			 WHERE id = $1 AND status = 'draft' RETURNING id`,
			c.ID, c.Name, c.Channel, aud, c.Subject, c.Body).Scan(&id)
		if errors.Is(err, pgx.ErrNoRows) {
			if _, gerr := p.GetCampaign(ctx, c.ID); gerr != nil {
				return c, gerr
			}
			return c, ErrConflict
		}
	}
	if err != nil {
		return c, err
	}
	return p.GetCampaign(ctx, id)
}

func (p *Postgres) DeleteDraftCampaign(ctx context.Context, id int64) error {
	tag, err := p.pool.Exec(ctx, `DELETE FROM campaigns WHERE id = $1 AND status = 'draft'`, id)
	if err == nil && tag.RowsAffected() == 0 {
		if _, gerr := p.GetCampaign(ctx, id); gerr != nil {
			return gerr
		}
		return ErrConflict
	}
	return err
}

// AudiencePeople lists everyone matching an audience: for enquiries, each
// person once (their latest matching enquiry).
func (p *Postgres) AudiencePeople(ctx context.Context, a CampaignAudience, limit int) ([]AudiencePerson, error) {
	var sql string
	var w whereBuilder
	if a.Kind == "subscribers" {
		sql = `SELECT NULL::bigint, '', '', '', email, '' FROM newsletter_subscribers ORDER BY id LIMIT ` + itoa(limit)
	} else {
		if len(a.Statuses) > 0 {
			w.add(`e.status = ANY(?)`, a.Statuses)
		}
		if len(a.Sources) > 0 {
			w.add(`e.source = ANY(?)`, a.Sources)
		}
		if a.Country != "" {
			w.add(`(e.country ILIKE ? OR EXISTS (SELECT 1 FROM lead_interests i WHERE i.person_key = e.person_key AND e.person_key <> '' AND i.country ILIKE ?))`, a.Country, a.Country)
		}
		if a.ServiceID > 0 {
			w.add(`EXISTS (SELECT 1 FROM lead_interests i WHERE i.person_key = e.person_key AND e.person_key <> '' AND i.service_id = ? AND i.status <> 'dropped')`, a.ServiceID)
		}
		if a.From != "" {
			w.add(`(e.created_at AT TIME ZONE 'Asia/Kathmandu')::date >= ?::date`, a.From)
		}
		if a.To != "" {
			w.add(`(e.created_at AT TIME ZONE 'Asia/Kathmandu')::date <= ?::date`, a.To)
		}
		sql = `SELECT id, name, country, course, email, phone FROM (
			SELECT DISTINCT ON (coalesce(nullif(e.person_key, ''), 'id:' || e.id)) e.id, e.name, e.country, e.course, e.email, e.phone, e.created_at
			  FROM enquiries e ` + w.sql() + `
			 ORDER BY coalesce(nullif(e.person_key, ''), 'id:' || e.id), e.created_at DESC) x
			ORDER BY created_at DESC LIMIT ` + itoa(limit)
	}
	rows, err := p.pool.Query(ctx, sql, w.args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []AudiencePerson{}
	for rows.Next() {
		var a AudiencePerson
		if err := rows.Scan(&a.EnquiryID, &a.Name, &a.Country, &a.Course, &a.Email, &a.Phone); err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

func (p *Postgres) OptOutSet(ctx context.Context) (map[string]bool, error) {
	rows, err := p.pool.Query(ctx, `SELECT address FROM marketing_optouts`)
	if err != nil {
		return nil, err
	}
	list, err := pgx.CollectRows(rows, pgx.RowTo[string])
	out := make(map[string]bool, len(list))
	for _, a := range list {
		out[a] = true
	}
	return out, err
}

// StartCampaign snapshots the recipients and starts sending. Only a draft
// can start: ErrConflict otherwise (e.g. a double click).
func (p *Postgres) StartCampaign(ctx context.Context, id, by int64, list []Recipient) (Campaign, error) {
	tx, err := p.pool.Begin(ctx)
	if err != nil {
		return Campaign{}, err
	}
	defer tx.Rollback(ctx) //nolint:errcheck
	tag, err := tx.Exec(ctx, `UPDATE campaigns SET status = 'sending', sent_by = NULLIF($2, 0), started_at = now(), updated_at = now() WHERE id = $1 AND status = 'draft'`, id, by)
	if err != nil {
		return Campaign{}, err
	}
	if tag.RowsAffected() == 0 {
		if _, gerr := p.GetCampaign(ctx, id); gerr != nil {
			return Campaign{}, gerr
		}
		return Campaign{}, ErrConflict
	}
	rows := make([][]any, len(list))
	for i, r := range list {
		rows[i] = []any{id, r.EnquiryID, r.Name, r.Country, r.Course, r.Address, r.Token, r.Status}
	}
	if _, err := tx.CopyFrom(ctx, pgx.Identifier{"campaign_recipients"},
		[]string{"campaign_id", "enquiry_id", "name", "country", "course", "address", "token", "status"}, pgx.CopyFromRows(rows)); err != nil {
		return Campaign{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return Campaign{}, err
	}
	return p.GetCampaign(ctx, id)
}

// MoveCampaign pauses, resumes or cancels. Cancelling also cancels everyone
// not yet sent to.
func (p *Postgres) MoveCampaign(ctx context.Context, id int64, from []string, to string) (Campaign, error) {
	tx, err := p.pool.Begin(ctx)
	if err != nil {
		return Campaign{}, err
	}
	defer tx.Rollback(ctx) //nolint:errcheck
	tag, err := tx.Exec(ctx, `UPDATE campaigns SET status = $3, updated_at = now(),
		finished_at = CASE WHEN $3 = 'cancelled' THEN now() ELSE finished_at END
		WHERE id = $1 AND status = ANY($2)`, id, from, to)
	if err != nil {
		return Campaign{}, err
	}
	if tag.RowsAffected() == 0 {
		c, gerr := p.GetCampaign(ctx, id)
		if gerr != nil {
			return c, gerr
		}
		return c, ErrConflict
	}
	if to == "cancelled" {
		if _, err := tx.Exec(ctx, `UPDATE campaign_recipients SET status = 'cancelled' WHERE campaign_id = $1 AND status = 'queued'`, id); err != nil {
			return Campaign{}, err
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return Campaign{}, err
	}
	return p.GetCampaign(ctx, id)
}

func (p *Postgres) ListRecipients(ctx context.Context, id int64, status string, limit, offset int) ([]Recipient, int, error) {
	var w whereBuilder
	w.add(`campaign_id = ?`, id)
	switch status {
	case "":
	case "unsubscribed":
		w.add(`unsubscribed_at IS NOT NULL`)
	default:
		w.add(`status = ?`, status)
	}
	var total int
	if err := p.pool.QueryRow(ctx, `SELECT count(*) FROM campaign_recipients `+w.sql(), w.args...).Scan(&total); err != nil {
		return nil, 0, err
	}
	args := append(w.args, limit, offset)
	rows, err := p.pool.Query(ctx, `SELECT id, campaign_id, enquiry_id, name, address, status, error, sent_at, unsubscribed_at
		FROM campaign_recipients `+w.sql()+` ORDER BY id LIMIT $`+itoa(len(args)-1)+` OFFSET $`+itoa(len(args)), args...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	out := []Recipient{}
	for rows.Next() {
		var r Recipient
		if err := rows.Scan(&r.ID, &r.CampaignID, &r.EnquiryID, &r.Name, &r.Address, &r.Status, &r.Error, &r.SentAt, &r.UnsubscribedAt); err != nil {
			return nil, 0, err
		}
		out = append(out, r)
	}
	return out, total, rows.Err()
}

// ClaimedRecipient is a recipient being sent to, with its campaign's message.
type ClaimedRecipient struct {
	Recipient
	Subject string
	Body    string
	SentBy  *int64
}

// ClaimRecipients marks up to limit queued recipients of running campaigns
// on a channel as sending, oldest campaign first.
func (p *Postgres) ClaimRecipients(ctx context.Context, channel string, limit int) ([]ClaimedRecipient, error) {
	rows, err := p.pool.Query(ctx, `
		WITH picked AS (
			SELECT r.id FROM campaign_recipients r JOIN campaigns c ON c.id = r.campaign_id
			 WHERE c.status = 'sending' AND c.channel = $1 AND r.status = 'queued'
			 ORDER BY c.started_at, r.id LIMIT $2 FOR UPDATE OF r SKIP LOCKED)
		UPDATE campaign_recipients r SET status = 'sending' FROM picked, campaigns c
		 WHERE r.id = picked.id AND c.id = r.campaign_id
		RETURNING r.id, r.campaign_id, r.enquiry_id, r.name, r.country, r.course, r.address, r.token, c.subject, c.body, c.sent_by`, channel, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ClaimedRecipient{}
	for rows.Next() {
		var r ClaimedRecipient
		if err := rows.Scan(&r.ID, &r.CampaignID, &r.EnquiryID, &r.Name, &r.Country, &r.Course, &r.Address, &r.Token, &r.Subject, &r.Body, &r.SentBy); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// FinishRecipient records a send: status sent, failed or skipped.
func (p *Postgres) FinishRecipient(ctx context.Context, id int64, status, errText string) error {
	_, err := p.pool.Exec(ctx, `UPDATE campaign_recipients SET status = $2, error = $3,
		sent_at = CASE WHEN $2 = 'sent' THEN now() END WHERE id = $1`, id, status, errText)
	return err
}

// FinishCampaigns marks running campaigns with nobody left to send to as done.
func (p *Postgres) FinishCampaigns(ctx context.Context) error {
	_, err := p.pool.Exec(ctx, `UPDATE campaigns c SET status = 'done', finished_at = now(), updated_at = now()
		WHERE c.status = 'sending' AND NOT EXISTS (
			SELECT 1 FROM campaign_recipients r WHERE r.campaign_id = c.id AND r.status IN ('queued', 'sending'))`)
	return err
}

// FailInterruptedRecipients handles sends cut off by a restart. They are not
// retried, because the message may already have gone out.
func (p *Postgres) FailInterruptedRecipients(ctx context.Context) (int64, error) {
	tag, err := p.pool.Exec(ctx, `UPDATE campaign_recipients SET status = 'failed',
		error = 'Interrupted by a server restart; not retried in case it was already sent.' WHERE status = 'sending'`)
	return tag.RowsAffected(), err
}

// RecipientByToken finds an unsubscribe link's recipient, with whether the
// address is already opted out.
func (p *Postgres) RecipientByToken(ctx context.Context, token string) (Recipient, string, bool, error) {
	var r Recipient
	var channel string
	var out bool
	err := p.pool.QueryRow(ctx, `SELECT r.id, r.address, c.channel, EXISTS (SELECT 1 FROM marketing_optouts o WHERE o.address = r.address)
		FROM campaign_recipients r JOIN campaigns c ON c.id = r.campaign_id WHERE r.token = $1`, token).Scan(&r.ID, &r.Address, &channel, &out)
	if errors.Is(err, pgx.ErrNoRows) {
		return r, "", false, ErrNotFound
	}
	return r, channel, out, err
}

// Unsubscribe opts a recipient's address out of all campaigns (and the
// newsletter, for an email).
func (p *Postgres) Unsubscribe(ctx context.Context, token string) error {
	r, channel, _, err := p.RecipientByToken(ctx, token)
	if err != nil {
		return err
	}
	tx, err := p.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx) //nolint:errcheck
	if _, err := tx.Exec(ctx, `UPDATE campaign_recipients SET unsubscribed_at = coalesce(unsubscribed_at, now()) WHERE id = $1`, r.ID); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `INSERT INTO marketing_optouts (address, channel, via) VALUES ($1, $2, 'link') ON CONFLICT (address) DO NOTHING`, r.Address, channel); err != nil {
		return err
	}
	if channel == "email" {
		if _, err := tx.Exec(ctx, `DELETE FROM newsletter_subscribers WHERE lower(email) = $1`, r.Address); err != nil {
			return err
		}
	}
	return tx.Commit(ctx)
}

func (p *Postgres) ListOptOuts(ctx context.Context, q string, limit, offset int) ([]OptOut, int, error) {
	var w whereBuilder
	if q != "" {
		w.add(`o.address ILIKE '%' || ? || '%'`, q)
	}
	var total int
	if err := p.pool.QueryRow(ctx, `SELECT count(*) FROM marketing_optouts o `+w.sql(), w.args...).Scan(&total); err != nil {
		return nil, 0, err
	}
	args := append(w.args, limit, offset)
	rows, err := p.pool.Query(ctx, `SELECT o.id, o.address, o.channel, o.via, o.note, coalesce(u.name, ''), o.created_at
		FROM marketing_optouts o LEFT JOIN admin_users u ON u.id = o.created_by `+w.sql()+`
		ORDER BY o.created_at DESC LIMIT $`+itoa(len(args)-1)+` OFFSET $`+itoa(len(args)), args...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	out := []OptOut{}
	for rows.Next() {
		var o OptOut
		if err := rows.Scan(&o.ID, &o.Address, &o.Channel, &o.Via, &o.Note, &o.ByName, &o.CreatedAt); err != nil {
			return nil, 0, err
		}
		out = append(out, o)
	}
	return out, total, rows.Err()
}

// AddOptOut adds an address to the do-not-contact list. ErrConflict if it is there already.
func (p *Postgres) AddOptOut(ctx context.Context, address, channel, note string, by int64) error {
	tag, err := p.pool.Exec(ctx, `INSERT INTO marketing_optouts (address, channel, via, note, created_by)
		VALUES ($1, $2, 'staff', $3, NULLIF($4, 0)) ON CONFLICT (address) DO NOTHING`, address, channel, note, by)
	if err == nil && tag.RowsAffected() == 0 {
		return ErrConflict
	}
	return err
}

func (p *Postgres) DeleteOptOut(ctx context.Context, id int64) error {
	tag, err := p.pool.Exec(ctx, `DELETE FROM marketing_optouts WHERE id = $1`, id)
	if err == nil && tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return err
}
