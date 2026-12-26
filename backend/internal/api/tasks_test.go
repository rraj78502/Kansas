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
	"strings"
	"testing"
	"time"
)

func TestTasks(t *testing.T) {
	st := testDB(t)
	ctx := context.Background()
	hash, _ := HashPassword("correct horse battery")
	if _, err := st.CreateUser(ctx, "admin@kansas.test", "Asha Admin", hash, adminRoleID(t, st), false); err != nil {
		t.Fatal(err)
	}
	ids := map[string]int64{}
	for _, role := range []string{"Receptionist", "Counsellor", "Manager", "Teacher"} {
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
	mailer := &fakeMailer{}
	srv := httptest.NewServer(New(st, Config{UploadDir: t.TempDir(), Mailer: mailer, PublicURL: "https://kansas.test"}, slog.New(slog.NewTextHandler(io.Discard, nil))).Handler())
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
	pub, ac, rc, cc, mc, tc := login(""), login("admin@kansas.test"), login("receptionist@kansas.test"), login("counsellor@kansas.test"), login("manager@kansas.test"), login("teacher@kansas.test")
	_ = ac
	num := func(v any) int64 { f, _ := v.(float64); return int64(f) }
	items := func(out map[string]any) []map[string]any {
		var r []map[string]any
		for _, x := range out["items"].([]any) {
			r = append(r, x.(map[string]any))
		}
		return r
	}
	today := time.Now().In(nepal).Format("2006-01-02")

	if code, _ := pub.call("GET", "/api/admin/tasks", ""); code != 401 {
		t.Fatalf("tasks without sign-in: %d", code)
	}
	pub.call("POST", "/api/enquiries", `{"name":"Sita Rai","email":"sita@example.com","phone":"9841000000","country":"UK","course":"MSc","visaType":"Student Visa","source":"contact"}`)
	_, out := rc.call("GET", "/api/admin/enquiries", "")
	enq := num(items(out)[0]["id"])

	// Validation.
	for _, body := range []string{`{"title":""}`, `{"title":"x","repeat":"weekly"}`, `{"title":"x","dueOn":"` + today + `","dueTime":"25:00"}`, `{"title":"x","kind":"party"}`} {
		if code, _ := rc.call("POST", "/api/admin/tasks", body); code != 400 {
			t.Fatalf("invalid task %s: %d", body, code)
		}
	}

	// Reception books a call-back for the counsellor; the counsellor is emailed.
	before := mailer.count()
	code, out := rc.call("POST", "/api/admin/tasks", fmt.Sprintf(`{"title":"Call Sita about the offer","kind":"call","priority":"high","assigneeId":%d,"dueOn":"%s","dueTime":"14:30","enquiryId":%d}`,
		ids["Counsellor"], today, enq))
	if code != 201 || out["personName"] != "Sita Rai" || out["assigneeName"] != "Ram Counsellor" || out["dueTime"] != "14:30" {
		t.Fatalf("create: %d %v", code, out)
	}
	callID := num(out["id"])
	waitFor(t, "assignment email", func() bool { return mailer.count() == before+1 })
	mailer.mu.Lock()
	m := mailer.sent[before]
	mailer.mu.Unlock()
	if m.To[0] != "counsellor@kansas.test" || !strings.Contains(m.Body, "Ram Receptionist gave you a task") || !strings.Contains(m.Body, "Sita Rai") {
		t.Fatalf("assignment email: %v %s", m.To, m.Body)
	}
	// Own task: no email, assigned to self by default.
	before = mailer.count()
	code, out = cc.call("POST", "/api/admin/tasks", `{"title":"Prepare SOP checklist"}`)
	if code != 201 || num(out["assigneeId"]) != ids["Counsellor"] {
		t.Fatalf("own task: %d %v", code, out)
	}
	ownID := num(out["id"])
	time.Sleep(100 * time.Millisecond)
	if mailer.count() != before {
		t.Fatal("emailed about own task")
	}

	// The counsellor's list and counts.
	_, out = cc.call("GET", "/api/admin/tasks", "")
	if len(items(out)) != 2 || num(items(out)[0]["id"]) != callID {
		t.Fatalf("my tasks (dated first): %v", out)
	}
	_, out = cc.call("GET", "/api/admin/tasks/summary", "")
	if c := out["counts"].(map[string]any); num(c["today"]) != 1 || num(c["noDate"]) != 1 || out["team"] != nil {
		t.Fatalf("summary: %v", out)
	}
	// The teacher can't see a task about a student that isn't theirs.
	if code, _ := tc.call("GET", fmt.Sprintf("/api/admin/tasks/%d", callID), ""); code != 404 {
		t.Fatalf("teacher opens another's task: %d", code)
	}
	if _, out := tc.call("GET", "/api/admin/tasks?assignee=all", ""); len(items(out)) != 0 {
		t.Fatalf("teacher sees others' tasks: %v", out)
	}
	// On the enquiry, staff see all tasks about the person.
	_, out = rc.call("GET", fmt.Sprintf("/api/admin/tasks?enquiry=%d", enq), "")
	if len(items(out)) != 1 {
		t.Fatalf("enquiry tasks: %v", out)
	}

	// Comments, reassign, history.
	code, out = cc.call("POST", fmt.Sprintf("/api/admin/tasks/%d/comments", callID), `{"body":"Left a voicemail."}`)
	if code != 200 || len(out["task"].(map[string]any)["comments"].([]any)) != 1 {
		t.Fatalf("comment: %d %v", code, out)
	}
	cid := num(out["task"].(map[string]any)["comments"].([]any)[0].(map[string]any)["id"])
	if code, _ := rc.call("DELETE", fmt.Sprintf("/api/admin/tasks/%d/comments/%d", callID, cid), ""); code != 404 {
		t.Fatalf("delete another's comment: %d", code)
	}
	before = mailer.count()
	code, out = mc.call("PATCH", fmt.Sprintf("/api/admin/tasks/%d", callID), fmt.Sprintf(`{"assigneeId":%d,"dueOn":""}`, ids["Manager"]))
	if code != 200 || out["task"].(map[string]any)["dueTime"] != nil {
		t.Fatalf("reassign + clear date: %d %v", code, out)
	}
	time.Sleep(100 * time.Millisecond)
	if mailer.count() != before {
		t.Fatal("emailed the manager about a task they took themselves")
	}
	j, _ := json.Marshal(out["events"])
	if !strings.Contains(string(j), "Ram Manager") || !strings.Contains(string(j), "14:30") {
		t.Errorf("history lacks reassignment/due: %s", j)
	}
	if code, _ := mc.call("PATCH", fmt.Sprintf("/api/admin/tasks/%d", callID), `{"repeat":"daily"}`); code != 400 {
		t.Fatalf("repeat without date: %d", code)
	}
	if code, _ := mc.call("PATCH", fmt.Sprintf("/api/admin/tasks/%d", callID), fmt.Sprintf(`{"enquiryId":%d}`, enq)); code != 400 {
		t.Fatalf("change what it's about: %d", code)
	}

	// Repeating weekly task finished late: the next one lands on or after today, once.
	old := time.Now().In(nepal).AddDate(0, 0, -20).Format("2006-01-02")
	code, out = mc.call("POST", "/api/admin/tasks", `{"title":"Weekly pipeline review","repeat":"weekly","dueOn":"`+old+`"}`)
	if code != 201 {
		t.Fatalf("weekly: %d %v", code, out)
	}
	wk := num(out["id"])
	code, out = mc.call("POST", fmt.Sprintf("/api/admin/tasks/%d/status", wk), `{"status":"done"}`)
	next := num(out["nextTaskId"])
	if code != 200 || next == 0 || out["task"].(map[string]any)["doneBy"] != "Ram Manager" {
		t.Fatalf("done weekly: %d %v", code, out)
	}
	_, out = mc.call("GET", fmt.Sprintf("/api/admin/tasks/%d", next), "")
	nd := out["task"].(map[string]any)["dueOn"].(string)
	od, _ := time.Parse("2006-01-02", old)
	ndt, _ := time.Parse("2006-01-02", nd)
	if nd < today || int(ndt.Sub(od).Hours()/24)%7 != 0 {
		t.Fatalf("next due %s (from %s, today %s)", nd, old, today)
	}
	mc.call("POST", fmt.Sprintf("/api/admin/tasks/%d/status", wk), `{"status":"open"}`)
	_, out = mc.call("POST", fmt.Sprintf("/api/admin/tasks/%d/status", wk), `{"status":"done"}`)
	if num(out["nextTaskId"]) != next {
		t.Fatalf("second finish made another task: %v", out["nextTaskId"])
	}
	if code, _ := mc.call("PATCH", fmt.Sprintf("/api/admin/tasks/%d", wk), `{"title":"x"}`); code != 409 {
		t.Fatalf("edit done task: %d", code)
	}

	// Application tasks.
	_, list := ac.call("GET", "/api/admin/interests", "")
	iid := num(list["items"].([]any)[0].(map[string]any)["id"])
	_, out = cc.call("POST", fmt.Sprintf("/api/admin/interests/%d/convert", iid), "{}")
	app := num(out["application"].(map[string]any)["id"])
	code, out = cc.call("POST", "/api/admin/tasks", fmt.Sprintf(`{"title":"Chase CAS","kind":"document","applicationId":%d,"dueOn":"%s"}`, app, old))
	if code != 201 || out["personName"] != "Sita Rai" || out["overdue"] != true {
		t.Fatalf("application task: %d %v", code, out)
	}
	if _, out := cc.call("GET", fmt.Sprintf("/api/admin/tasks?application=%d", app), ""); len(items(out)) != 1 {
		t.Fatalf("application tasks: %v", out)
	}
	if _, out := rc.call("GET", fmt.Sprintf("/api/admin/tasks?enquiry=%d", enq), ""); len(items(out)) != 2 {
		t.Fatalf("person tasks incl. application: %v", out)
	}

	// Manager overview.
	_, out = mc.call("GET", "/api/admin/tasks/summary", "")
	if out["team"] == nil || len(out["team"].([]any)) < 2 {
		t.Fatalf("team: %v", out["team"])
	}
	if _, out := mc.call("GET", fmt.Sprintf("/api/admin/tasks?assignee=%d", ids["Counsellor"]), ""); len(items(out)) != 2 {
		t.Fatalf("counsellor's tasks for manager: %v", out)
	}
	cc.call("POST", fmt.Sprintf("/api/admin/tasks/%d/status", ownID), `{"status":"cancelled"}`)
	if _, out := cc.call("GET", "/api/admin/tasks?status=cancelled", ""); len(items(out)) != 1 {
		t.Fatalf("cancelled list: %v", out)
	}

	// Morning digest: one email per assignee with tasks due, once a day.
	s := New(st, Config{Mailer: mailer, PublicURL: "https://kansas.test"}, slog.New(slog.NewTextHandler(io.Discard, nil)))
	before = mailer.count()
	morning := time.Now().In(nepal)
	morning = time.Date(morning.Year(), morning.Month(), morning.Day(), 9, 0, 0, 0, nepal)
	s.taskDigest(ctx, morning)
	s.taskDigest(ctx, morning.Add(time.Hour))
	if got := mailer.count() - before; got != 1 { // counsellor (Chase CAS); the weekly review moved to tomorrow
		t.Fatalf("digests sent: %d", got)
	}
	mailer.mu.Lock()
	var found bool
	for _, m := range mailer.sent[before:] {
		if m.To[0] == "counsellor@kansas.test" && strings.Contains(m.Body, "Overdue:") && strings.Contains(m.Body, "Chase CAS (Sita Rai)") {
			found = true
		}
	}
	mailer.mu.Unlock()
	if !found {
		t.Fatal("counsellor digest content")
	}
}
