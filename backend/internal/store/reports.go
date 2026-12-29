package store

import (
	"context"

	"github.com/jackc/pgx/v5"
)

// ReportRange is an inclusive range of Nepal calendar days, "YYYY-MM-DD".
type ReportRange struct {
	From string `json:"from"`
	To   string `json:"to"`
}

// ReportHeadline is the handful of numbers compared period on period.
type ReportHeadline struct {
	Leads        int              `json:"leads"` // people who enquired
	Enquiries    int              `json:"enquiries"`
	Applications int              `json:"applications"` // applications started
	VisasGranted int              `json:"visasGranted"`
	VisasRefused int              `json:"visasRefused"`
	Departed     int              `json:"departed"`
	Received     []CurrencyAmount `json:"received,omitempty"` // only filled with money
}

// SourceRow follows the people who enquired from one source forward to today.
type SourceRow struct {
	Source  string `json:"source"`
	Leads   int    `json:"leads"`
	Applied int    `json:"applied"`
	Granted int    `json:"granted"`
}

// ReportFunnel counts the people who enquired in the range by the furthest step reached.
type ReportFunnel struct {
	Leads    int `json:"leads"`
	Interest int `json:"interest"`
	Applied  int `json:"applied"`
	Offer    int `json:"offer"`
	Lodged   int `json:"lodged"`
	Granted  int `json:"granted"`
	Departed int `json:"departed"`
}

type VisaDecisionRow struct {
	Country string `json:"country"`
	Granted int    `json:"granted"`
	Refused int    `json:"refused"`
}

// TeamRow is one staff member's activity in the range.
type TeamRow struct {
	UserID       int64  `json:"userId"`
	Name         string `json:"name"`
	Interests    int    `json:"interests"`    // new interests they own
	Applications int    `json:"applications"` // applications started that they own
	StageMoves   int    `json:"stageMoves"`   // stage changes they made
	VisasGranted int    `json:"visasGranted"` // on applications they own
	TasksDone    int    `json:"tasksDone"`
	TasksOverdue int    `json:"tasksOverdue"` // today, not in the range
	VisitorsSeen int    `json:"visitorsSeen"`
	MessagesSent int    `json:"messagesSent"`
}

type ReportMoney struct {
	Invoiced    []CurrencyAmount `json:"invoiced"`
	Received    []CurrencyAmount `json:"received"`
	Outstanding []CurrencyAmount `json:"outstanding"` // today
	Overdue     []CurrencyAmount `json:"overdue"`     // today
	OverdueN    int              `json:"overdueCount"`
}

// Attention is what needs someone today, for the weekly summary.
type Attention struct {
	StaleNew        int `json:"staleNew"` // enquiries still new after 2 days
	OverdueTasks    int `json:"overdueTasks"`
	OverdueInvoices int `json:"overdueInvoices"`
}

// Report is everything on the reports page for one range.
type Report struct {
	Headline      ReportHeadline    `json:"headline"`
	Series        []DayCount        `json:"series"` // enquiries per day, or per week starting that day
	BySource      []LabelCount      `json:"bySource"`
	ByCountry     []LabelCount      `json:"byCountry"`
	Sources       []SourceRow       `json:"sources"`
	Funnel        ReportFunnel      `json:"funnel"`
	StagesReached []LabelCount      `json:"stagesReached"`
	Pipeline      []LabelCount      `json:"pipeline"` // today
	VisaDecisions []VisaDecisionRow `json:"visaDecisions"`
	Team          []TeamRow         `json:"team"`
	Money         *ReportMoney      `json:"money,omitempty"`
}

// ReportStore works the reports out from existing records when asked.
type ReportStore interface {
	ReportHeadline(ctx context.Context, r ReportRange, money bool) (ReportHeadline, error)
	Report(ctx context.Context, r ReportRange, weekly, money bool) (Report, error)
	ReportAttention(ctx context.Context) (Attention, error)
	SetWeeklySummary(ctx context.Context, id int64, on bool) error
}

// inRange is true when the timestamp column falls on a Nepal day in $1..$2.
func inRange(col string) string {
	return `(` + col + ` AT TIME ZONE 'Asia/Kathmandu')::date BETWEEN $1::date AND $2::date`
}

// stageRank orders application stages so "reached offer" includes every later stage.
// A refusal means the visa was lodged.
func stageRank(col string) string {
	return `CASE ` + col + ` WHEN 'documents' THEN 1 WHEN 'applied' THEN 2 WHEN 'offer' THEN 3
		WHEN 'deposit' THEN 4 WHEN 'cas_coe' THEN 5 WHEN 'visa_lodged' THEN 6 WHEN 'visa_refused' THEN 6
		WHEN 'visa_granted' THEN 7 WHEN 'ready_to_fly' THEN 8 WHEN 'departed' THEN 9 WHEN 'enrolled' THEN 10 ELSE 0 END`
}

// enquiryPerson is the person an enquiry belongs to; one without contact details is its own person.
const enquiryPerson = `COALESCE(NULLIF(e.person_key, ''), 'enquiry:' || e.id)`

// reachSQL gives each person's furthest application stage, from the stage history and the stage now.
func reachSQL() string {
	return `SELECT a.person_key, max(GREATEST(` + stageRank("a.stage") + `, COALESCE(` + stageRank("ev.new_value") + `, 0))) AS rank
	FROM applications a
	LEFT JOIN application_events ev ON ev.application_id = a.id AND ev.field = 'stage'
	WHERE a.person_key <> ''
	GROUP BY a.person_key`
}

func (p *Postgres) currencyAmounts(ctx context.Context, sql string, args ...any) ([]CurrencyAmount, error) {
	rows, err := p.pool.Query(ctx, sql, args...)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[CurrencyAmount])
}

func (p *Postgres) reportCounts(ctx context.Context, sql string, args ...any) ([]LabelCount, error) {
	rows, err := p.pool.Query(ctx, sql, args...)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[LabelCount])
}

const receivedSQL = `SELECT i.currency, sum(pm.amount)::float8 FROM invoice_payments pm
	JOIN invoices i ON i.id = pm.invoice_id
	WHERE i.status <> 'void' AND pm.paid_on BETWEEN $1::date AND $2::date
	GROUP BY i.currency ORDER BY i.currency`

func (p *Postgres) ReportHeadline(ctx context.Context, r ReportRange, money bool) (ReportHeadline, error) {
	var h ReportHeadline
	err := p.pool.QueryRow(ctx, `SELECT
		(SELECT count(DISTINCT `+enquiryPerson+`) FROM enquiries e WHERE `+inRange("e.created_at")+`),
		(SELECT count(*) FROM enquiries e WHERE `+inRange("e.created_at")+`),
		(SELECT count(*) FROM applications a WHERE `+inRange("a.created_at")+`),
		(SELECT count(*) FROM visas v WHERE v.decision = 'granted' AND v.decided_on BETWEEN $1::date AND $2::date),
		(SELECT count(*) FROM visas v WHERE v.decision = 'refused' AND v.decided_on BETWEEN $1::date AND $2::date),
		(SELECT count(DISTINCT ev.application_id) FROM application_events ev
		  WHERE ev.field = 'stage' AND ev.new_value = 'departed' AND `+inRange("ev.at")+`)`,
		r.From, r.To).Scan(&h.Leads, &h.Enquiries, &h.Applications, &h.VisasGranted, &h.VisasRefused, &h.Departed)
	if err != nil || !money {
		return h, err
	}
	h.Received, err = p.currencyAmounts(ctx, receivedSQL, r.From, r.To)
	return h, err
}

func (p *Postgres) Report(ctx context.Context, r ReportRange, weekly, money bool) (Report, error) {
	var rep Report
	var err error
	if rep.Headline, err = p.ReportHeadline(ctx, r, money); err != nil {
		return rep, err
	}

	// Enquiries per day, or per 7-day block counted from the first day, with empty ones.
	step := "1"
	if weekly {
		step = "7"
	}
	rows, err := p.pool.Query(ctx, `
		WITH slots AS (
			SELECT d::date AS start, LEAST(d::date + `+step+` - 1, $2::date) AS finish
			FROM generate_series($1::date, $2::date, interval '`+step+` day') d
		)
		SELECT to_char(s.start, 'YYYY-MM-DD'), count(e.id)::int FROM slots s
		LEFT JOIN enquiries e ON (e.created_at AT TIME ZONE 'Asia/Kathmandu')::date BETWEEN s.start AND s.finish
		GROUP BY s.start ORDER BY s.start`, r.From, r.To)
	if err != nil {
		return rep, err
	}
	if rep.Series, err = pgx.CollectRows(rows, pgx.RowToStructByPos[DayCount]); err != nil {
		return rep, err
	}

	if rep.BySource, err = p.reportCounts(ctx, `SELECT e.source, count(*)::int FROM enquiries e
		WHERE `+inRange("e.created_at")+` GROUP BY 1 ORDER BY 2 DESC, 1`, r.From, r.To); err != nil {
		return rep, err
	}
	if rep.ByCountry, err = p.reportCounts(ctx, `SELECT COALESCE(NULLIF(e.country, ''), 'Not specified'), count(*)::int
		FROM enquiries e WHERE `+inRange("e.created_at")+` GROUP BY 1 ORDER BY 2 DESC, 1 LIMIT 10`, r.From, r.To); err != nil {
		return rep, err
	}

	// The cohort: each person who enquired in the range, with the source of their first enquiry in it.
	cohort := `WITH cohort AS (
			SELECT DISTINCT ON (` + enquiryPerson + `) ` + enquiryPerson + ` AS person, e.source
			FROM enquiries e WHERE ` + inRange("e.created_at") + `
			ORDER BY ` + enquiryPerson + `, e.created_at, e.id
		), reach AS (` + reachSQL() + `)`
	rows, err = p.pool.Query(ctx, cohort+`
		SELECT c.source, count(*)::int, count(rc.person_key)::int, count(*) FILTER (WHERE rc.rank >= 7)::int
		FROM cohort c LEFT JOIN reach rc ON rc.person_key = c.person
		GROUP BY c.source ORDER BY 2 DESC, 1`, r.From, r.To)
	if err != nil {
		return rep, err
	}
	if rep.Sources, err = pgx.CollectRows(rows, pgx.RowToStructByPos[SourceRow]); err != nil {
		return rep, err
	}
	f := &rep.Funnel
	if err = p.pool.QueryRow(ctx, cohort+`
		SELECT count(*)::int,
			count(*) FILTER (WHERE EXISTS (SELECT 1 FROM lead_interests li WHERE li.person_key = c.person))::int,
			count(rc.person_key)::int,
			count(*) FILTER (WHERE rc.rank >= 3)::int,
			count(*) FILTER (WHERE rc.rank >= 6)::int,
			count(*) FILTER (WHERE rc.rank >= 7)::int,
			count(*) FILTER (WHERE rc.rank >= 9)::int
		FROM cohort c LEFT JOIN reach rc ON rc.person_key = c.person`, r.From, r.To).
		Scan(&f.Leads, &f.Interest, &f.Applied, &f.Offer, &f.Lodged, &f.Granted, &f.Departed); err != nil {
		return rep, err
	}

	if rep.StagesReached, err = p.reportCounts(ctx, `SELECT ev.new_value, count(DISTINCT ev.application_id)::int
		FROM application_events ev WHERE ev.field = 'stage' AND `+inRange("ev.at")+`
		GROUP BY 1 ORDER BY min(`+stageRank("ev.new_value")+`), 1`, r.From, r.To); err != nil {
		return rep, err
	}
	if rep.Pipeline, err = p.reportCounts(ctx, `SELECT a.stage, count(*)::int FROM applications a
		WHERE a.stage NOT IN ('departed', 'enrolled', 'visa_refused', 'withdrawn')
		GROUP BY 1 ORDER BY min(`+stageRank("a.stage")+`), 1`); err != nil {
		return rep, err
	}

	rows, err = p.pool.Query(ctx, `SELECT COALESCE(NULLIF(a.country, ''), 'Not specified'),
			count(*) FILTER (WHERE v.decision = 'granted')::int, count(*) FILTER (WHERE v.decision = 'refused')::int
		FROM visas v JOIN applications a ON a.id = v.application_id
		WHERE v.decision IN ('granted', 'refused') AND v.decided_on BETWEEN $1::date AND $2::date
		GROUP BY 1 ORDER BY 2 + 3 DESC, 1`, r.From, r.To)
	if err != nil {
		return rep, err
	}
	if rep.VisaDecisions, err = pgx.CollectRows(rows, pgx.RowToStructByPos[VisaDecisionRow]); err != nil {
		return rep, err
	}

	rows, err = p.pool.Query(ctx, `SELECT * FROM (SELECT u.id, u.name,
			(SELECT count(*) FROM lead_interests li WHERE li.owner_id = u.id AND `+inRange("li.created_at")+`)::int AS c1,
			(SELECT count(*) FROM applications a WHERE a.owner_id = u.id AND `+inRange("a.created_at")+`)::int AS c2,
			(SELECT count(*) FROM application_events ev WHERE ev.by_user = u.id AND ev.field = 'stage' AND `+inRange("ev.at")+`)::int AS c3,
			(SELECT count(*) FROM visas v JOIN applications a ON a.id = v.application_id
			  WHERE a.owner_id = u.id AND v.decision = 'granted' AND v.decided_on BETWEEN $1::date AND $2::date)::int AS c4,
			(SELECT count(*) FROM tasks t WHERE t.done_by = u.id AND t.status = 'done' AND `+inRange("t.done_at")+`)::int AS c5,
			(SELECT count(*) FROM tasks t WHERE t.assignee_id = u.id AND t.status = 'open' AND t.due_on < `+nepalToday+`)::int AS c6,
			(SELECT count(*) FROM office_visits o WHERE o.assigned_to = u.id AND o.status = 'done' AND `+inRange("o.finished_at")+`)::int AS c7,
			(SELECT count(*) FROM messages m WHERE m.sent_by = u.id AND m.status = 'sent' AND `+inRange("m.sent_at")+`)::int AS c8
		FROM admin_users u) t
		WHERE c1 + c2 + c3 + c4 + c5 + c6 + c7 + c8 > 0
		ORDER BY t.name, t.id`, r.From, r.To)
	if err != nil {
		return rep, err
	}
	if rep.Team, err = pgx.CollectRows(rows, pgx.RowToStructByPos[TeamRow]); err != nil {
		return rep, err
	}

	if money {
		m := &ReportMoney{}
		if m.Invoiced, err = p.currencyAmounts(ctx, `SELECT currency, sum(total)::float8 FROM invoices
			WHERE status NOT IN ('draft', 'void') AND issue_date BETWEEN $1::date AND $2::date
			GROUP BY currency ORDER BY currency`, r.From, r.To); err != nil {
			return rep, err
		}
		m.Received = rep.Headline.Received
		if m.Outstanding, err = p.currencyAmounts(ctx, `SELECT currency, sum(total - paid)::float8 FROM invoices
			WHERE status IN ('issued', 'part_paid') GROUP BY currency ORDER BY currency`); err != nil {
			return rep, err
		}
		if m.Overdue, err = p.currencyAmounts(ctx, `SELECT currency, sum(total - paid)::float8 FROM invoices
			WHERE status IN ('issued', 'part_paid') AND due_date < `+nepalToday+` GROUP BY currency ORDER BY currency`); err != nil {
			return rep, err
		}
		if err = p.pool.QueryRow(ctx, `SELECT count(*) FROM invoices
			WHERE status IN ('issued', 'part_paid') AND due_date < `+nepalToday).Scan(&m.OverdueN); err != nil {
			return rep, err
		}
		rep.Money = m
	}
	return rep, nil
}

func (p *Postgres) ReportAttention(ctx context.Context) (Attention, error) {
	var a Attention
	err := p.pool.QueryRow(ctx, `SELECT
		(SELECT count(*) FROM enquiries WHERE status = 'new' AND created_at < now() - interval '2 days'),
		(SELECT count(*) FROM tasks WHERE status = 'open' AND due_on < `+nepalToday+`),
		(SELECT count(*) FROM invoices WHERE status IN ('issued', 'part_paid') AND due_date < `+nepalToday+`)`).
		Scan(&a.StaleNew, &a.OverdueTasks, &a.OverdueInvoices)
	return a, err
}
