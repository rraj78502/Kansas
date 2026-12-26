package store

import (
	"context"
	"errors"
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

// Partners and invoicing. See docs/plans/partners-invoicing.md.

var (
	PartnerKinds     = []string{"university", "college", "school", "aggregator", "other"}
	CommissionStages = []string{"applied", "offer", "deposit", "cas_coe", "visa_granted", "departed", "enrolled"}
	PaymentMethods   = []string{"", "bank", "cash", "card", "wallet", "other"}
)

func Round2(f float64) float64 { return math.Round(f*100) / 100 }

type Partner struct {
	ID             int64               `json:"id"`
	Name           string              `json:"name"`
	Kind           string              `json:"kind"`
	Country        string              `json:"country"`
	City           string              `json:"city"`
	Website        string              `json:"website"`
	AgreementStart *string             `json:"agreementStart"`
	AgreementEnd   *string             `json:"agreementEnd"`
	BillingAddress string              `json:"billingAddress"`
	Notes          string              `json:"notes"`
	Active         bool                `json:"active"`
	CreatedAt      time.Time           `json:"createdAt"`
	UpdatedAt      time.Time           `json:"updatedAt"`
	Applications   int                 `json:"applications"`
	Outstanding    []CurrencyAmount    `json:"outstanding"`
	Contacts       []PartnerContact    `json:"contacts"`
	Commissions    []PartnerCommission `json:"commissions"`
}

type CurrencyAmount struct {
	Currency string  `json:"currency"`
	Amount   float64 `json:"amount"`
}

type PartnerContact struct {
	ID        int64  `json:"id"`
	Name      string `json:"name"`
	Role      string `json:"role"`
	Email     string `json:"email"`
	Phone     string `json:"phone"`
	IsBilling bool   `json:"isBilling"`
}

type PartnerCommission struct {
	ID           int64   `json:"id"`
	PartnerID    int64   `json:"partnerId"`
	ServiceID    *int64  `json:"serviceId"`
	ServiceName  string  `json:"serviceName"`
	Label        string  `json:"label"`
	Basis        string  `json:"basis"`
	Kind         string  `json:"kind"`
	Rate         float64 `json:"rate"`
	Currency     string  `json:"currency"`
	TriggerStage string  `json:"triggerStage"`
	Notes        string  `json:"notes"`
	Active       bool    `json:"active"`
}

const partnerCols = `p.id, p.name, p.kind, p.country, p.city, p.website, to_char(p.agreement_start, 'YYYY-MM-DD'), to_char(p.agreement_end, 'YYYY-MM-DD'),
	p.billing_address, p.notes, p.active, p.created_at, p.updated_at,
	(SELECT count(*)::int FROM applications a WHERE a.partner_id = p.id),
	COALESCE((SELECT json_agg(json_build_object('currency', x.currency, 'amount', x.amount)) FROM (
		SELECT i.currency, sum(i.total - i.paid)::float8 AS amount FROM invoices i
		WHERE i.partner_id = p.id AND i.status IN ('issued', 'part_paid') GROUP BY i.currency) x), '[]')`

func scanPartner(row pgx.Row) (Partner, error) {
	var p Partner
	err := row.Scan(&p.ID, &p.Name, &p.Kind, &p.Country, &p.City, &p.Website, &p.AgreementStart, &p.AgreementEnd,
		&p.BillingAddress, &p.Notes, &p.Active, &p.CreatedAt, &p.UpdatedAt, &p.Applications, &p.Outstanding)
	if errors.Is(err, pgx.ErrNoRows) {
		return p, ErrNotFound
	}
	return p, err
}

func (p *Postgres) ListPartners(ctx context.Context, q string, all bool) ([]Partner, error) {
	where := `WHERE ($1 = '' OR p.name ILIKE '%' || $1 || '%' OR p.country ILIKE '%' || $1 || '%')`
	if !all {
		where += ` AND p.active`
	}
	rows, err := p.pool.Query(ctx, `SELECT `+partnerCols+` FROM partners p `+where+` ORDER BY p.active DESC, lower(p.name)`, strings.TrimSpace(q))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Partner{}
	for rows.Next() {
		pt, err := scanPartner(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, pt)
	}
	return out, rows.Err()
}

func (p *Postgres) GetPartner(ctx context.Context, id int64) (Partner, error) {
	pt, err := scanPartner(p.pool.QueryRow(ctx, `SELECT `+partnerCols+` FROM partners p WHERE p.id = $1`, id))
	if err != nil {
		return pt, err
	}
	rows, err := p.pool.Query(ctx, `SELECT id, name, role, email, phone, is_billing FROM partner_contacts WHERE partner_id = $1 ORDER BY sort, id`, id)
	if err != nil {
		return pt, err
	}
	if pt.Contacts, err = pgx.CollectRows(rows, pgx.RowToStructByPos[PartnerContact]); err != nil {
		return pt, err
	}
	pt.Commissions, err = p.partnerCommissions(ctx, `c.partner_id = $1`, id)
	return pt, err
}

func (p *Postgres) partnerCommissions(ctx context.Context, where string, args ...any) ([]PartnerCommission, error) {
	rows, err := p.pool.Query(ctx, `SELECT c.id, c.partner_id, c.service_id, COALESCE(s.name, ''), c.label, c.basis, c.kind, c.rate::float8, c.currency,
			c.trigger_stage, c.notes, c.active
		FROM partner_commissions c LEFT JOIN services s ON s.id = c.service_id WHERE `+where+` ORDER BY c.active DESC, c.id`, args...)
	if err != nil {
		return nil, err
	}
	out, err := pgx.CollectRows(rows, pgx.RowToStructByPos[PartnerCommission])
	if out == nil {
		out = []PartnerCommission{}
	}
	return out, err
}

// SavePartner inserts (ID 0) or updates the partner's own fields and replaces its contacts.
func (p *Postgres) SavePartner(ctx context.Context, pt *Partner) error {
	tx, err := p.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx) //nolint:errcheck
	if pt.ID == 0 {
		err = tx.QueryRow(ctx, `INSERT INTO partners (name, kind, country, city, website, agreement_start, agreement_end, billing_address, notes, active)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10) RETURNING id`, pt.Name, pt.Kind, pt.Country, pt.City, pt.Website,
			dateOrNil(pt.AgreementStart), dateOrNil(pt.AgreementEnd), pt.BillingAddress, pt.Notes, pt.Active).Scan(&pt.ID)
	} else {
		var tag interface{ RowsAffected() int64 }
		tag, err = tx.Exec(ctx, `UPDATE partners SET name = $2, kind = $3, country = $4, city = $5, website = $6, agreement_start = $7, agreement_end = $8,
			billing_address = $9, notes = $10, active = $11, updated_at = now() WHERE id = $1`, pt.ID, pt.Name, pt.Kind, pt.Country, pt.City, pt.Website,
			dateOrNil(pt.AgreementStart), dateOrNil(pt.AgreementEnd), pt.BillingAddress, pt.Notes, pt.Active)
		if err == nil && tag.RowsAffected() == 0 {
			return ErrNotFound
		}
	}
	if err != nil {
		return uniqueErr(err)
	}
	if _, err := tx.Exec(ctx, `DELETE FROM partner_contacts WHERE partner_id = $1`, pt.ID); err != nil {
		return err
	}
	for i, c := range pt.Contacts {
		if _, err := tx.Exec(ctx, `INSERT INTO partner_contacts (partner_id, name, role, email, phone, is_billing, sort) VALUES ($1, $2, $3, $4, $5, $6, $7)`,
			pt.ID, c.Name, c.Role, c.Email, c.Phone, c.IsBilling, i); err != nil {
			return err
		}
	}
	return tx.Commit(ctx)
}

func (p *Postgres) SavePartnerCommission(ctx context.Context, c *PartnerCommission) error {
	var err error
	if c.ID == 0 {
		err = p.pool.QueryRow(ctx, `INSERT INTO partner_commissions (partner_id, service_id, label, basis, kind, rate, currency, trigger_stage, notes, active)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10) RETURNING id`, c.PartnerID, c.ServiceID, c.Label, c.Basis, c.Kind, c.Rate, c.Currency,
			c.TriggerStage, c.Notes, c.Active).Scan(&c.ID)
	} else {
		var n int64
		err = p.pool.QueryRow(ctx, `UPDATE partner_commissions SET service_id = $3, label = $4, basis = $5, kind = $6, rate = $7, currency = $8,
			trigger_stage = $9, notes = $10, active = $11 WHERE id = $1 AND partner_id = $2 RETURNING id`, c.ID, c.PartnerID, c.ServiceID, c.Label, c.Basis,
			c.Kind, c.Rate, c.Currency, c.TriggerStage, c.Notes, c.Active).Scan(&n)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
	}
	if isFK(err) {
		return &FieldError{Field: "serviceId", Msg: "Unknown service."}
	}
	return err
}

func (p *Postgres) DeletePartnerCommission(ctx context.Context, partnerID, id int64) error {
	tag, err := p.pool.Exec(ctx, `DELETE FROM partner_commissions WHERE id = $1 AND partner_id = $2`, id, partnerID)
	if err == nil && tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return err
}

// ---------- The money side of an application ----------

type InvoiceSchedule struct {
	ID            int64   `json:"id"`
	ApplicationID int64   `json:"applicationId"`
	Description   string  `json:"description"`
	Amount        float64 `json:"amount"`
	Currency      string  `json:"currency"`
	DueStage      string  `json:"dueStage"`
	DueOn         *string `json:"dueOn"`
	InvoiceID     *int64  `json:"invoiceId"`
	InvoiceNumber string  `json:"invoiceNumber"`
}

type AppMoney struct {
	ApplicationID   int64               `json:"applicationId"`
	Stage           string              `json:"stage"`
	ServiceID       int64               `json:"serviceId"`
	PartnerID       *int64              `json:"partnerId"`
	PartnerName     string              `json:"partnerName"`
	TuitionFee      *float64            `json:"tuitionFee"`
	TuitionCurrency string              `json:"tuitionCurrency"`
	Commissions     []PartnerCommission `json:"commissions"`
	Schedules       []InvoiceSchedule   `json:"schedules"`
	Invoices        []Invoice           `json:"invoices"`
}

func (p *Postgres) ApplicationMoney(ctx context.Context, appID int64) (AppMoney, error) {
	m := AppMoney{ApplicationID: appID}
	err := p.pool.QueryRow(ctx, `SELECT a.stage, a.service_id, a.partner_id, COALESCE(pt.name, ''), a.tuition_fee::float8, a.tuition_currency
		FROM applications a LEFT JOIN partners pt ON pt.id = a.partner_id WHERE a.id = $1`, appID).
		Scan(&m.Stage, &m.ServiceID, &m.PartnerID, &m.PartnerName, &m.TuitionFee, &m.TuitionCurrency)
	if errors.Is(err, pgx.ErrNoRows) {
		return m, ErrNotFound
	}
	if err != nil {
		return m, err
	}
	m.Commissions = []PartnerCommission{}
	if m.PartnerID != nil {
		if m.Commissions, err = p.partnerCommissions(ctx, `c.partner_id = $1 AND c.active AND (c.service_id IS NULL OR c.service_id = $2)`,
			*m.PartnerID, m.ServiceID); err != nil {
			return m, err
		}
	}
	if m.Schedules, err = p.schedules(ctx, `s.application_id = $1`, appID); err != nil {
		return m, err
	}
	m.Invoices, _, err = p.ListInvoices(ctx, InvoiceFilter{ApplicationID: appID, Limit: 100})
	return m, err
}

func (p *Postgres) schedules(ctx context.Context, where string, args ...any) ([]InvoiceSchedule, error) {
	rows, err := p.pool.Query(ctx, `SELECT s.id, s.application_id, s.description, s.amount::float8, s.currency, s.due_stage, to_char(s.due_on, 'YYYY-MM-DD'),
			s.invoice_id, COALESCE(i.number, CASE WHEN i.id IS NOT NULL THEN 'draft' ELSE '' END)
		FROM invoice_schedules s LEFT JOIN invoices i ON i.id = s.invoice_id WHERE `+where+` ORDER BY s.due_on NULLS LAST, s.id`, args...)
	if err != nil {
		return nil, err
	}
	out, err := pgx.CollectRows(rows, pgx.RowToStructByPos[InvoiceSchedule])
	if out == nil {
		out = []InvoiceSchedule{}
	}
	return out, err
}

type AppMoneyUpdate struct {
	PartnerID       *int64 // 0 clears
	TuitionFee      *float64
	ClearFee        bool
	TuitionCurrency *string
}

func (p *Postgres) UpdateApplicationMoney(ctx context.Context, appID int64, u AppMoneyUpdate, by int64) error {
	tx, err := p.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx) //nolint:errcheck
	var oldPartner, oldCur string
	var oldFee *float64
	err = tx.QueryRow(ctx, `SELECT COALESCE(pt.name, ''), a.tuition_fee::float8, a.tuition_currency FROM applications a
		LEFT JOIN partners pt ON pt.id = a.partner_id WHERE a.id = $1 FOR UPDATE OF a`, appID).Scan(&oldPartner, &oldFee, &oldCur)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return err
	}
	var partner any = "keep"
	if u.PartnerID != nil {
		partner = nil
		if *u.PartnerID > 0 {
			partner = *u.PartnerID
		}
	}
	if _, err := tx.Exec(ctx, `UPDATE applications SET
			partner_id = CASE WHEN $2::text = 'keep' THEN partner_id ELSE $3::bigint END,
			tuition_fee = CASE WHEN $4 THEN NULL ELSE COALESCE($5, tuition_fee) END,
			tuition_currency = COALESCE($6, tuition_currency), updated_at = now() WHERE id = $1`,
		appID, keepFlag(partner), numOrNil(partner), u.ClearFee, u.TuitionFee, u.TuitionCurrency); err != nil {
		if isFK(err) {
			return &FieldError{Field: "partnerId", Msg: "Unknown partner."}
		}
		return err
	}
	var newPartner, newCur string
	var newFee *float64
	if err := tx.QueryRow(ctx, `SELECT COALESCE(pt.name, ''), a.tuition_fee::float8, a.tuition_currency FROM applications a
		LEFT JOIN partners pt ON pt.id = a.partner_id WHERE a.id = $1`, appID).Scan(&newPartner, &newFee, &newCur); err != nil {
		return err
	}
	fee := func(f *float64, c string) string {
		if f == nil {
			return ""
		}
		return strings.TrimSpace(fmt.Sprintf("%s %.2f", c, *f))
	}
	if err := logApp(ctx, tx, appID, by, [][3]string{{"partner", oldPartner, newPartner}, {"tuition fee", fee(oldFee, oldCur), fee(newFee, newCur)}}); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func (p *Postgres) AddInvoiceSchedule(ctx context.Context, s *InvoiceSchedule, by int64) error {
	err := p.pool.QueryRow(ctx, `INSERT INTO invoice_schedules (application_id, description, amount, currency, due_stage, due_on, created_by)
		VALUES ($1, $2, $3, $4, $5, $6, NULLIF($7, 0)) RETURNING id`, s.ApplicationID, s.Description, s.Amount, s.Currency, s.DueStage, dateOrNil(s.DueOn), by).Scan(&s.ID)
	if isFK(err) {
		return ErrNotFound
	}
	return err
}

// DeleteInvoiceSchedule removes a planned payment that has not been invoiced.
func (p *Postgres) DeleteInvoiceSchedule(ctx context.Context, appID, id int64) error {
	tag, err := p.pool.Exec(ctx, `DELETE FROM invoice_schedules WHERE id = $1 AND application_id = $2 AND invoice_id IS NULL`, id, appID)
	if err == nil && tag.RowsAffected() == 0 {
		return ErrConflict
	}
	return err
}

// ---------- Ready to invoice ----------

type DueItem struct {
	Kind          string   `json:"kind"` // commission | schedule
	ApplicationID int64    `json:"applicationId"`
	PersonName    string   `json:"personName"`
	PartnerID     *int64   `json:"partnerId"`
	PartnerName   string   `json:"partnerName"`
	CommissionID  *int64   `json:"commissionId"`
	ScheduleID    *int64   `json:"scheduleId"`
	Description   string   `json:"description"`
	Amount        *float64 `json:"amount"` // nil: tuition fee not entered yet
	Currency      string   `json:"currency"`
	Stage         string   `json:"stage"`
	Since         string   `json:"since"` // the trigger, in words
}

// InvoicesDue lists commissions whose trigger stage the application has
// reached without a (non-void) commission invoice for that rule, and planned
// student payments that are due (stage reached or date passed) and not invoiced.
func (p *Postgres) InvoicesDue(ctx context.Context) ([]DueItem, error) {
	rows, err := p.pool.Query(ctx, `
		SELECT 'commission', a.id, COALESCE(pe.name, 'Someone'), pt.id, pt.name, c.id, NULL::bigint,
			c.label || CASE WHEN a.university <> '' THEN ' · ' || a.university ELSE '' END,
			CASE WHEN c.kind = 'fixed' THEN c.rate::float8 WHEN a.tuition_fee IS NOT NULL THEN round(a.tuition_fee * c.rate / 100, 2)::float8 END,
			CASE WHEN c.kind = 'fixed' THEN c.currency ELSE a.tuition_currency END, a.stage, 'at ' || c.trigger_stage
		FROM applications a
		JOIN partners pt ON pt.id = a.partner_id
		JOIN partner_commissions c ON c.partner_id = pt.id AND c.active AND (c.service_id IS NULL OR c.service_id = a.service_id)
		LEFT JOIN LATERAL (SELECT e.name FROM enquiries e WHERE e.person_key = a.person_key ORDER BY e.created_at DESC LIMIT 1) pe ON true
		WHERE array_position($1::text[], a.stage) >= array_position($1::text[], c.trigger_stage)
		  AND NOT EXISTS (SELECT 1 FROM invoices i WHERE i.application_id = a.id AND i.commission_id = c.id AND i.status <> 'void')
		UNION ALL
		SELECT 'schedule', a.id, COALESCE(pe.name, 'Someone'), NULL, '', NULL, s.id, s.description, s.amount::float8, s.currency, a.stage,
			CASE WHEN s.due_stage <> '' THEN 'at ' || s.due_stage ELSE 'on ' || to_char(s.due_on, 'YYYY-MM-DD') END
		FROM invoice_schedules s JOIN applications a ON a.id = s.application_id
		LEFT JOIN LATERAL (SELECT e.name FROM enquiries e WHERE e.person_key = a.person_key ORDER BY e.created_at DESC LIMIT 1) pe ON true
		WHERE s.invoice_id IS NULL AND a.stage NOT IN ('withdrawn')
		  AND (s.due_stage <> '' AND array_position($1::text[], a.stage) >= array_position($1::text[], s.due_stage)
		       OR s.due_on IS NOT NULL AND s.due_on <= `+nepalToday+`)
		ORDER BY 1, 2`, StagePath)
	if err != nil {
		return nil, err
	}
	out, err := pgx.CollectRows(rows, pgx.RowToStructByPos[DueItem])
	if out == nil {
		out = []DueItem{}
	}
	return out, err
}

// ---------- Invoices ----------

type InvoiceItem struct {
	Description string  `json:"description"`
	Quantity    float64 `json:"quantity"`
	UnitAmount  float64 `json:"unitAmount"`
	Amount      float64 `json:"amount"`
}

type InvoicePayment struct {
	ID        int64     `json:"id"`
	Amount    float64   `json:"amount"`
	PaidOn    string    `json:"paidOn"`
	Method    string    `json:"method"`
	Reference string    `json:"reference"`
	By        string    `json:"by"`
	CreatedAt time.Time `json:"createdAt"`
}

type Invoice struct {
	ID            int64            `json:"id"`
	Number        *string          `json:"number"`
	Kind          string           `json:"kind"`
	PartnerID     *int64           `json:"partnerId"`
	PartnerName   string           `json:"partnerName"`
	PersonKey     string           `json:"-"`
	PersonName    string           `json:"personName"`
	EnquiryID     *int64           `json:"enquiryId"`
	ApplicationID *int64           `json:"applicationId"`
	CommissionID  *int64           `json:"commissionId"`
	BillTo        string           `json:"billTo"`
	Status        string           `json:"status"`
	Currency      string           `json:"currency"`
	IssueDate     *string          `json:"issueDate"`
	DueDate       *string          `json:"dueDate"`
	TaxLabel      string           `json:"taxLabel"`
	TaxPercent    float64          `json:"taxPercent"`
	Subtotal      float64          `json:"subtotal"`
	Discount      float64          `json:"discount"`
	Tax           float64          `json:"tax"`
	Total         float64          `json:"total"`
	Paid          float64          `json:"paid"`
	Notes         string           `json:"notes"`
	InternalNote  string           `json:"internalNote"`
	VoidReason    string           `json:"voidReason"`
	EmailedAt     *time.Time       `json:"emailedAt"`
	CreatedBy     string           `json:"createdBy"`
	CreatedAt     time.Time        `json:"createdAt"`
	UpdatedAt     time.Time        `json:"updatedAt"`
	Overdue       bool             `json:"overdue"`
	Items         []InvoiceItem    `json:"items,omitempty"`
	Payments      []InvoicePayment `json:"payments,omitempty"`
	ScheduleIDs   []int64          `json:"scheduleIds,omitempty"`
}

const invoiceCols = `i.id, i.number, i.kind, i.partner_id, COALESCE(pt.name, ''), i.person_key, COALESCE(pe.name, ''), pe.id, i.application_id, i.commission_id,
	i.bill_to, i.status, i.currency, to_char(i.issue_date, 'YYYY-MM-DD'), to_char(i.due_date, 'YYYY-MM-DD'), i.tax_label, i.tax_percent::float8,
	i.subtotal::float8, i.discount::float8, i.tax::float8, i.total::float8, i.paid::float8, i.notes, i.internal_note, i.void_reason, i.emailed_at,
	COALESCE(u.name, ''), i.created_at, i.updated_at,
	(i.status IN ('issued', 'part_paid') AND i.due_date < ` + nepalToday + `)`

const invoiceFrom = ` FROM invoices i
	LEFT JOIN partners pt ON pt.id = i.partner_id
	LEFT JOIN admin_users u ON u.id = i.created_by
	LEFT JOIN LATERAL (SELECT e.id, e.name FROM enquiries e WHERE i.person_key <> '' AND e.person_key = i.person_key
		ORDER BY e.created_at DESC, e.id DESC LIMIT 1) pe ON true `

func scanInvoice(row pgx.Row) (Invoice, error) {
	var i Invoice
	err := row.Scan(&i.ID, &i.Number, &i.Kind, &i.PartnerID, &i.PartnerName, &i.PersonKey, &i.PersonName, &i.EnquiryID, &i.ApplicationID, &i.CommissionID,
		&i.BillTo, &i.Status, &i.Currency, &i.IssueDate, &i.DueDate, &i.TaxLabel, &i.TaxPercent,
		&i.Subtotal, &i.Discount, &i.Tax, &i.Total, &i.Paid, &i.Notes, &i.InternalNote, &i.VoidReason, &i.EmailedAt,
		&i.CreatedBy, &i.CreatedAt, &i.UpdatedAt, &i.Overdue)
	if errors.Is(err, pgx.ErrNoRows) {
		return i, ErrNotFound
	}
	return i, err
}

type InvoiceFilter struct {
	Status        string // draft, issued, part_paid, paid, void, open (issued+part_paid), overdue
	Kind          string
	PartnerID     int64
	ApplicationID int64
	Query         string
	Limit, Offset int
}

func (p *Postgres) ListInvoices(ctx context.Context, f InvoiceFilter) ([]Invoice, int, error) {
	var w whereBuilder
	switch f.Status {
	case "":
	case "open":
		w.add(`i.status IN ('issued', 'part_paid')`)
	case "overdue":
		w.add(`i.status IN ('issued', 'part_paid') AND i.due_date < ` + nepalToday)
	default:
		w.add(`i.status = ?`, f.Status)
	}
	if f.Kind != "" {
		w.add(`i.kind = ?`, f.Kind)
	}
	if f.PartnerID > 0 {
		w.add(`i.partner_id = ?`, f.PartnerID)
	}
	if f.ApplicationID > 0 {
		w.add(`i.application_id = ?`, f.ApplicationID)
	}
	if q := strings.TrimSpace(f.Query); q != "" {
		w.add(`(i.number ILIKE '%' || ? || '%' OR pt.name ILIKE '%' || ? || '%' OR pe.name ILIKE '%' || ? || '%' OR i.bill_to ILIKE '%' || ? || '%')`, q, q, q, q)
	}
	where, args := w.sql(), w.args
	var total int
	if err := p.pool.QueryRow(ctx, `SELECT count(*)`+invoiceFrom+where, args...).Scan(&total); err != nil {
		return nil, 0, err
	}
	if f.Limit <= 0 {
		f.Limit = 50
	}
	args = append(args, f.Limit, f.Offset)
	rows, err := p.pool.Query(ctx, `SELECT `+invoiceCols+invoiceFrom+where+fmt.Sprintf(` ORDER BY i.status = 'draft' DESC, i.issue_date DESC NULLS FIRST, i.id DESC LIMIT $%d OFFSET $%d`, len(args)-1, len(args)), args...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	out := []Invoice{}
	for rows.Next() {
		i, err := scanInvoice(rows)
		if err != nil {
			return nil, 0, err
		}
		out = append(out, i)
	}
	return out, total, rows.Err()
}

func (p *Postgres) GetInvoice(ctx context.Context, id int64) (Invoice, error) {
	inv, err := scanInvoice(p.pool.QueryRow(ctx, `SELECT `+invoiceCols+invoiceFrom+`WHERE i.id = $1`, id))
	if err != nil {
		return inv, err
	}
	rows, err := p.pool.Query(ctx, `SELECT description, quantity::float8, unit_amount::float8, amount::float8 FROM invoice_items WHERE invoice_id = $1 ORDER BY sort, id`, id)
	if err != nil {
		return inv, err
	}
	if inv.Items, err = pgx.CollectRows(rows, pgx.RowToStructByPos[InvoiceItem]); err != nil {
		return inv, err
	}
	rows, err = p.pool.Query(ctx, `SELECT ip.id, ip.amount::float8, to_char(ip.paid_on, 'YYYY-MM-DD'), ip.method, ip.reference, COALESCE(u.name, ''), ip.created_at
		FROM invoice_payments ip LEFT JOIN admin_users u ON u.id = ip.created_by WHERE ip.invoice_id = $1 ORDER BY ip.paid_on, ip.id`, id)
	if err != nil {
		return inv, err
	}
	if inv.Payments, err = pgx.CollectRows(rows, pgx.RowToStructByPos[InvoicePayment]); err != nil {
		return inv, err
	}
	rows, err = p.pool.Query(ctx, `SELECT id FROM invoice_schedules WHERE invoice_id = $1`, id)
	if err != nil {
		return inv, err
	}
	inv.ScheduleIDs, err = pgx.CollectRows(rows, pgx.RowTo[int64])
	return inv, err
}

func (p *Postgres) InvoiceEvents(ctx context.Context, id int64) ([]Event, error) {
	return p.events(ctx, "invoice_events", "invoice_id", id)
}

// computeTotals fills item amounts and the invoice totals.
func computeTotals(inv *Invoice) {
	inv.Subtotal = 0
	for k := range inv.Items {
		it := &inv.Items[k]
		it.Amount = Round2(it.Quantity * it.UnitAmount)
		inv.Subtotal += it.Amount
	}
	inv.Subtotal = Round2(inv.Subtotal)
	inv.Discount = Round2(math.Min(inv.Discount, math.Max(inv.Subtotal, 0)))
	inv.Tax = Round2((inv.Subtotal - inv.Discount) * inv.TaxPercent / 100)
	inv.Total = Round2(inv.Subtotal - inv.Discount + inv.Tax)
}

func writeInvoiceItems(ctx context.Context, tx pgx.Tx, inv *Invoice) error {
	if _, err := tx.Exec(ctx, `DELETE FROM invoice_items WHERE invoice_id = $1`, inv.ID); err != nil {
		return err
	}
	for k, it := range inv.Items {
		if _, err := tx.Exec(ctx, `INSERT INTO invoice_items (invoice_id, sort, description, quantity, unit_amount, amount) VALUES ($1, $2, $3, $4, $5, $6)`,
			inv.ID, k, it.Description, it.Quantity, it.UnitAmount, it.Amount); err != nil {
			return err
		}
	}
	return nil
}

// SaveDraftInvoice creates (ID 0) or replaces a draft. scheduleIDs are planned
// payments this invoice covers (client invoices for the same application).
func (p *Postgres) SaveDraftInvoice(ctx context.Context, inv *Invoice, scheduleIDs []int64, by int64) error {
	computeTotals(inv)
	tx, err := p.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx) //nolint:errcheck
	if inv.Kind == "client" && inv.PersonKey == "" && inv.ApplicationID != nil {
		if err := tx.QueryRow(ctx, `SELECT person_key FROM applications WHERE id = $1`, *inv.ApplicationID).Scan(&inv.PersonKey); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return &FieldError{Field: "applicationId", Msg: "Unknown application."}
			}
			return err
		}
	}
	if inv.ID == 0 {
		err = tx.QueryRow(ctx, `INSERT INTO invoices (kind, partner_id, person_key, application_id, commission_id, bill_to, currency, due_date, tax_label,
				tax_percent, subtotal, discount, tax, total, notes, internal_note, created_by)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, NULLIF($17, 0)) RETURNING id`,
			inv.Kind, inv.PartnerID, inv.PersonKey, inv.ApplicationID, inv.CommissionID, inv.BillTo, inv.Currency, dateOrNil(inv.DueDate), inv.TaxLabel,
			inv.TaxPercent, inv.Subtotal, inv.Discount, inv.Tax, inv.Total, inv.Notes, inv.InternalNote, by).Scan(&inv.ID)
		if err == nil {
			err = logEvents(ctx, tx, "invoice_events", "invoice_id", inv.ID, by, [][3]string{{"invoice", "", "draft created"}})
		}
	} else {
		var status string
		if err := tx.QueryRow(ctx, `SELECT status FROM invoices WHERE id = $1 FOR UPDATE`, inv.ID).Scan(&status); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return ErrNotFound
			}
			return err
		}
		if status != "draft" {
			return ErrConflict
		}
		_, err = tx.Exec(ctx, `UPDATE invoices SET partner_id = $2, person_key = $3, application_id = $4, commission_id = $5, bill_to = $6, currency = $7,
				due_date = $8, tax_label = $9, tax_percent = $10, subtotal = $11, discount = $12, tax = $13, total = $14, notes = $15, internal_note = $16,
				updated_at = now() WHERE id = $1`,
			inv.ID, inv.PartnerID, inv.PersonKey, inv.ApplicationID, inv.CommissionID, inv.BillTo, inv.Currency, dateOrNil(inv.DueDate), inv.TaxLabel,
			inv.TaxPercent, inv.Subtotal, inv.Discount, inv.Tax, inv.Total, inv.Notes, inv.InternalNote)
	}
	if err != nil {
		if isFK(err) {
			return &FieldError{Field: "partnerId", Msg: "Unknown partner, application or commission."}
		}
		if strings.Contains(err.Error(), "SQLSTATE 23514") {
			return &FieldError{Field: "kind", Msg: "A commission invoice needs a partner; a client invoice needs a student."}
		}
		return err
	}
	if err := writeInvoiceItems(ctx, tx, inv); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `UPDATE invoice_schedules SET invoice_id = NULL WHERE invoice_id = $1`, inv.ID); err != nil {
		return err
	}
	if len(scheduleIDs) > 0 {
		if inv.ApplicationID == nil {
			return &FieldError{Field: "scheduleIds", Msg: "Planned payments belong to an application."}
		}
		tag, err := tx.Exec(ctx, `UPDATE invoice_schedules SET invoice_id = $1 WHERE id = ANY($2) AND application_id = $3 AND invoice_id IS NULL`,
			inv.ID, scheduleIDs, *inv.ApplicationID)
		if err != nil {
			return err
		}
		if tag.RowsAffected() != int64(len(scheduleIDs)) {
			return &FieldError{Field: "scheduleIds", Msg: "A planned payment is already invoiced."}
		}
	}
	return tx.Commit(ctx)
}

func (p *Postgres) DeleteDraftInvoice(ctx context.Context, id int64) error {
	tag, err := p.pool.Exec(ctx, `DELETE FROM invoices WHERE id = $1 AND status = 'draft'`, id)
	if err == nil && tag.RowsAffected() == 0 {
		return ErrConflict
	}
	return err
}

// IssueInvoice gives a draft its number (PREFIX-YEAR-0001, no gaps) and issue date.
func (p *Postgres) IssueInvoice(ctx context.Context, id int64, prefix, issueDate, dueDate string, by int64) (string, error) {
	tx, err := p.pool.Begin(ctx)
	if err != nil {
		return "", err
	}
	defer tx.Rollback(ctx) //nolint:errcheck
	var status string
	var total float64
	var items int
	if err := tx.QueryRow(ctx, `SELECT status, total::float8, (SELECT count(*) FROM invoice_items WHERE invoice_id = $1)::int FROM invoices WHERE id = $1 FOR UPDATE`,
		id).Scan(&status, &total, &items); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return "", ErrNotFound
		}
		return "", err
	}
	if status != "draft" {
		return "", ErrConflict
	}
	if items == 0 || total <= 0 {
		return "", &FieldError{Field: "items", Msg: "Add at least one line with an amount."}
	}
	year := issueDate[:4]
	var n int
	if err := tx.QueryRow(ctx, `INSERT INTO invoice_counters (year, last) VALUES ($1::int, 1)
		ON CONFLICT (year) DO UPDATE SET last = invoice_counters.last + 1 RETURNING last`, year).Scan(&n); err != nil {
		return "", err
	}
	number := fmt.Sprintf("%s-%s-%04d", prefix, year, n)
	if _, err := tx.Exec(ctx, `UPDATE invoices SET number = $2, status = 'issued', issue_date = $3, due_date = COALESCE($4::date, due_date, $3::date),
		updated_at = now() WHERE id = $1`, id, number, issueDate, dateOrNil(&dueDate)); err != nil {
		return "", uniqueErr(err)
	}
	if err := logEvents(ctx, tx, "invoice_events", "invoice_id", id, by, [][3]string{{"status", "draft", "issued as " + number}}); err != nil {
		return "", err
	}
	return number, tx.Commit(ctx)
}

func refreshPaid(ctx context.Context, tx pgx.Tx, id int64) (string, string, error) {
	var old, now string
	err := tx.QueryRow(ctx, `WITH s AS (SELECT COALESCE(sum(amount), 0) AS paid FROM invoice_payments WHERE invoice_id = $1),
			o AS (SELECT status FROM invoices WHERE id = $1)
		UPDATE invoices i SET paid = s.paid,
			status = CASE WHEN s.paid >= i.total THEN 'paid' WHEN s.paid > 0 THEN 'part_paid' ELSE 'issued' END, updated_at = now()
		FROM s, o WHERE i.id = $1 RETURNING o.status, i.status`, id).Scan(&old, &now)
	return old, now, err
}

// AddInvoicePayment records money received against an issued invoice.
func (p *Postgres) AddInvoicePayment(ctx context.Context, invoiceID int64, pay *InvoicePayment, by int64) error {
	tx, err := p.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx) //nolint:errcheck
	var status, cur string
	var total, paid float64
	if err := tx.QueryRow(ctx, `SELECT status, currency, total::float8, paid::float8 FROM invoices WHERE id = $1 FOR UPDATE`, invoiceID).
		Scan(&status, &cur, &total, &paid); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		return err
	}
	if status != "issued" && status != "part_paid" {
		return ErrConflict
	}
	if pay.Amount > Round2(total-paid)+0.001 {
		return &FieldError{Field: "amount", Msg: fmt.Sprintf("More than the %s %.2f still owed.", cur, total-paid)}
	}
	if err := tx.QueryRow(ctx, `INSERT INTO invoice_payments (invoice_id, amount, paid_on, method, reference, created_by)
		VALUES ($1, $2, $3, $4, $5, NULLIF($6, 0)) RETURNING id`, invoiceID, pay.Amount, pay.PaidOn, pay.Method, pay.Reference, by).Scan(&pay.ID); err != nil {
		return err
	}
	old, now, err := refreshPaid(ctx, tx, invoiceID)
	if err != nil {
		return err
	}
	if err := logEvents(ctx, tx, "invoice_events", "invoice_id", invoiceID, by, [][3]string{
		{"payment", "", fmt.Sprintf("%s %.2f on %s", cur, pay.Amount, pay.PaidOn)}, {"status", old, now}}); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func (p *Postgres) DeleteInvoicePayment(ctx context.Context, invoiceID, paymentID, by int64) error {
	tx, err := p.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx) //nolint:errcheck
	var amount float64
	var on string
	if err := tx.QueryRow(ctx, `DELETE FROM invoice_payments WHERE id = $1 AND invoice_id = $2 RETURNING amount::float8, to_char(paid_on, 'YYYY-MM-DD')`,
		paymentID, invoiceID).Scan(&amount, &on); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		return err
	}
	old, now, err := refreshPaid(ctx, tx, invoiceID)
	if err != nil {
		return err
	}
	if err := logEvents(ctx, tx, "invoice_events", "invoice_id", invoiceID, by, [][3]string{
		{"payment", fmt.Sprintf("%.2f on %s", amount, on), "removed"}, {"status", old, now}}); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// VoidInvoice cancels an issued invoice that has no payments. The number stays used.
func (p *Postgres) VoidInvoice(ctx context.Context, id int64, reason string, by int64) error {
	tx, err := p.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx) //nolint:errcheck
	tag, err := tx.Exec(ctx, `UPDATE invoices SET status = 'void', void_reason = $2, updated_at = now() WHERE id = $1 AND status = 'issued' AND paid = 0`, id, reason)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrConflict
	}
	if _, err := tx.Exec(ctx, `UPDATE invoice_schedules SET invoice_id = NULL WHERE invoice_id = $1`, id); err != nil {
		return err
	}
	if err := logEvents(ctx, tx, "invoice_events", "invoice_id", id, by, [][3]string{{"status", "issued", "void: " + reason}}); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func (p *Postgres) MarkInvoiceEmailed(ctx context.Context, id, by int64, to string) error {
	tx, err := p.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx) //nolint:errcheck
	if _, err := tx.Exec(ctx, `UPDATE invoices SET emailed_at = now() WHERE id = $1`, id); err != nil {
		return err
	}
	if err := logEvents(ctx, tx, "invoice_events", "invoice_id", id, by, [][3]string{{"emailed", "", to}}); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

type InvoiceStats struct {
	Outstanding []CurrencyAmount `json:"outstanding"`
	Overdue     []CurrencyAmount `json:"overdue"`
	Received30  []CurrencyAmount `json:"received30"`
	Drafts      int              `json:"drafts"`
	OverdueN    int              `json:"overdueCount"`
}

func (p *Postgres) InvoiceStats(ctx context.Context) (InvoiceStats, error) {
	var s InvoiceStats
	err := p.pool.QueryRow(ctx, `SELECT
		COALESCE((SELECT json_agg(json_build_object('currency', currency, 'amount', a)) FROM (SELECT currency, sum(total - paid)::float8 a FROM invoices
			WHERE status IN ('issued', 'part_paid') GROUP BY currency ORDER BY currency) x), '[]'),
		COALESCE((SELECT json_agg(json_build_object('currency', currency, 'amount', a)) FROM (SELECT currency, sum(total - paid)::float8 a FROM invoices
			WHERE status IN ('issued', 'part_paid') AND due_date < `+nepalToday+` GROUP BY currency ORDER BY currency) x), '[]'),
		COALESCE((SELECT json_agg(json_build_object('currency', currency, 'amount', a)) FROM (SELECT i.currency, sum(ip.amount)::float8 a
			FROM invoice_payments ip JOIN invoices i ON i.id = ip.invoice_id WHERE ip.paid_on >= `+nepalToday+` - 30 GROUP BY i.currency ORDER BY i.currency) x), '[]'),
		(SELECT count(*)::int FROM invoices WHERE status = 'draft'),
		(SELECT count(*)::int FROM invoices WHERE status IN ('issued', 'part_paid') AND due_date < `+nepalToday+`)`).
		Scan(&s.Outstanding, &s.Overdue, &s.Received30, &s.Drafts, &s.OverdueN)
	return s, err
}

// PersonKeyForEnquiry returns the person key of an enquiry, for a client invoice
// without an application.
func (p *Postgres) PersonKeyForEnquiry(ctx context.Context, enquiryID int64) (string, string, error) {
	var key, name string
	err := p.pool.QueryRow(ctx, `SELECT person_key, name FROM enquiries WHERE id = $1`, enquiryID).Scan(&key, &name)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", "", ErrNotFound
	}
	return key, name, err
}

// PersonEmail returns the latest email for a person (for emailing an invoice).
func (p *Postgres) PersonEmail(ctx context.Context, key string) (string, error) {
	var email string
	err := p.pool.QueryRow(ctx, `SELECT email FROM enquiries WHERE person_key = $1 AND email <> '' ORDER BY created_at DESC LIMIT 1`, key).Scan(&email)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", nil
	}
	return email, err
}
