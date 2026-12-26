package store

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5"
)

// Quotations: cost estimates for a lead. See docs/plans/quotations.md.

var (
	QuoteStatuses  = []string{"draft", "sent", "viewed", "accepted", "declined", "expired", "superseded", "revoked"}
	QuoteItemKinds = []string{"kansas", "third_party", "discount"}
)

// QuoteItem is one line of a quotation or template. Amount is nil while a
// draft still needs it. Discounts are stored positive and subtracted.
type QuoteItem struct {
	Kind        string   `json:"kind"`
	Label       string   `json:"label"`
	PaidTo      string   `json:"paidTo"`
	Note        string   `json:"note"`
	Currency    string   `json:"currency"`
	Amount      *float64 `json:"amount"`
	Optional    bool     `json:"optional"`
	ServiceID   *int64   `json:"serviceId"`
	ServiceName string   `json:"serviceName,omitempty"` // templates: resolved to ServiceID when a quote is made
}

type QuoteTemplate struct {
	ID          int64       `json:"id"`
	Name        string      `json:"name"`
	ServiceID   *int64      `json:"serviceId"`
	ServiceName string      `json:"serviceName"`
	Country     string      `json:"country"`
	StudyLevel  string      `json:"studyLevel"`
	Intro       string      `json:"intro"`
	Terms       string      `json:"terms"`
	Items       []QuoteItem `json:"items"`
	Active      bool        `json:"active"`
	Sort        int         `json:"sort"`
	UsedBy      int         `json:"usedBy"`
}

type ExchangeRate struct {
	Currency      string    `json:"currency"`
	NPRPerUnit    *float64  `json:"nprPerUnit"`
	UpdatedAt     time.Time `json:"updatedAt"`
	UpdatedByName string    `json:"updatedByName"`
}

// Quotation is one option offered to a person. Intake is "YYYY-MM", ValidUntil "YYYY-MM-DD".
type Quotation struct {
	ID            int64              `json:"id"`
	PersonKey     string             `json:"-"`
	InterestID    *int64             `json:"interestId"`
	EnquiryID     *int64             `json:"enquiryId"`
	TemplateID    *int64             `json:"templateId"`
	Title         string             `json:"title"`
	University    string             `json:"university"`
	Intake        *string            `json:"intake"`
	Intro         string             `json:"intro"`
	Terms         string             `json:"terms"`
	Status        string             `json:"status"`
	Token         string             `json:"token"`
	Revision      int                `json:"revision"`
	RevisionOf    *int64             `json:"revisionOf"`
	ValidUntil    *string            `json:"validUntil"`
	Rates         map[string]float64 `json:"rates"`
	RatesOn       *string            `json:"ratesOn"`
	TotalNPR      *int64             `json:"totalNpr"`
	OptionalNPR   *int64             `json:"optionalNpr"`
	SentAt        *time.Time         `json:"sentAt"`
	FirstViewedAt *time.Time         `json:"firstViewedAt"`
	ViewCount     int                `json:"viewCount"`
	RespondedAt   *time.Time         `json:"respondedAt"`
	Response      string             `json:"response"`
	ResponseNote  string             `json:"responseNote"`
	ReplyHandled  bool               `json:"replyHandled"`
	CreatedByName string             `json:"createdByName"`
	SentByName    string             `json:"sentByName"`
	CreatedAt     time.Time          `json:"createdAt"`
	UpdatedAt     time.Time          `json:"updatedAt"`
	// From the interest, when there is one.
	ServiceName string      `json:"serviceName"`
	Country     string      `json:"country"`
	BudgetNPR   *int64      `json:"budgetNpr"`
	OwnerName   string      `json:"ownerName"`
	Items       []QuoteItem `json:"items"`
	Person      *PersonRef  `json:"person,omitempty"`
}

// QuoteSend is what the API works out before a quote is sent.
type QuoteSend struct {
	Token       string // used only when the quote has none yet
	ValidUntil  string
	Rates       map[string]float64
	RatesOn     string
	TotalNPR    int64
	OptionalNPR int64
}

type QuotationFilter struct {
	Query     string
	Status    string // a status, or "open" (sent or viewed)
	View      string // "mine", "not_viewed", "viewed", "replies", "accepted", "expiring"
	CreatedBy int64
	Me        int64
	Limit     int
	Offset    int
}

type QuoteStats struct {
	Replies        int                 `json:"replies"`   // accepted or questions not yet handled
	MyReplies      int                 `json:"myReplies"` // ... on quotes I sent or whose interest I own
	Sent30         int                 `json:"sent30"`
	Accepted30     int                 `json:"accepted30"`
	Expiring       int                 `json:"expiring"`   // open quotes ending in the next 7 days
	Drafts         int                 `json:"drafts"`     // my drafts
	AverageNPR     int64               `json:"averageNpr"` // average total of quotes sent in the last 90 days
	OverBudget     int                 `json:"overBudget"` // of those, how many were above the interest's budget
	SentWithBudget int                 `json:"sentWithBudget"`
	ByService      []QuoteServiceStats `json:"byService"`
}

type QuoteServiceStats struct {
	Service  string `json:"service"`
	Sent     int    `json:"sent"`
	Accepted int    `json:"accepted"`
	Average  int64  `json:"average"`
}

const nepalToday = `(now() AT TIME ZONE 'Asia/Kathmandu')::date`

// ---------- Exchange rates ----------

func (p *Postgres) ListRates(ctx context.Context) ([]ExchangeRate, error) {
	rows, err := p.pool.Query(ctx, `SELECT r.currency, r.npr_per_unit::float8, r.updated_at, COALESCE(u.name, '')
		FROM exchange_rates r LEFT JOIN admin_users u ON u.id = r.updated_by ORDER BY r.sort, r.currency`)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[ExchangeRate])
}

// SetRates saves the rates given (nil clears one). Rates that are unchanged keep their date.
func (p *Postgres) SetRates(ctx context.Context, rates map[string]*float64, by int64) error {
	tx, err := p.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx) //nolint:errcheck
	for cur, v := range rates {
		if _, err := tx.Exec(ctx, `INSERT INTO exchange_rates (currency, npr_per_unit, sort, updated_by)
			VALUES ($1, $2, 100, NULLIF($3, 0))
			ON CONFLICT (currency) DO UPDATE SET npr_per_unit = EXCLUDED.npr_per_unit, updated_by = EXCLUDED.updated_by, updated_at = now()
			WHERE exchange_rates.npr_per_unit IS DISTINCT FROM EXCLUDED.npr_per_unit`, cur, v, by); err != nil {
			return err
		}
	}
	return tx.Commit(ctx)
}

// ---------- Templates ----------

const templateCols = `t.id, t.name, t.service_id, COALESCE(s.name, ''), t.country, t.study_level, t.intro, t.terms, t.items, t.active, t.sort,
	(SELECT count(*) FROM quotations q WHERE q.template_id = t.id)::int`

func scanTemplate(row pgx.Row) (QuoteTemplate, error) {
	var t QuoteTemplate
	var items []byte
	err := row.Scan(&t.ID, &t.Name, &t.ServiceID, &t.ServiceName, &t.Country, &t.StudyLevel, &t.Intro, &t.Terms, &items, &t.Active, &t.Sort, &t.UsedBy)
	if errors.Is(err, pgx.ErrNoRows) {
		return t, ErrNotFound
	}
	if err != nil {
		return t, err
	}
	t.Items = []QuoteItem{}
	return t, json.Unmarshal(items, &t.Items)
}

func (p *Postgres) ListQuoteTemplates(ctx context.Context, onlyActive bool) ([]QuoteTemplate, error) {
	where := ""
	if onlyActive {
		where = "WHERE t.active"
	}
	rows, err := p.pool.Query(ctx, `SELECT `+templateCols+` FROM quote_templates t LEFT JOIN services s ON s.id = t.service_id `+where+` ORDER BY t.sort, t.name`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []QuoteTemplate{}
	for rows.Next() {
		t, err := scanTemplate(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

func (p *Postgres) GetQuoteTemplate(ctx context.Context, id int64) (QuoteTemplate, error) {
	return scanTemplate(p.pool.QueryRow(ctx, `SELECT `+templateCols+` FROM quote_templates t LEFT JOIN services s ON s.id = t.service_id WHERE t.id = $1`, id))
}

func (p *Postgres) SaveQuoteTemplate(ctx context.Context, t *QuoteTemplate, by int64) error {
	items, err := json.Marshal(t.Items)
	if err != nil {
		return err
	}
	if t.ID == 0 {
		err = p.pool.QueryRow(ctx, `INSERT INTO quote_templates (name, service_id, country, study_level, intro, terms, items, active, sort, created_by)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, NULLIF($10, 0)) RETURNING id`,
			t.Name, t.ServiceID, t.Country, t.StudyLevel, t.Intro, t.Terms, items, t.Active, t.Sort, by).Scan(&t.ID)
		return uniqueErr(err)
	}
	tag, err := p.pool.Exec(ctx, `UPDATE quote_templates SET name = $2, service_id = $3, country = $4, study_level = $5, intro = $6, terms = $7,
		items = $8, active = $9, sort = $10, updated_at = now() WHERE id = $1`,
		t.ID, t.Name, t.ServiceID, t.Country, t.StudyLevel, t.Intro, t.Terms, items, t.Active, t.Sort)
	if err == nil && tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return uniqueErr(err)
}

// DeleteQuoteTemplate refuses (ErrConflict) while quotes were made from it: switch it off instead.
func (p *Postgres) DeleteQuoteTemplate(ctx context.Context, id int64) error {
	tag, err := p.pool.Exec(ctx, `DELETE FROM quote_templates t WHERE t.id = $1 AND NOT EXISTS (SELECT 1 FROM quotations q WHERE q.template_id = t.id)`, id)
	if err == nil && tag.RowsAffected() == 0 {
		if _, err := p.GetQuoteTemplate(ctx, id); err != nil {
			return err
		}
		return ErrConflict
	}
	return err
}

// ---------- Quotations ----------

const quoteCols = `q.id, q.person_key, q.interest_id, q.enquiry_id, q.template_id, q.title, q.university, to_char(q.intake, 'YYYY-MM'),
	q.intro, q.terms, q.status, COALESCE(q.token, ''), q.revision, q.revision_of, to_char(q.valid_until, 'YYYY-MM-DD'), q.rates,
	to_char(q.rates_on, 'YYYY-MM-DD'), q.total_npr, q.optional_npr, q.sent_at, q.first_viewed_at, q.view_count, q.responded_at,
	q.response, q.response_note, q.reply_handled, COALESCE(cu.name, ''), COALESCE(su.name, ''), q.created_at, q.updated_at,
	COALESCE(sv.name, ''), COALESCE(i.country, ''), i.budget_npr, COALESCE(ou.name, '')`

const quoteFrom = ` FROM quotations q
	LEFT JOIN admin_users cu ON cu.id = q.created_by
	LEFT JOIN admin_users su ON su.id = q.sent_by
	LEFT JOIN lead_interests i ON i.id = q.interest_id
	LEFT JOIN services sv ON sv.id = i.service_id
	LEFT JOIN admin_users ou ON ou.id = i.owner_id `

func scanQuote(row pgx.Row, withPerson bool) (Quotation, error) {
	var q Quotation
	var rates []byte
	dest := []any{&q.ID, &q.PersonKey, &q.InterestID, &q.EnquiryID, &q.TemplateID, &q.Title, &q.University, &q.Intake,
		&q.Intro, &q.Terms, &q.Status, &q.Token, &q.Revision, &q.RevisionOf, &q.ValidUntil, &rates,
		&q.RatesOn, &q.TotalNPR, &q.OptionalNPR, &q.SentAt, &q.FirstViewedAt, &q.ViewCount, &q.RespondedAt,
		&q.Response, &q.ResponseNote, &q.ReplyHandled, &q.CreatedByName, &q.SentByName, &q.CreatedAt, &q.UpdatedAt,
		&q.ServiceName, &q.Country, &q.BudgetNPR, &q.OwnerName}
	var pid *int64
	var pname, pphone, pemail *string
	if withPerson {
		dest = append(dest, &pid, &pname, &pphone, &pemail)
	}
	err := row.Scan(dest...)
	if errors.Is(err, pgx.ErrNoRows) {
		return q, ErrNotFound
	}
	if err != nil {
		return q, err
	}
	if len(rates) > 0 {
		if err := json.Unmarshal(rates, &q.Rates); err != nil {
			return q, err
		}
	}
	if pid != nil {
		q.Person = &PersonRef{EnquiryID: *pid, Name: deref(pname), Phone: deref(pphone), Email: deref(pemail)}
	}
	q.Items = []QuoteItem{}
	return q, nil
}

func (p *Postgres) quoteItems(ctx context.Context, q pgx.Tx, ids []int64) (map[int64][]QuoteItem, error) {
	var rows pgx.Rows
	var err error
	sql := `SELECT quotation_id, kind, label, paid_to, note, currency, amount::float8, optional, service_id
		FROM quotation_items WHERE quotation_id = ANY($1) ORDER BY quotation_id, sort, id`
	if q != nil {
		rows, err = q.Query(ctx, sql, ids)
	} else {
		rows, err = p.pool.Query(ctx, sql, ids)
	}
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[int64][]QuoteItem{}
	for rows.Next() {
		var id int64
		var it QuoteItem
		if err := rows.Scan(&id, &it.Kind, &it.Label, &it.PaidTo, &it.Note, &it.Currency, &it.Amount, &it.Optional, &it.ServiceID); err != nil {
			return nil, err
		}
		out[id] = append(out[id], it)
	}
	return out, rows.Err()
}

func (p *Postgres) withItems(ctx context.Context, qs []Quotation) error {
	if len(qs) == 0 {
		return nil
	}
	ids := make([]int64, len(qs))
	for i, q := range qs {
		ids[i] = q.ID
	}
	items, err := p.quoteItems(ctx, nil, ids)
	if err != nil {
		return err
	}
	for i := range qs {
		if it := items[qs[i].ID]; it != nil {
			qs[i].Items = it
		}
	}
	return nil
}

func (p *Postgres) collectQuotes(ctx context.Context, rows pgx.Rows, withPerson, items bool) ([]Quotation, error) {
	defer rows.Close()
	out := []Quotation{}
	for rows.Next() {
		q, err := scanQuote(rows, withPerson)
		if err != nil {
			return nil, err
		}
		out = append(out, q)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if items {
		return out, p.withItems(ctx, out)
	}
	return out, nil
}

func (p *Postgres) GetQuotation(ctx context.Context, id int64) (Quotation, error) {
	q, err := scanQuote(p.pool.QueryRow(ctx, `SELECT `+quoteCols+quoteFrom+`WHERE q.id = $1`, id), false)
	if err != nil {
		return q, err
	}
	qs := []Quotation{q}
	err = p.withItems(ctx, qs)
	return qs[0], err
}

func writeItems(ctx context.Context, tx pgx.Tx, id int64, items []QuoteItem) error {
	if _, err := tx.Exec(ctx, `DELETE FROM quotation_items WHERE quotation_id = $1`, id); err != nil {
		return err
	}
	for n, it := range items {
		if _, err := tx.Exec(ctx, `INSERT INTO quotation_items (quotation_id, sort, kind, label, paid_to, note, currency, amount, optional, service_id)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)`,
			id, n, it.Kind, it.Label, it.PaidTo, it.Note, it.Currency, it.Amount, it.Optional, it.ServiceID); err != nil {
			return err
		}
	}
	return nil
}

func quoteEvent(ctx context.Context, tx pgx.Tx, id, by int64, field, old, new string) error {
	_, err := tx.Exec(ctx, `INSERT INTO quotation_events (quotation_id, by_user, field, old_value, new_value) VALUES ($1, NULLIF($2, 0), $3, $4, $5)`,
		id, by, field, old, new)
	return err
}

// CreateQuotation saves a new draft with its items.
func (p *Postgres) CreateQuotation(ctx context.Context, q *Quotation, by int64) error {
	tx, err := p.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx) //nolint:errcheck
	err = tx.QueryRow(ctx, `INSERT INTO quotations (person_key, interest_id, enquiry_id, template_id, title, university, intake, intro, terms,
			valid_until, created_by)
		VALUES ($1, $2, $3, $4, $5, $6, $7::date, $8, $9, $10::date, NULLIF($11, 0)) RETURNING id`,
		q.PersonKey, q.InterestID, q.EnquiryID, q.TemplateID, q.Title, q.University, monthDate(q.Intake), q.Intro, q.Terms,
		dayDate(q.ValidUntil), by).Scan(&q.ID)
	if err != nil {
		return err
	}
	if err := writeItems(ctx, tx, q.ID, q.Items); err != nil {
		return err
	}
	if err := quoteEvent(ctx, tx, q.ID, by, "created", "", q.Title); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// UpdateQuotation changes a draft. Anything else is ErrConflict: revise it instead.
func (p *Postgres) UpdateQuotation(ctx context.Context, q *Quotation) error {
	tx, err := p.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx) //nolint:errcheck
	tag, err := tx.Exec(ctx, `UPDATE quotations SET title = $2, university = $3, intake = $4::date, intro = $5, terms = $6,
			valid_until = $7::date, updated_at = now()
		WHERE id = $1 AND status = 'draft'`,
		q.ID, q.Title, q.University, monthDate(q.Intake), q.Intro, q.Terms, dayDate(q.ValidUntil))
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		if _, err := p.GetQuotation(ctx, q.ID); err != nil {
			return err
		}
		return ErrConflict
	}
	if err := writeItems(ctx, tx, q.ID, q.Items); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// DeleteQuotation removes a draft only.
func (p *Postgres) DeleteQuotation(ctx context.Context, id int64) error {
	tag, err := p.pool.Exec(ctx, `DELETE FROM quotations WHERE id = $1 AND status = 'draft'`, id)
	if err == nil && tag.RowsAffected() == 0 {
		if _, err := p.GetQuotation(ctx, id); err != nil {
			return err
		}
		return ErrConflict
	}
	return err
}

// SendQuotation locks a draft with the rates and totals worked out by the
// caller, retires earlier revisions under the same link and marks the
// interest as quoted. A draft that is no longer a draft is ErrConflict.
func (p *Postgres) SendQuotation(ctx context.Context, id int64, s QuoteSend, by int64) (Quotation, error) {
	tx, err := p.pool.Begin(ctx)
	if err != nil {
		return Quotation{}, err
	}
	defer tx.Rollback(ctx) //nolint:errcheck
	var status, token string
	var interestID *int64
	err = tx.QueryRow(ctx, `SELECT status, COALESCE(token, ''), interest_id FROM quotations WHERE id = $1 FOR UPDATE`, id).Scan(&status, &token, &interestID)
	if errors.Is(err, pgx.ErrNoRows) {
		return Quotation{}, ErrNotFound
	}
	if err != nil {
		return Quotation{}, err
	}
	if status != "draft" {
		return Quotation{}, ErrConflict
	}
	if token == "" {
		token = s.Token
	}
	if _, err := tx.Exec(ctx, `UPDATE quotations SET status = 'superseded', updated_at = now() WHERE token = $1 AND id <> $2 AND status <> 'draft'`, token, id); err != nil {
		return Quotation{}, err
	}
	rates, err := json.Marshal(s.Rates)
	if err != nil {
		return Quotation{}, err
	}
	if _, err := tx.Exec(ctx, `UPDATE quotations SET status = 'sent', token = $2, valid_until = $3::date, rates = $4, rates_on = $5::date,
			total_npr = $6, optional_npr = $7, sent_at = now(), sent_by = NULLIF($8, 0), first_viewed_at = NULL, view_count = 0,
			responded_at = NULL, response = '', response_note = '', reply_handled = false, updated_at = now()
		WHERE id = $1`, id, token, s.ValidUntil, rates, s.RatesOn, s.TotalNPR, s.OptionalNPR, by); err != nil {
		return Quotation{}, err
	}
	if err := quoteEvent(ctx, tx, id, by, "sent", "", ""); err != nil {
		return Quotation{}, err
	}
	if interestID != nil {
		var old string
		err := tx.QueryRow(ctx, `UPDATE lead_interests x SET status = 'quoted', auto_created = false, updated_at = now()
			FROM lead_interests o WHERE x.id = o.id AND x.id = $1 AND x.status IN ('interested', 'discussed', 'on_hold')
			RETURNING o.status`, *interestID).Scan(&old)
		if err == nil {
			if err := logEvents(ctx, tx, "lead_interest_events", "interest_id", *interestID, by, [][3]string{{"status", old, "quoted"}}); err != nil {
				return Quotation{}, err
			}
		} else if !errors.Is(err, pgx.ErrNoRows) {
			return Quotation{}, err
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return Quotation{}, err
	}
	return p.GetQuotation(ctx, id)
}

// ReviseQuotation copies a sent quote into a new draft under the same link.
// If a draft revision already exists, that one is returned.
func (p *Postgres) ReviseQuotation(ctx context.Context, id, by int64) (Quotation, error) {
	tx, err := p.pool.Begin(ctx)
	if err != nil {
		return Quotation{}, err
	}
	defer tx.Rollback(ctx) //nolint:errcheck
	var status, token string
	err = tx.QueryRow(ctx, `SELECT status, COALESCE(token, '') FROM quotations WHERE id = $1 FOR UPDATE`, id).Scan(&status, &token)
	if errors.Is(err, pgx.ErrNoRows) {
		return Quotation{}, ErrNotFound
	}
	if err != nil {
		return Quotation{}, err
	}
	if status == "draft" || status == "superseded" || token == "" {
		return Quotation{}, ErrConflict
	}
	var newID int64
	err = tx.QueryRow(ctx, `SELECT id FROM quotations WHERE token = $1 AND status = 'draft' ORDER BY id DESC LIMIT 1`, token).Scan(&newID)
	if errors.Is(err, pgx.ErrNoRows) {
		err = tx.QueryRow(ctx, `INSERT INTO quotations (person_key, interest_id, enquiry_id, template_id, title, university, intake, intro, terms,
				token, revision, revision_of, valid_until, created_by)
			SELECT person_key, interest_id, enquiry_id, template_id, title, university, intake, intro, terms,
				token, (SELECT max(revision) FROM quotations WHERE token = $1) + 1, id, `+nepalToday+` + 30, NULLIF($3, 0)
			FROM quotations WHERE id = $2 RETURNING id`, token, id, by).Scan(&newID)
		if err != nil {
			return Quotation{}, err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO quotation_items (quotation_id, sort, kind, label, paid_to, note, currency, amount, optional, service_id)
			SELECT $1, sort, kind, label, paid_to, note, currency, amount, optional, service_id FROM quotation_items WHERE quotation_id = $2`, newID, id); err != nil {
			return Quotation{}, err
		}
		if err := quoteEvent(ctx, tx, id, by, "revised", "", ""); err != nil {
			return Quotation{}, err
		}
	} else if err != nil {
		return Quotation{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return Quotation{}, err
	}
	return p.GetQuotation(ctx, newID)
}

// RevokeQuotation stops a sent quote's link from showing prices.
func (p *Postgres) RevokeQuotation(ctx context.Context, id, by int64) error {
	return p.quoteStatus(ctx, id, by, "revoked", []string{"sent", "viewed", "accepted", "declined", "expired"})
}

func (p *Postgres) quoteStatus(ctx context.Context, id, by int64, to string, from []string) error {
	tx, err := p.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx) //nolint:errcheck
	var old string
	err = tx.QueryRow(ctx, `UPDATE quotations x SET status = $2, updated_at = now() FROM quotations o
		WHERE x.id = o.id AND x.id = $1 AND x.status = ANY($3) RETURNING o.status`, id, to, from).Scan(&old)
	if errors.Is(err, pgx.ErrNoRows) {
		if _, err := p.GetQuotation(ctx, id); err != nil {
			return err
		}
		return ErrConflict
	}
	if err != nil {
		return err
	}
	if err := quoteEvent(ctx, tx, id, by, "status", old, to); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// MarkQuoteReplyHandled records that staff have dealt with the lead's reply.
func (p *Postgres) MarkQuoteReplyHandled(ctx context.Context, id, by int64) error {
	tx, err := p.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx) //nolint:errcheck
	tag, err := tx.Exec(ctx, `UPDATE quotations SET reply_handled = true, updated_at = now() WHERE id = $1 AND response <> '' AND NOT reply_handled`, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		if _, err := p.GetQuotation(ctx, id); err != nil {
			return err
		}
		return ErrConflict
	}
	if err := quoteEvent(ctx, tx, id, by, "handled", "", ""); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func (p *Postgres) QuotationEvents(ctx context.Context, id int64) ([]Event, error) {
	return p.events(ctx, "quotation_events", "quotation_id", id)
}

// QuotationsByPerson lists a person's quotes, newest first, without old revisions.
func (p *Postgres) QuotationsByPerson(ctx context.Context, key string) ([]Quotation, error) {
	rows, err := p.pool.Query(ctx, `SELECT `+quoteCols+quoteFrom+`WHERE q.person_key = $1 AND q.status <> 'superseded'
		ORDER BY q.created_at DESC, q.id DESC LIMIT 100`, key)
	if err != nil {
		return nil, err
	}
	return p.collectQuotes(ctx, rows, false, true)
}

func (p *Postgres) ListQuotations(ctx context.Context, f QuotationFilter) ([]Quotation, int, error) {
	var w whereBuilder
	w.add("q.status <> 'superseded'")
	switch {
	case f.Status == "open":
		w.add("q.status IN ('sent', 'viewed')")
	case f.Status != "":
		w.add("q.status = ?", f.Status)
	}
	switch f.View {
	case "mine":
		w.add("(q.created_by = ? OR q.sent_by = ? OR i.owner_id = ?)", f.Me, f.Me, f.Me)
	case "drafts":
		w.add("q.status = 'draft' AND q.created_by = ?", f.Me)
	case "not_viewed":
		w.add("q.status = 'sent'")
	case "viewed":
		w.add("q.status = 'viewed' AND q.response = ''")
	case "replies":
		w.add("q.response IN ('accepted', 'question') AND NOT q.reply_handled AND q.status NOT IN ('revoked')")
	case "accepted":
		w.add("q.status = 'accepted' AND NOT EXISTS (SELECT 1 FROM applications a WHERE a.interest_id = q.interest_id)")
	case "expiring":
		w.add("q.status IN ('sent', 'viewed') AND q.valid_until <= " + nepalToday + " + 7")
	}
	if f.CreatedBy > 0 {
		w.add("q.created_by = ?", f.CreatedBy)
	}
	if f.Query != "" {
		like := "%" + f.Query + "%"
		w.add("(q.title ILIKE ? OR q.university ILIKE ? OR pe.name ILIKE ? OR pe.phone ILIKE ? OR pe.email ILIKE ?)", like, like, like, like, like)
	}
	from := quoteFrom + fmt.Sprintf(personJoin, "q")
	var total int
	if err := p.pool.QueryRow(ctx, `SELECT count(*)`+from+w.sql(), w.args...).Scan(&total); err != nil {
		return nil, 0, err
	}
	limit := f.Limit
	if limit <= 0 {
		limit = 50
	}
	args := append(w.args, limit, f.Offset)
	n := len(w.args)
	rows, err := p.pool.Query(ctx, `SELECT `+quoteCols+`, pe.id, pe.name, pe.phone, pe.email`+from+w.sql()+
		` ORDER BY COALESCE(q.responded_at, q.sent_at, q.created_at) DESC, q.id DESC LIMIT $`+strconv.Itoa(n+1)+` OFFSET $`+strconv.Itoa(n+2), args...)
	if err != nil {
		return nil, 0, err
	}
	items, err := p.collectQuotes(ctx, rows, true, false)
	return items, total, err
}

// QuotationByToken is what a shared link shows: the current revision.
// Drafts and old revisions are never served.
func (p *Postgres) QuotationByToken(ctx context.Context, token string) (Quotation, error) {
	q, err := scanQuote(p.pool.QueryRow(ctx, `SELECT `+quoteCols+quoteFrom+`WHERE q.token = $1 AND q.status NOT IN ('draft', 'superseded')
		ORDER BY q.revision DESC LIMIT 1`, token), false)
	if err != nil {
		return q, err
	}
	qs := []Quotation{q}
	err = p.withItems(ctx, qs)
	return qs[0], err
}

// OpenQuotesForPerson lists the person's other live options (sent or viewed, not past their date).
func (p *Postgres) OpenQuotesForPerson(ctx context.Context, key string, exceptID int64) ([]Quotation, error) {
	rows, err := p.pool.Query(ctx, `SELECT `+quoteCols+quoteFrom+`WHERE q.person_key = $1 AND q.id <> $2
		AND q.status IN ('sent', 'viewed', 'accepted') AND (q.valid_until IS NULL OR q.valid_until >= `+nepalToday+`)
		ORDER BY q.sent_at, q.id LIMIT 5`, key, exceptID)
	if err != nil {
		return nil, err
	}
	return p.collectQuotes(ctx, rows, false, true)
}

// RecordQuoteView counts a view by the lead; the first one moves "sent" to "viewed".
func (p *Postgres) RecordQuoteView(ctx context.Context, id int64) error {
	tx, err := p.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx) //nolint:errcheck
	var first bool
	err = tx.QueryRow(ctx, `UPDATE quotations SET view_count = view_count + 1, first_viewed_at = COALESCE(first_viewed_at, now()),
			status = CASE WHEN status = 'sent' THEN 'viewed' ELSE status END
		WHERE id = $1 RETURNING view_count = 1`, id).Scan(&first)
	if err != nil {
		return err
	}
	if first {
		if err := quoteEvent(ctx, tx, id, 0, "viewed", "", ""); err != nil {
			return err
		}
	}
	return tx.Commit(ctx)
}

// RespondQuotation records the lead's answer: accepted, declined or question.
// Accepting or asking puts a follow-up for today on the interest.
// ErrConflict means the quote can no longer be answered.
func (p *Postgres) RespondQuotation(ctx context.Context, id int64, response, note string) error {
	tx, err := p.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx) //nolint:errcheck
	var interestID *int64
	var old string
	err = tx.QueryRow(ctx, `UPDATE quotations x SET
			status = CASE $2 WHEN 'accepted' THEN 'accepted' WHEN 'declined' THEN 'declined' ELSE x.status END,
			response = $2, response_note = $3, responded_at = now(), reply_handled = ($2 = 'declined'), updated_at = now()
		FROM quotations o
		WHERE x.id = o.id AND x.id = $1 AND x.status IN ('sent', 'viewed', 'accepted', 'declined')
			AND (x.valid_until IS NULL OR x.valid_until >= `+nepalToday+`)
		RETURNING x.interest_id, o.status`, id, response, note).Scan(&interestID, &old)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrConflict
	}
	if err != nil {
		return err
	}
	if err := quoteEvent(ctx, tx, id, 0, response, "", note); err != nil {
		return err
	}
	if interestID != nil && response != "declined" {
		var oldFollow *string
		err := tx.QueryRow(ctx, `UPDATE lead_interests x SET next_follow_up = `+nepalToday+`, updated_at = now()
			FROM lead_interests o WHERE x.id = o.id AND x.id = $1 AND x.status NOT IN ('converted', 'dropped')
				AND (x.next_follow_up IS NULL OR x.next_follow_up > `+nepalToday+`)
			RETURNING to_char(o.next_follow_up, 'YYYY-MM-DD')`, *interestID).Scan(&oldFollow)
		if err == nil {
			var today string
			if err := tx.QueryRow(ctx, `SELECT to_char(`+nepalToday+`, 'YYYY-MM-DD')`).Scan(&today); err != nil {
				return err
			}
			if err := logEvents(ctx, tx, "lead_interest_events", "interest_id", *interestID, 0,
				[][3]string{{"follow-up", deref(oldFollow), today}}); err != nil {
				return err
			}
		} else if !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
	}
	return tx.Commit(ctx)
}

// ExpireQuotations closes open quotes whose date has passed.
func (p *Postgres) ExpireQuotations(ctx context.Context) (int64, error) {
	tx, err := p.pool.Begin(ctx)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback(ctx) //nolint:errcheck
	rows, err := tx.Query(ctx, `UPDATE quotations SET status = 'expired', updated_at = now()
		WHERE status IN ('sent', 'viewed') AND valid_until < `+nepalToday+` RETURNING id`)
	if err != nil {
		return 0, err
	}
	ids, err := pgx.CollectRows(rows, pgx.RowTo[int64])
	if err != nil {
		return 0, err
	}
	for _, id := range ids {
		if err := quoteEvent(ctx, tx, id, 0, "status", "", "expired"); err != nil {
			return 0, err
		}
	}
	return int64(len(ids)), tx.Commit(ctx)
}

func (p *Postgres) QuoteStats(ctx context.Context, me int64) (QuoteStats, error) {
	var s QuoteStats
	err := p.pool.QueryRow(ctx, `
		SELECT
			count(*) FILTER (WHERE q.response IN ('accepted', 'question') AND NOT q.reply_handled AND q.status <> 'revoked'),
			count(*) FILTER (WHERE q.response IN ('accepted', 'question') AND NOT q.reply_handled AND q.status <> 'revoked'
				AND (q.sent_by = $1 OR q.created_by = $1 OR i.owner_id = $1)),
			count(*) FILTER (WHERE q.sent_at > now() - interval '30 days'),
			count(*) FILTER (WHERE q.sent_at > now() - interval '30 days' AND q.status = 'accepted'),
			count(*) FILTER (WHERE q.status IN ('sent', 'viewed') AND q.valid_until <= `+nepalToday+` + 7),
			count(*) FILTER (WHERE q.status = 'draft' AND q.created_by = $1),
			COALESCE(avg(q.total_npr) FILTER (WHERE q.sent_at > now() - interval '90 days'), 0)::bigint,
			count(*) FILTER (WHERE q.sent_at > now() - interval '90 days' AND i.budget_npr IS NOT NULL AND q.total_npr > i.budget_npr),
			count(*) FILTER (WHERE q.sent_at > now() - interval '90 days' AND i.budget_npr IS NOT NULL)
		FROM quotations q LEFT JOIN lead_interests i ON i.id = q.interest_id
		WHERE q.status <> 'superseded'`, me).Scan(&s.Replies, &s.MyReplies, &s.Sent30, &s.Accepted30, &s.Expiring, &s.Drafts,
		&s.AverageNPR, &s.OverBudget, &s.SentWithBudget)
	if err != nil {
		return s, err
	}
	rows, err := p.pool.Query(ctx, `
		SELECT COALESCE(sv.name, 'No service'), count(*)::int, count(*) FILTER (WHERE q.status = 'accepted')::int,
			COALESCE(avg(q.total_npr), 0)::bigint
		FROM quotations q LEFT JOIN lead_interests i ON i.id = q.interest_id LEFT JOIN services sv ON sv.id = i.service_id
		WHERE q.sent_at > now() - interval '12 months' AND q.status <> 'superseded'
		GROUP BY 1 ORDER BY 2 DESC LIMIT 20`)
	if err != nil {
		return s, err
	}
	s.ByService, err = pgx.CollectRows(rows, pgx.RowToStructByPos[QuoteServiceStats])
	if s.ByService == nil {
		s.ByService = []QuoteServiceStats{}
	}
	return s, err
}
