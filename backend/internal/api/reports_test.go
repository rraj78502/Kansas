package api

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestLastWeek(t *testing.T) {
	at := func(s string) time.Time {
		v, err := time.ParseInLocation("2006-01-02 15:04", s, nepal)
		if err != nil {
			t.Fatal(err)
		}
		return v
	}
	for _, c := range []struct{ now, from, to string }{
		{"2026-12-27 09:00", "2026-12-20", "2026-12-26"}, // Sunday
		{"2026-12-28 09:00", "2026-12-20", "2026-12-26"}, // Monday
		{"2026-12-26 23:59", "2026-12-13", "2026-12-19"}, // Saturday night
		{"2026-12-27 00:05", "2026-12-20", "2026-12-26"}, // just after midnight in Nepal, still Saturday in UTC
	} {
		from, to := lastWeek(at(c.now))
		if dayString(from) != c.from || dayString(to) != c.to {
			t.Errorf("%s: got %s..%s, want %s..%s", c.now, dayString(from), dayString(to), c.from, c.to)
		}
	}
	pf, pt := previousRange(at("2026-11-01 00:00"), at("2026-11-30 00:00"))
	if dayString(pf) != "2026-10-02" || dayString(pt) != "2026-10-31" {
		t.Fatalf("previous: %s..%s", dayString(pf), dayString(pt))
	}
}

func TestReports(t *testing.T) {
	st := testDB(t)
	ctx := context.Background()
	db := st.Pool()
	hash, _ := HashPassword("correct horse battery")
	if _, err := st.CreateUser(ctx, "admin@kansas.test", "Asha Admin", hash, adminRoleID(t, st), false); err != nil {
		t.Fatal(err)
	}
	ids := map[string]int64{}
	for _, role := range []string{"Counsellor", "Manager"} {
		r, err := st.GetRoleByName(ctx, role)
		if err != nil {
			t.Fatal(err)
		}
		u, err := st.CreateUser(ctx, strings.ToLower(role)+"@kansas.test", "Ram "+role, hash, r.ID, false)
		if err != nil {
			t.Fatal(err)
		}
		ids[role] = u.ID
	}
	// A role that may see reports but not invoices.
	var analystRole int64
	if err := db.QueryRow(ctx, `INSERT INTO admin_roles (name, description, permissions) VALUES ('Analyst', '', '{reports.view}') RETURNING id`).Scan(&analystRole); err != nil {
		t.Fatal(err)
	}
	if _, err := st.CreateUser(ctx, "analyst@kansas.test", "Nima Analyst", hash, analystRole, false); err != nil {
		t.Fatal(err)
	}
	mgr, cns := ids["Manager"], ids["Counsellor"]

	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := db.Exec(ctx, sql, args...); err != nil {
			t.Fatalf("%s: %v", sql, err)
		}
	}
	id := func(sql string, args ...any) int64 {
		t.Helper()
		var v int64
		if err := db.QueryRow(ctx, sql, args...).Scan(&v); err != nil {
			t.Fatalf("%s: %v", sql, err)
		}
		return v
	}
	enq := func(name, key, source, country, at string) {
		exec(`INSERT INTO enquiries (name, email, phone, source, country, person_key, created_at) VALUES ($1, '', '', $2, $3, $4, $5::timestamptz)`,
			name, source, country, key, at)
	}
	// November 2026 is the range; October is the period before.
	enq("Sita Rai", "p:sita", "contact", "Australia", "2026-11-05 12:00+05:45")
	enq("Sita Rai", "p:sita", "form", "", "2026-11-20 12:00+05:45") // the same person again
	enq("Ram Thapa", "p:ram", "walk-in", "UK", "2026-11-10 12:00+05:45")
	enq("Hari KC", "p:hari", "contact", "", "2026-11-01 00:10+05:45")  // still 31 Oct in UTC
	enq("Gita Shah", "p:gita", "contact", "", "2026-12-01 00:30+05:45") // still 30 Nov in UTC: not in range
	enq("Mina Gurung", "p:mina", "visa", "Canada", "2026-10-15 12:00+05:45")

	svc := id(`INSERT INTO services (name) VALUES ('Study abroad') RETURNING id`)
	exec(`INSERT INTO lead_interests (person_key, service_id, owner_id, created_at) VALUES ('p:sita', $1, $2, '2026-11-06 12:00+05:45'), ('p:ram', $1, $2, '2026-11-11 12:00+05:45')`, svc, cns)
	app := func(key, country, stage, at string, owner int64) int64 {
		return id(`INSERT INTO applications (person_key, service_id, country, stage, owner_id, created_at) VALUES ($1, $2, $3, $4, $5, $6::timestamptz) RETURNING id`,
			key, svc, country, stage, owner, at)
	}
	a1 := app("p:sita", "Australia", "visa_granted", "2026-11-07 12:00+05:45", cns)
	a2 := app("p:ram", "UK", "withdrawn", "2026-11-15 12:00+05:45", cns)
	a3 := app("p:mina", "Canada", "departed", "2026-10-20 12:00+05:45", mgr)
	stage := func(a int64, to, at string, by int64) {
		exec(`INSERT INTO application_events (application_id, at, by_user, field, old_value, new_value) VALUES ($1, $2::timestamptz, $3, 'stage', '', $4)`, a, at, by, to)
	}
	stage(a1, "documents", "2026-11-07 12:00+05:45", cns)
	stage(a1, "offer", "2026-11-12 12:00+05:45", cns)
	stage(a1, "visa_granted", "2026-11-25 12:00+05:45", cns) // skipped lodging: still counts as lodged
	stage(a2, "documents", "2026-11-15 12:00+05:45", cns)
	stage(a2, "applied", "2026-11-16 12:00+05:45", cns)
	stage(a2, "withdrawn", "2026-11-20 12:00+05:45", cns)
	stage(a3, "documents", "2026-10-20 12:00+05:45", mgr)
	stage(a3, "departed", "2026-11-28 12:00+05:45", mgr)
	exec(`INSERT INTO visas (application_id, person_key, decision, decided_on) VALUES ($1, 'p:sita', 'granted', '2026-11-25'), ($2, 'p:ram', 'refused', '2026-11-18'), ($3, 'p:mina', 'granted', '2026-10-25')`, a1, a2, a3)

	inv := func(number, cur, status string, total, paid float64, issue, due string) int64 {
		return id(`INSERT INTO invoices (number, kind, person_key, currency, status, total, paid, issue_date, due_date) VALUES ($1, 'client', 'p:sita', $2, $3, $4, $5, $6::date, $7::date) RETURNING id`,
			number, cur, status, total, paid, issue, due)
	}
	i1 := inv("INV-1", "NPR", "part_paid", 50000, 20000, "2026-11-08", "2026-11-20")
	i2 := inv("INV-2", "AUD", "paid", 1000, 1000, "2026-10-10", "2026-10-20")
	exec(`INSERT INTO invoices (kind, person_key, currency, status, total) VALUES ('client', 'p:sita', 'NPR', 'draft', 999)`)
	exec(`INSERT INTO invoice_payments (invoice_id, amount, paid_on) VALUES ($1, 20000, '2026-11-09'), ($2, 1000, '2026-10-12')`, i1, i2)

	exec(`INSERT INTO tasks (title, assignee_id, status, done_at, done_by) VALUES ('Call Sita', $1, 'done', '2026-11-10 12:00+05:45', $1)`, cns)
	exec(`INSERT INTO tasks (title, assignee_id, due_on) VALUES ('Chase Ram', $1, '2026-12-01')`, cns)
	exec(`INSERT INTO office_visits (day, number, token, name, phone, person_key, reason, status, assigned_to, finished_at)
		VALUES ('2026-11-09', 1, 'tok-1', 'Ram Thapa', '9841000000', 'p:ram', 'study', 'done', $1, '2026-11-09 11:00+05:45')`, cns)
	exec(`INSERT INTO messages (channel, to_addr, body, status, sent_by, sent_at) VALUES ('sms', '9841000000', 'Hello', 'sent', $1, '2026-11-03 12:00+05:45')`, mgr)

	mailer := &switchMailer{}
	server := New(st, Config{UploadDir: t.TempDir(), Mailer: mailer, PublicURL: "https://kansas.test"}, slog.New(slog.NewTextHandler(io.Discard, nil)))
	srv := httptest.NewServer(server.Handler())
	defer srv.Close()
	login := func(email string) *client {
		jar, _ := cookiejar.New(nil)
		c := &client{t: t, base: srv.URL, http: &http.Client{Jar: jar}}
		if email != "" {
			if code, _ := c.call("POST", "/api/admin/auth/login", `{"email":"`+email+`","password":"correct horse battery"}`); code != 200 {
				t.Fatalf("login %s: %d", email, code)
			}
		}
		return c
	}
	pub, mc, cc, nc := login(""), login("manager@kansas.test"), login("counsellor@kansas.test"), login("analyst@kansas.test")
	num := func(v any) int { f, _ := v.(float64); return int(f) }
	obj := func(v any) map[string]any { m, _ := v.(map[string]any); return m }
	list := func(v any) []map[string]any {
		var r []map[string]any
		for _, x := range v.([]any) {
			r = append(r, x.(map[string]any))
		}
		return r
	}
	counts := func(v any) map[string]int {
		r := map[string]int{}
		for _, x := range list(v) {
			r[x["label"].(string)] = num(x["count"])
		}
		return r
	}
	amountsOf := func(v any) string {
		if v == nil {
			return ""
		}
		var parts []string
		for _, x := range list(v) {
			parts = append(parts, fmt.Sprintf("%s %.0f", x["currency"], x["amount"]))
		}
		return strings.Join(parts, ", ")
	}

	// Who may look.
	if code, _ := pub.call("GET", "/api/admin/reports", ""); code != 401 {
		t.Fatalf("signed out: %d", code)
	}
	if code, _ := cc.call("GET", "/api/admin/reports", ""); code != 403 {
		t.Fatalf("counsellor: %d", code)
	}
	for _, q := range []string{"?from=2026-11-30&to=2026-11-01", "?from=2025-01-01&to=2026-11-30", "?from=bad&to=2026-11-30", "?from=2999-01-01&to=2999-01-02", "?from=2026-11-01"} {
		if code, _ := mc.call("GET", "/api/admin/reports"+q, ""); code != 400 {
			t.Fatalf("bad range %s: %d", q, code)
		}
	}
	code, out := mc.call("GET", "/api/admin/reports", "")
	if code != 200 || out["weekly"] != false || len(out["report"].(map[string]any)["series"].([]any)) != 30 {
		t.Fatalf("default range: %d %v", code, out["range"])
	}

	code, out = mc.call("GET", "/api/admin/reports?from=2026-11-01&to=2026-11-30", "")
	if code != 200 {
		t.Fatalf("report: %d %v", code, out)
	}
	if p := obj(out["previous"]); p["from"] != "2026-10-02" || p["to"] != "2026-10-31" || out["money"] != true {
		t.Fatalf("previous / money: %v %v", p, out["money"])
	}
	rep := obj(out["report"])
	h := obj(rep["headline"])
	if num(h["leads"]) != 3 || num(h["enquiries"]) != 4 || num(h["applications"]) != 2 || num(h["visasGranted"]) != 1 ||
		num(h["visasRefused"]) != 1 || num(h["departed"]) != 1 || amountsOf(h["received"]) != "NPR 20000" {
		t.Fatalf("headline: %v", h)
	}
	ph := obj(out["previousHeadline"])
	if num(ph["leads"]) != 1 || num(ph["applications"]) != 1 || num(ph["visasGranted"]) != 1 || amountsOf(ph["received"]) != "AUD 1000" {
		t.Fatalf("previous headline: %v", ph)
	}
	series := list(rep["series"])
	if len(series) != 30 || series[0]["day"] != "2026-11-01" || num(series[0]["count"]) != 1 || num(series[4]["count"]) != 1 || series[29]["day"] != "2026-11-30" {
		t.Fatalf("series: %v", series)
	}
	if c := counts(rep["bySource"]); c["contact"] != 2 || c["form"] != 1 || c["walk-in"] != 1 || len(c) != 3 {
		t.Fatalf("by source: %v", c)
	}
	if c := counts(rep["byCountry"]); c["Not specified"] != 2 || c["Australia"] != 1 || c["UK"] != 1 {
		t.Fatalf("by country: %v", c)
	}
	src := list(rep["sources"])
	if len(src) != 2 || src[0]["source"] != "contact" || num(src[0]["leads"]) != 2 || num(src[0]["applied"]) != 1 || num(src[0]["granted"]) != 1 ||
		src[1]["source"] != "walk-in" || num(src[1]["leads"]) != 1 || num(src[1]["applied"]) != 1 || num(src[1]["granted"]) != 0 {
		t.Fatalf("sources: %v", src)
	}
	f := obj(rep["funnel"])
	if num(f["leads"]) != 3 || num(f["interest"]) != 2 || num(f["applied"]) != 2 || num(f["offer"]) != 1 || num(f["lodged"]) != 1 || num(f["granted"]) != 1 || num(f["departed"]) != 0 {
		t.Fatalf("funnel: %v", f)
	}
	if c := counts(rep["stagesReached"]); c["documents"] != 2 || c["applied"] != 1 || c["offer"] != 1 || c["visa_granted"] != 1 || c["withdrawn"] != 1 || c["departed"] != 1 || len(c) != 6 {
		t.Fatalf("stages reached: %v", c)
	}
	if c := counts(rep["pipeline"]); c["visa_granted"] != 1 || len(c) != 1 {
		t.Fatalf("pipeline: %v", c)
	}
	vd := list(rep["visaDecisions"])
	if len(vd) != 2 || vd[0]["country"] != "Australia" || num(vd[0]["granted"]) != 1 || vd[1]["country"] != "UK" || num(vd[1]["refused"]) != 1 {
		t.Fatalf("visa decisions: %v", vd)
	}
	team := map[string]map[string]any{}
	for _, r := range list(rep["team"]) {
		team[r["name"].(string)] = r
	}
	c := team["Ram Counsellor"]
	if len(team) != 2 || c == nil || num(c["interests"]) != 2 || num(c["applications"]) != 2 || num(c["stageMoves"]) != 6 || num(c["visasGranted"]) != 1 ||
		num(c["tasksDone"]) != 1 || num(c["tasksOverdue"]) != 1 || num(c["visitorsSeen"]) != 1 || num(c["messagesSent"]) != 0 {
		t.Fatalf("team counsellor: %v (%d rows)", c, len(team))
	}
	if m := team["Ram Manager"]; m == nil || num(m["stageMoves"]) != 1 || num(m["messagesSent"]) != 1 || num(m["applications"]) != 0 {
		t.Fatalf("team manager: %v", m)
	}
	money := obj(rep["money"])
	if amountsOf(money["invoiced"]) != "NPR 50000" || amountsOf(money["received"]) != "NPR 20000" || amountsOf(money["outstanding"]) != "NPR 30000" ||
		amountsOf(money["overdue"]) != "NPR 30000" || num(money["overdueCount"]) != 1 {
		t.Fatalf("money: %v", money)
	}

	// A long range is charted per week, in 7-day blocks from the first day.
	_, out = mc.call("GET", "/api/admin/reports?from=2026-09-01&to=2026-11-30", "")
	series = list(obj(out["report"])["series"])
	if out["weekly"] != true || len(series) != 13 || series[0]["day"] != "2026-09-01" || series[6]["day"] != "2026-10-13" {
		t.Fatalf("weekly series: %v %v", out["weekly"], series)
	}
	total := 0
	for _, s := range series {
		total += num(s["count"])
	}
	if total != 5 {
		t.Fatalf("weekly total: %d", total)
	}

	// Without the invoices permission there are no money figures at all.
	_, out = nc.call("GET", "/api/admin/reports?from=2026-11-01&to=2026-11-30", "")
	if out["money"] != false || obj(out["report"])["money"] != nil || obj(obj(out["report"])["headline"])["received"] != nil {
		t.Fatalf("analyst sees money: %v", out["report"])
	}

	// The weekly summary.
	sunday := time.Date(2026, 11, 29, 9, 0, 0, 0, nepal) // covers 22-28 November
	server.sendWeeklySummaries(ctx, sunday)
	if mailer.count() != 0 {
		t.Fatal("sent with email not set up")
	}
	if code, _ := mc.call("POST", "/api/admin/reports/weekly/send", "{}"); code != 503 {
		t.Fatalf("send to me without email: %d", code)
	}
	code, out = mc.call("GET", "/api/admin/reports/weekly", "")
	if code != 200 || out["emailReady"] != false || out["on"] != true || !strings.Contains(out["body"].(string), "Hello Ram,") {
		t.Fatalf("preview: %d %v", code, out)
	}
	mailer.ready = true
	if code, _ := cc.call("PUT", "/api/admin/auth/weekly-summary", `{"on":false}`); code != 403 {
		t.Fatalf("counsellor turns off: %d", code)
	}
	if code, out := nc.call("PUT", "/api/admin/auth/weekly-summary", `{"on":false}`); code != 200 || out["on"] != false {
		t.Fatalf("analyst turns off: %d %v", code, out)
	}
	for _, day := range []time.Time{sunday.Add(-24 * time.Hour), sunday.Add(-2 * time.Hour), sunday.Add(6 * time.Hour)} {
		server.sendWeeklySummaries(ctx, day) // Saturday, too early, too late
	}
	if mailer.count() != 0 {
		t.Fatal("sent outside Sunday morning")
	}
	server.sendWeeklySummaries(ctx, sunday)
	server.sendWeeklySummaries(ctx, sunday.Add(3*time.Hour)) // once a week only
	to := map[string]string{}
	for _, m := range mailer.sent {
		to[m.To[0]] = m.Subject + "\n" + m.Body
	}
	if len(mailer.sent) != 2 || to["admin@kansas.test"] == "" || to["manager@kansas.test"] == "" {
		t.Fatalf("recipients: %v", to)
	}
	body := to["manager@kansas.test"]
	for _, want := range []string{
		"Weekly summary: 0 leads, 22 Nov to 28 Nov",
		"Hello Ram,",
		"Sun 22 Nov to Sat 28 Nov 2026",
		"Leads (people who enquired): 0 (down 1 from 1)", // the week before: Sita's second enquiry
		"Visas granted: 1 (up 1 from 0)",
		"Visas refused: 0 (down 1 from 1)",
		"Students departed: 1 (up 1 from 0)",
		"Money received: none (the week before: none)",
		"- Australia: 1 granted, 0 refused",
		"- 6 enquiries still marked new after 2 days",
		"- 1 overdue task across the team",
		"- 1 overdue invoice",
		"https://kansas.test/admin/reports?from=2026-11-22&to=2026-11-28",
		"https://kansas.test/admin/account",
	} {
		if !strings.Contains(body, want) {
			t.Errorf("summary lacks %q:\n%s", want, body)
		}
	}
	for _, name := range []string{"Sita", "Thapa", "Mina", "Gurung"} {
		if strings.Contains(body, name) {
			t.Errorf("summary names a student (%s)", name)
		}
	}

	if code, out := mc.call("POST", "/api/admin/reports/weekly/send", "{}"); code != 200 || out["sentTo"] != "manager@kansas.test" || mailer.count() != 3 {
		t.Fatalf("send to me: %d %v", code, out)
	}
}
