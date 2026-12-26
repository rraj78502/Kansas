package api

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"
)

func TestVisaStage(t *testing.T) {
	st := testDB(t)
	ctx := context.Background()
	hash, _ := HashPassword("correct horse battery")
	if _, err := st.CreateUser(ctx, "admin@kansas.test", "Asha Admin", hash, adminRoleID(t, st), false); err != nil {
		t.Fatal(err)
	}
	for _, role := range []string{"Receptionist", "Counsellor", "Manager"} {
		r, err := st.GetRoleByName(ctx, role)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := st.CreateUser(ctx, strings.ToLower(role)+"@kansas.test", "Ram "+role, hash, r.ID, false); err != nil {
			t.Fatal(err)
		}
	}
	mailer := &fakeMailer{}
	cfg := Config{UploadDir: t.TempDir(), DocsDir: t.TempDir(), Mailer: mailer, PublicURL: "https://kansas.test"}
	srv := httptest.NewServer(New(st, cfg, slog.New(slog.NewTextHandler(io.Discard, nil))).Handler())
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
	pub, ac, rc, cc, mc := login(""), login("admin@kansas.test"), login("receptionist@kansas.test"), login("counsellor@kansas.test"), login("manager@kansas.test")
	student := func(email, tok string) *client {
		acct, _ := st.CreateStudentPassword(ctx, email, "Student", "+9779841000000", "x")
		st.CreateStudentSession(ctx, hashToken(tok), acct.ID, time.Now().Add(time.Hour)) //nolint:errcheck
		u, _ := url.Parse(srv.URL + "/api")
		jar, _ := cookiejar.New(nil)
		jar.SetCookies(u, []*http.Cookie{{Name: studentCookie, Value: tok, Path: "/api"}})
		return &client{t: t, base: srv.URL, http: &http.Client{Jar: jar}}
	}

	pub.call("POST", "/api/enquiries", `{"name":"Sita Rai","email":"sita@example.com","phone":"9841000000","country":"UK","course":"IT","visaType":"Student Visa","source":"contact"}`)
	_, list := ac.call("GET", "/api/admin/interests", "")
	iid := int64(list["items"].([]any)[0].(map[string]any)["id"].(float64))
	_, out := cc.call("POST", fmt.Sprintf("/api/admin/interests/%d/convert", iid), "{}")
	appID := int64(out["application"].(map[string]any)["id"].(float64))
	appPath := fmt.Sprintf("/api/admin/applications/%d", appID)

	// No visa record before CAS; reaching CAS opens one.
	_, out = cc.call("GET", appPath+"/visa", "")
	if out["visa"] != nil {
		t.Fatalf("visa before CAS: %v", out["visa"])
	}
	if code, out := cc.call("PATCH", appPath, `{"stage":"cas_coe"}`); code != 200 {
		t.Fatalf("to CAS: %d %v", code, out)
	}
	_, out = cc.call("GET", appPath+"/visa", "")
	visa, _ := out["visa"].(map[string]any)
	if visa == nil || out["tools"] == nil {
		t.Fatalf("visa at CAS: %v", out)
	}
	visaID := int64(visa["id"].(float64))
	vPath := fmt.Sprintf("/api/admin/visas/%d", visaID)
	if code, _ := rc.call("GET", appPath+"/visa", ""); code != 403 {
		t.Fatalf("receptionist opens visa: %d", code)
	}

	// Appointment in two days.
	at := time.Now().In(nepal).AddDate(0, 0, 2).Truncate(time.Hour)
	if code, _ := cc.call("POST", vPath+"/appointments", `{"kind":"party","startsAt":"`+at.Format("2006-01-02T15:04")+`"}`); code != 400 {
		t.Fatalf("bad kind: %d", code)
	}
	code, out := cc.call("POST", vPath+"/appointments", `{"kind":"biometrics","startsAt":"`+at.Format("2006-01-02T15:04")+`","place":"VFS Kathmandu","bring":"Passport"}`)
	if code != 201 {
		t.Fatalf("add appointment: %d %v", code, out)
	}
	apptID := int64(out["id"].(float64))

	// The passport is approved; then the visa office asks for it again, plus a bank statement.
	_, types := ac.call("GET", "/api/admin/document-types", "")
	typeOf := map[string]int64{}
	for _, x := range types["items"].([]any) {
		m := x.(map[string]any)
		typeOf[m["key"].(string)] = int64(m["id"].(float64))
	}
	if code, out := cc.call("PUT", fmt.Sprintf("%s/documents/%d", appPath, typeOf["passport"]), `{"status":"approved"}`); code != 200 {
		t.Fatalf("approve passport: %d %v", code, out)
	}
	today := time.Now().In(nepal).Format("2006-01-02")
	due := time.Now().In(nepal).AddDate(0, 0, 4).Format("2006-01-02")
	if code, _ := cc.call("POST", vPath+"/requests", `{"receivedOn":"`+today+`","dueOn":"2020-01-01","summary":"More bank evidence"}`); code != 400 {
		t.Fatalf("deadline before received: %d", code)
	}
	code, out = cc.call("POST", vPath+"/requests", fmt.Sprintf(`{"receivedOn":%q,"dueOn":%q,"summary":"Clearer passport copy and 28-day statement",
		"studentText":"Please upload a clear colour scan of your passport and a new bank statement.","typeIds":[%d,%d]}`, today, due, typeOf["passport"], typeOf["bank_statement"]))
	if code != 201 {
		t.Fatalf("add request: %d %v", code, out)
	}
	_, out = cc.call("GET", appPath+"/documents", "")
	statusOf := map[string]string{}
	for _, x := range out["documents"].(map[string]any)["items"].([]any) {
		m := x.(map[string]any)
		statusOf[m["key"].(string)] = m["status"].(string)
	}
	if statusOf["passport"] != "rejected" || statusOf["bank_statement"] != "missing" {
		t.Fatalf("request documents: %v", statusOf)
	}

	// Funds checked.
	if code, out := cc.call("PUT", vPath, `{"funds":{"scheme":"uk","months":9,"fee":15000,"paid":5000},"fundsNote":"STAFF NOTE","fundsChecked":true,"reference":"GWF-SECRET"}`); code != 200 || out["fundsCheckedBy"] != "Ram Counsellor" {
		t.Fatalf("funds: %d %v", code, out)
	}

	// The student sees appointments, the request and a next step; not staff fields.
	stu := student("sita@example.com", "tok-sita")
	code, out = stu.call("GET", "/api/student/visa", "")
	raw, _ := json.Marshal(out)
	apps := out["applications"].([]any)
	if code != 200 || len(apps) != 1 {
		t.Fatalf("student visa: %d %v", code, out)
	}
	sv := apps[0].(map[string]any)
	if len(sv["appointments"].([]any)) != 1 || len(sv["requests"].([]any)) != 1 || sv["funds"].(map[string]any)["checked"] != true {
		t.Fatalf("student visa content: %v", sv)
	}
	if next := out["next"].(map[string]any); next["kind"] != "request" {
		t.Fatalf("next step: %v", next)
	}
	for _, secret := range []string{"STAFF NOTE", "GWF-SECRET", "Clearer passport copy"} {
		if strings.Contains(string(raw), secret) {
			t.Errorf("student sees %q", secret)
		}
	}
	_, out = stu.call("GET", "/api/student/documents", "")
	if rq := out["applications"].([]any)[0].(map[string]any)["requests"].([]any); len(rq) != 1 {
		t.Fatalf("documents page requests: %v", rq)
	}

	// Calendar file: the owner gets it, another student doesn't.
	resp, err := stu.http.Get(fmt.Sprintf("%s/api/student/visa/appointments/%d/ics", srv.URL, apptID))
	if err != nil {
		t.Fatal(err)
	}
	ics, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != 200 || !strings.HasPrefix(resp.Header.Get("Content-Type"), "text/calendar") || !strings.Contains(string(ics), "LOCATION:VFS Kathmandu") {
		t.Fatalf("ics: %d %s", resp.StatusCode, ics)
	}
	other := student("other@example.com", "tok-other")
	if code, _ := other.call("GET", fmt.Sprintf("/api/student/visa/appointments/%d/ics", apptID), ""); code != 404 {
		t.Fatalf("other student's ics: %d", code)
	}

	// The week: full for staff, today-only and no requests for the front desk.
	_, out = mc.call("GET", "/api/admin/visa/week", "")
	week := out["week"].(map[string]any)
	if len(week["appointments"].([]any)) != 1 || len(week["requests"].([]any)) != 1 {
		t.Fatalf("week: %v", week)
	}
	code, out = rc.call("GET", "/api/admin/visa/week", "")
	if code != 200 || out["full"] != false || len(out["week"].(map[string]any)["requests"].([]any)) != 0 {
		t.Fatalf("front desk week: %d %v", code, out)
	}

	// Reminders: one email each for the appointment (3-day) and the request (5-day), not repeated.
	s := New(st, cfg, slog.New(slog.NewTextHandler(io.Discard, nil)))
	before := mailer.count()
	s.visaReminders(ctx, time.Now())
	if got := mailer.count() - before; got < 2 {
		t.Fatalf("visa reminders sent: %d", got)
	}
	mailer.mu.Lock()
	var apptMail, reqMail bool
	for _, m := range mailer.sent[before:] {
		if m.To[0] == "sita@example.com" && strings.Contains(m.Body, "VFS Kathmandu") && strings.Contains(m.Body, "/account/visa") {
			apptMail = true
		}
		if m.To[0] == "sita@example.com" && strings.Contains(m.Body, "Bank statement") && strings.Contains(m.Body, "/account/documents") {
			reqMail = true
		}
	}
	n := len(mailer.sent)
	mailer.mu.Unlock()
	if !apptMail || !reqMail {
		t.Fatalf("reminder contents: appt %v request %v", apptMail, reqMail)
	}
	s.visaReminders(ctx, time.Now().Add(time.Minute))
	mailer.mu.Lock()
	for _, m := range mailer.sent[n:] {
		if m.To[0] == "sita@example.com" {
			t.Errorf("reminder sent twice: %s", m.Subject)
		}
	}
	mailer.mu.Unlock()

	// Lodged 30 days ago with a usual wait of 20 days: delayed.
	if code, out := cc.call("PATCH", appPath, `{"stage":"visa_lodged"}`); code != 200 {
		t.Fatalf("lodge: %d %v", code, out)
	}
	_, out = cc.call("GET", appPath+"/visa", "")
	if out["visa"].(map[string]any)["lodgedOn"] != today {
		t.Fatalf("lodged date set on lodging: %v", out["visa"].(map[string]any)["lodgedOn"])
	}
	cc.call("PUT", vPath, `{"lodgedOn":"`+time.Now().In(nepal).AddDate(0, 0, -30).Format("2006-01-02")+`"}`)
	if code, _ := cc.call("PUT", "/api/admin/visa-waits", `{"items":[{"country":"UK","usualDays":20}]}`); code != 403 {
		t.Fatalf("counsellor sets waits: %d", code)
	}
	if code, out := ac.call("PUT", "/api/admin/visa-waits", `{"items":[{"country":"UK","usualDays":20},{"country":"United Kingdom","usualDays":3}]}`); code != 400 {
		t.Fatalf("duplicate country: %d %v", code, out)
	}
	if code, out := ac.call("PUT", "/api/admin/visa-waits", `{"items":[{"country":"United Kingdom","usualDays":20}]}`); code != 200 {
		t.Fatalf("waits: %d %v", code, out)
	}
	_, out = cc.call("GET", "/api/admin/applications?board=1", "")
	flag, _ := out["visa"].(map[string]any)[fmt.Sprint(appID)].(map[string]any)
	if flag == nil || flag["delayed"] != true || flag["waitingDays"].(float64) != 30 || flag["requestDue"] != due {
		t.Fatalf("board flag: %v", out["visa"])
	}

	// Refused: needs a reason; stage moves; managers alerted; the student doesn't see the reason.
	if code, _ := cc.call("POST", vPath+"/decision", `{"decision":"refused","decidedOn":"`+today+`"}`); code != 400 {
		t.Fatalf("refusal without reason: %d", code)
	}
	before = mailer.count()
	code, out = cc.call("POST", vPath+"/decision", `{"decision":"refused","decidedOn":"`+today+`","refusalReason":"SECRET REASON: funds not held 28 days"}`)
	if code != 200 || out["stage"] != "visa_refused" {
		t.Fatalf("refuse: %d %v", code, out)
	}
	mailer.mu.Lock()
	var alerted bool
	for _, m := range mailer.sent[before:] {
		if strings.Contains(m.Subject, "Visa refused") && strings.Contains(strings.Join(m.To, ","), "manager@kansas.test") && !strings.Contains(m.Body, "SECRET") {
			alerted = true
		}
	}
	mailer.mu.Unlock()
	if !alerted {
		t.Fatal("no refusal alert to the manager")
	}
	_, out = stu.call("GET", "/api/student/visa", "")
	raw, _ = json.Marshal(out)
	if strings.Contains(string(raw), "SECRET") || !strings.Contains(string(raw), `"decision":"refused"`) {
		t.Fatalf("student refusal view: %s", raw)
	}
	_, out = mc.call("GET", "/api/admin/visa/week", "")
	if len(out["week"].(map[string]any)["refused"].([]any)) != 1 {
		t.Fatalf("refusal on the week view: %v", out["week"])
	}

	// A successful review: granted. Stage moves, pre-departure opens, the student sees the dates.
	code, out = cc.call("POST", vPath+"/decision", `{"decision":"granted","decidedOn":"`+today+`","validFrom":"2027-01-10","validTo":"2026-01-01"}`)
	if code != 400 {
		t.Fatalf("visa ends before it starts: %d %v", code, out)
	}
	code, out = cc.call("POST", vPath+"/decision", `{"decision":"granted","decidedOn":"`+today+`","validFrom":"2027-01-10","validTo":"2028-12-31","enterBy":"2027-02-01","conditions":"20 hours work a week in term time"}`)
	if code != 200 || out["stage"] != "visa_granted" || out["refusalReason"] != "" {
		t.Fatalf("grant: %d %v", code, out)
	}
	if code, _ := cc.call("GET", appPath+"/departure", ""); code != 200 {
		t.Fatalf("departure after grant: %d", code)
	}
	_, out = stu.call("GET", "/api/student/visa", "")
	sv = out["applications"].([]any)[0].(map[string]any)
	if sv["enterBy"] != "2027-02-01" || len(sv["requests"].([]any)) != 0 {
		t.Fatalf("student grant view: %v", sv)
	}
	_, out = cc.call("GET", appPath, "")
	j, _ := json.Marshal(out)
	for _, f := range []string{"appointment", "visa office request", "visa decision", "funds"} {
		if !strings.Contains(string(j), f) {
			t.Errorf("history lacks %q", f)
		}
	}
}
