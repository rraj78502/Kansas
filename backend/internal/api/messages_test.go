package api

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/rraj78502/Kansas/backend/internal/notify"
)

// switchMailer is a fakeMailer that can be "not set up".
type switchMailer struct {
	fakeMailer
	ready bool
}

func (m *switchMailer) Configured() bool { return m.ready }

type fakeSMS struct {
	mu    sync.Mutex
	ready bool
	fail  error
	sent  []string // "to|text"
}

func (f *fakeSMS) Configured() bool { return f.ready }
func (f *fakeSMS) Send(_ context.Context, to, text string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.fail != nil {
		return f.fail
	}
	f.sent = append(f.sent, to+"|"+text)
	return nil
}

func TestSMSSegments(t *testing.T) {
	for _, c := range []struct {
		text    string
		parts   int
		unicode bool
	}{
		{strings.Repeat("a", 160), 1, false},
		{strings.Repeat("a", 161), 2, false},
		{strings.Repeat("a", 306), 2, false},
		{strings.Repeat("a", 307), 3, false},
		{strings.Repeat("{", 80), 1, false},
		{strings.Repeat("{", 81), 2, false},
		{strings.Repeat("न", 70), 1, true},
		{strings.Repeat("न", 71), 2, true},
		{"It’s here", 1, true}, // curly apostrophe isn't GSM
	} {
		if n, u, _ := smsSegments(c.text); n != c.parts || u != c.unicode {
			t.Errorf("%q…: got %d parts unicode=%v, want %d %v", c.text[:min(len(c.text), 6)], n, u, c.parts, c.unicode)
		}
	}
	for in, want := range map[string]string{"9841000000": "9841000000", "+977 984-100-0000": "9841000000", "01-4000000": "", "+44 7700 900000": ""} {
		if got := nepalMobile(in); got != want {
			t.Errorf("nepalMobile(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestMessages(t *testing.T) {
	st := testDB(t)
	ctx := context.Background()
	hash, _ := HashPassword("correct horse battery")
	if _, err := st.CreateUser(ctx, "admin@kansas.test", "Asha Admin", hash, adminRoleID(t, st), false); err != nil {
		t.Fatal(err)
	}
	ids := map[string]int64{}
	for _, role := range []string{"Counsellor", "Manager", "Teacher"} {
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
	mailer := &switchMailer{}
	sms := &fakeSMS{}
	server := New(st, Config{UploadDir: t.TempDir(), Mailer: mailer, SMS: sms, PublicURL: "https://kansas.test"}, slog.New(slog.NewTextHandler(io.Discard, nil)))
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
	pub, cc, mc, tc := login(""), login("counsellor@kansas.test"), login("manager@kansas.test"), login("teacher@kansas.test")
	num := func(v any) int64 { f, _ := v.(float64); return int64(f) }
	expect := func(code, want int, what string, out map[string]any) {
		t.Helper()
		if code != want {
			t.Fatalf("%s: got %d want %d (%v)", what, code, want, out)
		}
	}

	pub.call("POST", "/api/enquiries", `{"name":"Sita Rai","email":"sita@example.com","phone":"+977 9841000000","country":"UK","course":"MSc","visaType":"Student Visa","source":"contact"}`)
	pub.call("POST", "/api/enquiries", `{"name":"John Smith","email":"john@example.com","phone":"+44 7700 900000","country":"UK","visaType":"Student Visa","source":"contact"}`)
	_, out := cc.call("GET", "/api/admin/enquiries", "")
	var sita, john int64
	for _, x := range out["items"].([]any) {
		e := x.(map[string]any)
		if e["name"] == "Sita Rai" {
			sita = num(e["id"])
		} else {
			john = num(e["id"])
		}
	}

	// Templates: three starters; only Managers edit them.
	code, out := cc.call("GET", "/api/admin/message-templates", "")
	expect(code, 200, "list templates", out)
	if n := len(out["templates"].([]any)); n != 3 || out["email"] != false || out["sms"] != false {
		t.Fatalf("templates: %d %v %v", n, out["email"], out["sms"])
	}
	if code, _ := tc.call("GET", "/api/admin/message-templates", ""); code != 403 {
		t.Fatalf("teacher templates: %d", code)
	}
	if code, _ := cc.call("POST", "/api/admin/message-templates", `{"name":"x","channel":"sms","body":"hi"}`); code != 403 {
		t.Fatalf("counsellor makes template: %d", code)
	}
	code, out = mc.call("POST", "/api/admin/message-templates", `{"name":"Docs ready","channel":"sms","body":"Hi {{first_nme}}"}`)
	expect(code, 400, "bad placeholder", out)
	if !strings.Contains(fmt.Sprint(out["fields"]), "first_nme") {
		t.Fatalf("placeholder error: %v", out)
	}
	code, out = mc.call("POST", "/api/admin/message-templates", `{"name":"Docs ready","channel":"sms","body":"Hi {{first_name}}, your documents are ready to collect from {{office}}."}`)
	expect(code, 201, "create template", out)
	smsTmpl := num(out["id"])
	code, out = mc.call("POST", "/api/admin/message-templates", `{"name":"docs READY","channel":"sms","body":"x"}`)
	expect(code, 400, "duplicate name", out)
	code, out = mc.call("POST", "/api/admin/message-templates", `{"name":"No subject","channel":"email","body":"x"}`)
	expect(code, 400, "email without subject", out)
	code, out = mc.call("PUT", fmt.Sprintf("/api/admin/message-templates/%d", smsTmpl), `{"name":"Docs ready","channel":"sms","body":"Hi {{first_name}}, your documents are ready.","archived":true}`)
	expect(code, 200, "archive template", out)
	_, out = cc.call("GET", "/api/admin/message-templates?archived=1", "")
	if len(out["templates"].([]any)) != 1 {
		t.Fatalf("archived list: %v", out)
	}

	// Preview fills in placeholders.
	code, out = cc.call("POST", "/api/admin/messages/preview", fmt.Sprintf(`{"enquiryId":%d,"channel":"email","subject":"Hello {{first_name}}","body":"Dear {{first_name}}, about {{course}} in {{country}}. {{staff_name}}"}`, sita))
	expect(code, 200, "preview", out)
	pm := out["message"].(map[string]any)
	if pm["subject"] != "Hello Sita" || pm["body"] != "Dear Sita, about MSc in UK. Ram Counsellor" || pm["to"] != "sita@example.com" || pm["ready"] != false {
		t.Fatalf("preview: %v", pm)
	}
	_, out = cc.call("POST", "/api/admin/messages/preview", fmt.Sprintf(`{"enquiryId":%d,"channel":"sms","body":"नमस्ते {{first_name}}"}`, sita))
	if pm = out["message"].(map[string]any); pm["unicode"] != true || pm["to"] != "9841000000" {
		t.Fatalf("sms preview: %v", pm)
	}

	send := func(c *client, enq int64, body string) (int, map[string]any) {
		return c.call("POST", fmt.Sprintf("/api/admin/enquiries/%d/messages", enq), body)
	}
	// Not set up yet: queued. Cancel once; a second cancel is a conflict.
	code, out = send(cc, sita, `{"channel":"email","subject":"Hi {{first_name}}","body":"First"}`)
	expect(code, 201, "queue email", out)
	if out["status"] != "queued" || out["subject"] != "Hi Sita" {
		t.Fatalf("queued: %v", out)
	}
	first := num(out["id"])
	code, out = cc.call("POST", fmt.Sprintf("/api/admin/messages/%d/cancel", first), "{}")
	expect(code, 200, "cancel", out)
	if code, _ := cc.call("POST", fmt.Sprintf("/api/admin/messages/%d/cancel", first), "{}"); code != 409 {
		t.Fatalf("cancel twice: %d", code)
	}
	if code, _ := cc.call("POST", fmt.Sprintf("/api/admin/messages/%d/explode", first), "{}"); code != 404 {
		t.Fatalf("bad action: %d", code)
	}
	code, out = send(cc, sita, `{"channel":"email","subject":"Your visit","body":"See you soon, {{first_name}}."}`)
	expect(code, 201, "queue second", out)
	queued := num(out["id"])
	code, out = send(cc, sita, `{"channel":"sms","body":"Old news"}`)
	expect(code, 201, "queue sms", out)
	old := num(out["id"])
	if _, err := st.Pool().Exec(ctx, `UPDATE messages SET created_at = now() - interval '8 days' WHERE id = $1`, old); err != nil {
		t.Fatal(err)
	}

	// Email and SMS get set up: the queue is sent (the 8-day-old SMS expires).
	mailer.ready, sms.ready = true, true
	server.flushQueuedMessages(ctx)
	var got []notify.Message
	mailer.mu.Lock()
	for _, m := range mailer.sent {
		if m.Subject == "Your visit" {
			got = append(got, m)
		}
	}
	mailer.mu.Unlock()
	if len(got) != 1 || got[0].To[0] != "sita@example.com" || got[0].ReplyTo != "counsellor@kansas.test" || got[0].Body != "See you soon, Sita." {
		t.Fatalf("flushed email: %+v", got)
	}
	_, out = cc.call("GET", fmt.Sprintf("/api/admin/messages?enquiry=%d", sita), "")
	status := map[int64]string{}
	for _, x := range out["items"].([]any) {
		m := x.(map[string]any)
		status[num(m["id"])] = m["status"].(string)
	}
	if status[first] != "cancelled" || status[queued] != "sent" || status[old] != "expired" || len(sms.sent) != 0 {
		t.Fatalf("after flush: %v, sms %v", status, sms.sent)
	}

	// Sent straight away now; SMS goes to the 10-digit number.
	code, out = send(cc, sita, fmt.Sprintf(`{"channel":"sms","templateId":%d,"body":"Hi {{first_name}}, call {{office_phone}}."}`, smsTmpl))
	expect(code, 201, "send sms", out)
	if out["status"] != "sent" || num(out["segments"]) != 1 || out["templateName"] != "Docs ready" || len(sms.sent) != 1 || !strings.HasPrefix(sms.sent[0], "9841000000|Hi Sita, call ") {
		t.Fatalf("sms: %v %v", out, sms.sent)
	}
	// A provider failure is recorded, and can be retried.
	sms.fail = errors.New("sms provider: Invalid token (HTTP 403)")
	_, out = send(cc, sita, `{"channel":"sms","body":"Second"}`)
	if out["status"] != "failed" || !strings.Contains(out["error"].(string), "Invalid token") {
		t.Fatalf("failed sms: %v", out)
	}
	failed := num(out["id"])
	sms.fail = nil
	code, out = cc.call("POST", fmt.Sprintf("/api/admin/messages/%d/retry", failed), "{}")
	expect(code, 200, "retry", out)
	if out["status"] != "sent" || out["error"] != "" || len(sms.sent) != 2 {
		t.Fatalf("retry: %v", out)
	}

	// Checks.
	for _, c := range []struct {
		enq         int64
		body, field string
	}{
		{john, `{"channel":"sms","body":"Hi"}`, "to"},
		{sita, `{"channel":"sms","body":"` + strings.Repeat("a", 153*6+1) + `"}`, "body"},
		{sita, `{"channel":"email","subject":"","body":"x"}`, "subject"},
		{sita, `{"channel":"email","subject":"x","body":"{{password}}"}`, "body"},
		{sita, fmt.Sprintf(`{"channel":"email","templateId":%d,"subject":"x","body":"y"}`, smsTmpl), "templateId"},
		{sita, `{"channel":"fax","body":"y"}`, "channel"},
	} {
		code, out := send(cc, c.enq, c.body)
		if code != 400 || !strings.Contains(fmt.Sprint(out["fields"]), c.field+":") {
			t.Errorf("want 400 on %s for %.60s: %d %v", c.field, c.body, code, out)
		}
	}
	if code, _ := send(tc, sita, `{"channel":"email","subject":"x","body":"y"}`); code != 403 {
		t.Fatalf("teacher sends: %d", code)
	}
	if code, _ := send(cc, 999999, `{"channel":"email","subject":"x","body":"y"}`); code != 404 {
		t.Fatalf("missing enquiry: %d", code)
	}

	// History follows the person, not just the enquiry.
	pub.call("POST", "/api/enquiries", `{"name":"Sita Rai","email":"SITA@example.com","phone":"9841000000","country":"Australia","visaType":"Student Visa","source":"contact"}`)
	_, out = cc.call("GET", "/api/admin/enquiries?q=Australia", "")
	var sita2 int64
	for _, x := range out["items"].([]any) {
		if e := x.(map[string]any); e["country"] == "Australia" {
			sita2 = num(e["id"])
		}
	}
	_, out = cc.call("GET", fmt.Sprintf("/api/admin/messages?enquiry=%d", sita2), "")
	if num(out["total"]) != 5 {
		t.Fatalf("person history: %v", out["total"])
	}
	_, out = mc.call("GET", "/api/admin/messages?status=sent&channel=sms", "")
	if num(out["total"]) != 2 || out["sms"] != true {
		t.Fatalf("filtered log: %v", out["total"])
	}

	// Hourly cap.
	if _, err := st.Pool().Exec(ctx, `INSERT INTO messages (enquiry_id, channel, to_addr, body, status, sent_by) SELECT $1, 'sms', '9841000000', 'x', 'sent', $2 FROM generate_series(1, 100)`, sita, ids["Manager"]); err != nil {
		t.Fatal(err)
	}
	if code, _ := send(mc, sita, `{"channel":"sms","body":"one more"}`); code != 429 {
		t.Fatalf("hourly cap: %d", code)
	}
}
