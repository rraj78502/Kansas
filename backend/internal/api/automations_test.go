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

	"github.com/rraj78502/Kansas/backend/internal/store"
)

func TestRunStatus(t *testing.T) {
	st := func(o ...string) []store.RunStep {
		out := []store.RunStep{}
		for _, x := range o {
			out = append(out, store.RunStep{Outcome: x})
		}
		return out
	}
	for _, c := range []struct {
		steps []store.RunStep
		want  string
	}{
		{st("done", "skipped"), "done"},
		{st("done", "failed"), "partly"},
		{st("skipped", "failed"), "partly"},
		{st("failed"), "failed"},
	} {
		if got := runStatus(c.steps); got != c.want {
			t.Errorf("%v: got %s, want %s", c.steps, got, c.want)
		}
	}
}

func TestAutomations(t *testing.T) {
	st := testDB(t)
	ctx := context.Background()
	db := st.Pool()
	hash, _ := HashPassword("correct horse battery")
	if _, err := st.CreateUser(ctx, "admin@kansas.test", "Asha Admin", hash, adminRoleID(t, st), false); err != nil {
		t.Fatal(err)
	}
	user := func(email, name, role string) int64 {
		r, err := st.GetRoleByName(ctx, role)
		if err != nil {
			t.Fatal(err)
		}
		u, err := st.CreateUser(ctx, email, name, hash, r.ID, false)
		if err != nil {
			t.Fatal(err)
		}
		return u.ID
	}
	mgr := user("manager@kansas.test", "Maya Manager", "Manager")
	ram := user("ram@kansas.test", "Ram Thapa", "Counsellor")
	hari := user("hari@kansas.test", "Hari KC", "Counsellor")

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
	str := func(sql string, args ...any) string {
		t.Helper()
		var v string
		if err := db.QueryRow(ctx, sql, args...).Scan(&v); err != nil {
			t.Fatalf("%s: %v", sql, err)
		}
		return v
	}
	welcome := id(`INSERT INTO message_templates (name, channel, body) VALUES ('Welcome SMS', 'sms', 'Namaste {{first_name}}, {{staff_name}} from {{office_short}} will call you.') RETURNING id`)
	congrats := id(`INSERT INTO message_templates (name, channel, subject, body) VALUES ('Visa congrats', 'email', 'Congratulations {{first_name}}', 'Your {{country}} visa is granted. {{staff_name}}') RETURNING id`)

	mailer := &switchMailer{}
	sms := &fakeSMS{ready: true}
	server := New(st, Config{UploadDir: t.TempDir(), Mailer: mailer, SMS: sms, PublicURL: "https://kansas.test", RateLimit: 100, RateWindow: time.Minute},
		slog.New(slog.NewTextHandler(io.Discard, nil)))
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
	pub, mc, cc := login(""), login("manager@kansas.test"), login("ram@kansas.test")
	num := func(v any) int { f, _ := v.(float64); return int(f) }
	obj := func(v any) map[string]any { m, _ := v.(map[string]any); return m }
	list := func(v any) []any { l, _ := v.([]any); return l }

	// Permissions.
	if code, _ := pub.call("GET", "/api/admin/automations", ""); code != 401 {
		t.Fatalf("anonymous: %d", code)
	}
	if code, _ := cc.call("GET", "/api/admin/automations", ""); code != 403 {
		t.Fatalf("counsellor: %d", code)
	}
	code, out := mc.call("GET", "/api/admin/automations", "")
	if code != 200 || len(list(out["staff"])) != 4 || len(list(out["automations"])) != 0 || out["sms"] != true {
		t.Fatalf("list: %d %v", code, out)
	}

	// Validation.
	code, out = mc.call("POST", "/api/admin/automations", fmt.Sprintf(`{"name":"x","trigger":"stage","conditions":{"stages":[]},
		"steps":[{"type":"assign","staffIds":[99999]},{"type":"task","title":"Call {{nickname}}","dueDays":90},{"type":"message","templateId":0},{"type":"assign","staffIds":[%d]}]}`, ram))
	fields := obj(out["fields"])
	for _, k := range []string{"name", "conditions.stages", "steps.0.staffIds", "steps.1.title", "steps.1.dueDays", "steps.2.templateId", "steps.3.type"} {
		if fields[k] == nil {
			t.Errorf("validation: no error for %s: %d %v", k, code, fields)
		}
	}
	if code, out = mc.call("POST", "/api/admin/automations", `{"name":"Too many","trigger":"new_enquiry","steps":[{"type":"task","title":"a"},{"type":"task","title":"a"},{"type":"task","title":"a"},{"type":"task","title":"a"},{"type":"task","title":"a"},{"type":"task","title":"a"}]}`); code != 400 || obj(out["fields"])["steps"] == nil {
		t.Fatalf("six steps: %d %v", code, out)
	}

	// Rule A: new enquiries from the contact form about Australia.
	ruleA := fmt.Sprintf(`{"name":"Welcome Australia enquiries","trigger":"new_enquiry","conditions":{"sources":["contact"],"countries":[" AU "]},
		"steps":[{"type":"assign","staffIds":[%d,%d,%d]},{"type":"message","templateId":%d},{"type":"task","title":"Call {{first_name}}","kind":"call","priority":"high","dueDays":1}]}`,
		ram, hari, ram, welcome)
	code, out = mc.call("POST", "/api/admin/automations", ruleA)
	if code != 201 || out["enabled"] != false || out["activeSince"] != nil {
		t.Fatalf("create A: %d %v", code, out)
	}
	a := num(out["id"])
	if ids := list(obj(list(out["steps"])[0])["staffIds"]); len(ids) != 2 {
		t.Fatalf("duplicate staff not removed: %v", ids)
	}
	if cs := list(obj(out["conditions"])["countries"]); len(cs) != 1 || cs[0] != "AU" {
		t.Fatalf("countries: %v", cs)
	}

	// An old matching enquiry counts in the preview but is never handled.
	exec(`INSERT INTO enquiries (name, email, phone, source, country, created_at) VALUES ('Old Lead', '', '9841999999', 'contact', 'Australia', now() - interval '10 days')`)
	exec(`INSERT INTO enquiries (name, email, phone, source, country, created_at) VALUES ('Old Canada', '', '9841999998', 'contact', 'Canada', now() - interval '10 days')`)
	if code, out = mc.call("POST", "/api/admin/automations/preview", `{"trigger":"new_enquiry","conditions":{"sources":["contact"],"countries":["australia"]}}`); code != 200 || num(out["count"]) != 1 {
		t.Fatalf("preview: %d %v", code, out)
	}
	if code, out = mc.call("POST", "/api/admin/automations/preview", `{"trigger":"new_enquiry","conditions":{}}`); num(out["count"]) != 2 {
		t.Fatalf("preview any: %d %v", code, out)
	}

	submit := func(name, email, phone, country string) {
		t.Helper()
		body := fmt.Sprintf(`{"name":%q,"email":%q,"phone":%q,"country":%q,"visaType":"Student Visa","source":"contact"}`, name, email, phone, country)
		if code, out := pub.call("POST", "/api/enquiries", body); code != 201 {
			t.Fatalf("submit %s: %d %v", name, code, out)
		}
	}
	// Records are handled 5 seconds after they're saved: make them older.
	settle := func() {
		exec(`UPDATE enquiries SET created_at = created_at - interval '10 seconds' WHERE created_at > now() - interval '1 minute'`)
		exec(`UPDATE application_events SET at = at - interval '10 seconds' WHERE at > now() - interval '1 minute'`)
	}

	// Switched off: nothing happens.
	submit("Early Bird", "early@example.com", "9841000009", "Australia")
	settle()
	server.automationTick(ctx)
	if n := id(`SELECT count(*) FROM automation_runs`); n != 0 {
		t.Fatalf("runs while off: %d", n)
	}
	exec(`UPDATE enquiries SET created_at = now() - interval '1 hour' WHERE name = 'Early Bird'`)

	if code, out = mc.call("PUT", fmt.Sprintf("/api/admin/automations/%d/enabled", a), `{"on":true}`); code != 200 || out["enabled"] != true || out["activeSince"] == nil {
		t.Fatalf("switch on: %d %v", code, out)
	}

	submit("Sita Rai", "sita@example.com", "+977 984-1000001", "Australia")
	submit("Gita Shah", "gita@example.com", "9841000002", "Canada")
	submit("Sita Rai", "sita@example.com", "9841000001", "Australia") // the same person again
	submit("Mina Gurung", "mina@example.com", "9841000004", "australia")
	submit("Nabin Shrestha", "nabin@example.com", "01-4000000", "Australia") // landline: no SMS
	exec(`UPDATE enquiries SET created_at = created_at - interval '10 seconds' WHERE created_at > now() - interval '1 minute' AND name <> 'Early Bird'`)
	exec(`UPDATE automations SET active_since = active_since - interval '10 seconds'`)
	server.automationTick(ctx)

	if n := id(`SELECT count(*) FROM automation_runs WHERE automation_id = $1`, a); n != 4 {
		t.Fatalf("runs: %d", n)
	}
	enqID := func(name string, nth int) int64 {
		return id(`SELECT id FROM enquiries WHERE name = $1 ORDER BY id OFFSET $2 LIMIT 1`, name, nth)
	}
	run := func(e int64) (string, []store.RunStep) {
		t.Helper()
		var status string
		var steps []store.RunStep
		if err := db.QueryRow(ctx, `SELECT status, steps FROM automation_runs WHERE enquiry_id = $1`, e).Scan(&status, &steps); err != nil {
			t.Fatalf("run for %d: %v", e, err)
		}
		return status, steps
	}
	outcomes := func(steps []store.RunStep) string {
		var b []string
		for _, s := range steps {
			b = append(b, s.Type+":"+s.Outcome)
		}
		return strings.Join(b, " ")
	}

	sita1, sita2, mina, nabin := enqID("Sita Rai", 0), enqID("Sita Rai", 1), enqID("Mina Gurung", 0), enqID("Nabin Shrestha", 0)
	status, steps := run(sita1)
	if status != "done" || outcomes(steps) != "assign:done message:done task:done" {
		t.Fatalf("sita 1: %s %+v", status, steps)
	}
	if steps[0].Note != "Given to Ram Thapa." || steps[1].Note != "“Welcome SMS” sent to 9841000001." {
		t.Fatalf("sita 1 notes: %+v", steps)
	}
	status, steps = run(sita2)
	if status != "done" || outcomes(steps) != "assign:skipped message:skipped task:done" || !strings.Contains(steps[0].Note, "Ram Thapa") {
		t.Fatalf("sita 2: %s %+v", status, steps)
	}
	status, steps = run(mina)
	if status != "done" || steps[0].Note != "Given to Hari KC." {
		t.Fatalf("mina takes the next turn: %s %+v", status, steps)
	}
	status, steps = run(nabin)
	if status != "partly" || outcomes(steps) != "assign:done message:failed task:done" || !strings.Contains(steps[1].Note, "Nepali mobile") || steps[0].Note != "Given to Ram Thapa." {
		t.Fatalf("nabin: %s %+v", status, steps)
	}

	// What the steps did.
	if owner := id(`SELECT owner_id FROM lead_interests WHERE enquiry_id = $1`, sita1); owner != ram {
		t.Fatalf("sita's owner: %d", owner)
	}
	if ev := str(`SELECT new_value FROM lead_interest_events WHERE field = 'owner' ORDER BY id LIMIT 1`); ev != "Ram Thapa (automation)" {
		t.Fatalf("owner history: %q", ev)
	}
	if got := strings.Join(sms.sent, "\n"); got != "9841000001|Namaste Sita, Ram Thapa from Kansas Study Consulting will call you.\n9841000004|Namaste Mina, Hari KC from Kansas Study Consulting will call you." {
		t.Fatalf("sms: %q", got)
	}
	tomorrow := nepalDate(time.Now()).AddDate(0, 0, 1).Format("2006-01-02")
	if n := id(`SELECT count(*) FROM tasks WHERE title = 'Call Sita' AND assignee_id = $1 AND kind = 'call' AND priority = 'high' AND due_on = $2::date`, ram, tomorrow); n != 2 {
		t.Fatalf("sita's tasks: %d", n)
	}
	if n := id(`SELECT count(*) FROM tasks WHERE title = 'Call Mina' AND assignee_id = $1`, hari); n != 1 {
		t.Fatalf("mina's task: %d", n)
	}
	code, out = mc.call("GET", fmt.Sprintf("/api/admin/messages?enquiry=%d", sita1), "")
	if items := list(out["items"]); len(items) != 1 || obj(items[0])["sentByName"] != "Automation: Welcome Australia enquiries" || num(obj(items[0])["automationId"]) != a {
		t.Fatalf("message log: %d %v", code, out)
	}

	// Once only, however often the job runs.
	server.automationTick(ctx)
	if n := id(`SELECT count(*) FROM automation_runs`); n != 4 {
		t.Fatalf("ran again: %d", n)
	}

	// The rule's page shows its runs, newest first, with names.
	code, out = mc.call("GET", fmt.Sprintf("/api/admin/automations/%d", a), "")
	runs := list(out["runs"])
	if code != 200 || len(runs) != 4 || obj(out["automation"])["runs30"] != float64(4) || obj(out["automation"])["problems30"] != float64(1) {
		t.Fatalf("get A: %d %v", code, out)
	}
	names := map[string]bool{}
	for _, r := range runs {
		names[obj(r)["personName"].(string)] = true
	}
	if !names["Sita Rai"] || !names["Nabin Shrestha"] || names["Gita Shah"] || names["Early Bird"] {
		t.Fatalf("run names: %v", names)
	}

	// Rule B: when a visa is granted.
	code, out = mc.call("POST", "/api/admin/automations", fmt.Sprintf(`{"name":"Visa granted","trigger":"stage","conditions":{"stages":["visa_granted"]},
		"steps":[{"type":"assign","staffIds":[%d]},{"type":"task","title":"Pre-departure briefing for {{first_name}}","assigneeId":%d},{"type":"message","templateId":%d}]}`, hari, mgr, congrats))
	if code != 201 {
		t.Fatalf("create B: %d %v", code, out)
	}
	b := num(out["id"])
	key := str(`SELECT person_key FROM enquiries WHERE id = $1`, sita1)
	app := id(`INSERT INTO applications (person_key, enquiry_id, service_id, country, course, stage, owner_id) VALUES ($1, $2, 1, 'Australia', 'Nursing', 'cas_coe', $3) RETURNING id`, key, sita1, ram)
	// Granted before the rule was on: not handled.
	exec(`INSERT INTO application_events (application_id, at, field, old_value, new_value) VALUES ($1, now() - interval '1 hour', 'stage', 'cas_coe', 'visa_granted')`, app)
	if code, out = mc.call("PUT", fmt.Sprintf("/api/admin/automations/%d/enabled", b), `{"on":true}`); code != 200 {
		t.Fatalf("switch on B: %d %v", code, out)
	}
	exec(`UPDATE automations SET active_since = active_since - interval '30 seconds' WHERE id = $1`, b)
	server.automationTick(ctx)
	if n := id(`SELECT count(*) FROM automation_runs WHERE automation_id = $1`, b); n != 0 {
		t.Fatalf("B ran for an old change: %d", n)
	}
	mailer.ready = true
	granted := "visa_granted"
	if _, err := st.UpdateApplication(ctx, app, store.ApplicationUpdate{Stage: &granted, Override: true, OverrideReason: "test"}, mgr); err != nil {
		t.Fatal(err)
	}
	settle()
	server.automationTick(ctx)
	var bStatus string
	var bSteps []store.RunStep
	if err := db.QueryRow(ctx, `SELECT status, steps FROM automation_runs WHERE automation_id = $1 AND application_id = $2`, b, app).Scan(&bStatus, &bSteps); err != nil {
		t.Fatal(err)
	}
	if bStatus != "done" || outcomes(bSteps) != "assign:skipped task:done message:done" {
		t.Fatalf("B run: %s %+v", bStatus, bSteps)
	}
	if n := id(`SELECT count(*) FROM tasks WHERE application_id = $1 AND title = 'Pre-departure briefing for Sita' AND assignee_id = $2 AND due_on = $3::date`,
		app, mgr, nepalDay(time.Now())); n != 1 {
		t.Fatalf("B task: %d", n)
	}
	mailer.mu.Lock()
	sent := mailer.sent
	mailer.mu.Unlock()
	if len(sent) != 1 || sent[0].To[0] != "sita@example.com" || sent[0].Subject != "Congratulations Sita" ||
		sent[0].Body != "Your Australia visa is granted. Ram Thapa" || sent[0].ReplyTo != "ram@kansas.test" {
		t.Fatalf("B email: %+v", sent)
	}
	// Back and forth between stages: still once.
	back := "cas_coe"
	st.UpdateApplication(ctx, app, store.ApplicationUpdate{Stage: &back, Override: true}, mgr)    //nolint:errcheck
	st.UpdateApplication(ctx, app, store.ApplicationUpdate{Stage: &granted, Override: true}, mgr) //nolint:errcheck
	settle()
	server.automationTick(ctx)
	if n := id(`SELECT count(*) FROM automation_runs WHERE automation_id = $1`, b); n != 1 {
		t.Fatalf("B ran twice: %d", n)
	}

	// An archived template stops a rule being switched on.
	if code, _ = mc.call("PUT", fmt.Sprintf("/api/admin/automations/%d/enabled", a), `{"on":false}`); code != 200 {
		t.Fatalf("switch off: %d", code)
	}
	exec(`UPDATE message_templates SET archived = true WHERE id = $1`, welcome)
	if code, out = mc.call("PUT", fmt.Sprintf("/api/admin/automations/%d/enabled", a), `{"on":true}`); code != 409 || obj(out["fields"])["steps.1.templateId"] == nil {
		t.Fatalf("archived template: %d %v", code, out)
	}
	// Switched off: a new matching enquiry is left alone.
	submit("Late Lead", "late@example.com", "9841000077", "Australia")
	settle()
	server.automationTick(ctx)
	if n := id(`SELECT count(*) FROM automation_runs WHERE automation_id = $1`, a); n != 4 {
		t.Fatalf("ran while off: %d", n)
	}

	// Editing keeps the switch; deleting keeps the messages it sent.
	code, out = mc.call("PUT", fmt.Sprintf("/api/admin/automations/%d", b), fmt.Sprintf(`{"name":"Visa granted (edited)","trigger":"stage","conditions":{"stages":["visa_granted","ready_to_fly"]},"steps":[{"type":"message","templateId":%d}]}`, congrats))
	if code != 200 || out["enabled"] != true || out["name"] != "Visa granted (edited)" {
		t.Fatalf("edit B: %d %v", code, out)
	}
	if code, _ = mc.call("DELETE", fmt.Sprintf("/api/admin/automations/%d", b), ""); code != 200 {
		t.Fatalf("delete B: %d", code)
	}
	if code, _ = mc.call("DELETE", fmt.Sprintf("/api/admin/automations/%d", b), ""); code != 404 {
		t.Fatalf("delete again: %d", code)
	}
	if n := id(`SELECT count(*) FROM messages WHERE channel = 'email' AND automation_id IS NULL`); n != 1 {
		t.Fatalf("message kept after delete: %d", n)
	}
}
