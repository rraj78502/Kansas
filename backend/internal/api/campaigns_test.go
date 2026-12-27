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

	"github.com/rraj78502/Kansas/backend/internal/notify"
)

func TestMaskAddress(t *testing.T) {
	for in, want := range map[string]string{"sita@example.com": "si***@example.com", "a@x.np": "a***@x.np", "9841001234": "98****1234"} {
		if got := maskAddress(in); got != want {
			t.Errorf("maskAddress(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestCampaigns(t *testing.T) {
	st := testDB(t)
	ctx := context.Background()
	hash, _ := HashPassword("correct horse battery")
	if _, err := st.CreateUser(ctx, "admin@kansas.test", "Asha Admin", hash, adminRoleID(t, st), false); err != nil {
		t.Fatal(err)
	}
	for _, role := range []string{"Counsellor", "Manager"} {
		r, err := st.GetRoleByName(ctx, role)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := st.CreateUser(ctx, strings.ToLower(role)+"@kansas.test", "Ram "+role, hash, r.ID, false); err != nil {
			t.Fatal(err)
		}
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
	pub, cc, mc := login(""), login("counsellor@kansas.test"), login("manager@kansas.test")
	num := func(v any) int64 { f, _ := v.(float64); return int64(f) }
	expect := func(code, want int, what string, out map[string]any) {
		t.Helper()
		if code != want {
			t.Fatalf("%s: got %d want %d (%v)", what, code, want, out)
		}
	}
	mails := func(subject string) []notify.Message {
		mailer.mu.Lock()
		defer mailer.mu.Unlock()
		var out []notify.Message
		for _, m := range mailer.sent {
			if strings.Contains(m.Subject, subject) {
				out = append(out, m)
			}
		}
		return out
	}

	for _, e := range []string{
		`{"name":"Sita Rai","email":"sita@example.com","phone":"9841000000","country":"UK","visaType":"Student Visa","source":"contact"}`,
		`{"name":"Sita Rai","email":"SITA@example.com","phone":"9841000000","country":"Australia","visaType":"Student Visa","source":"contact"}`,
		`{"name":"Ram Shah","email":"ram@example.com","phone":"+44 7700 900000","country":"Canada","visaType":"Student Visa","source":"visa"}`,
		`{"name":"Gita KC","email":"gita@example.com","phone":"9800000003","country":"Japan","visaType":"Student Visa","source":"contact"}`,
	} {
		if code, out := pub.call("POST", "/api/enquiries", e); code != 201 && code != 200 {
			t.Fatalf("enquiry: %d %v", code, out)
		}
	}
	pub.call("POST", "/api/newsletter", `{"email":"news@example.com"}`)
	pub.call("POST", "/api/newsletter", `{"email":"sita@example.com"}`)
	if _, err := st.Pool().Exec(ctx, `UPDATE enquiries SET status = 'contacted' WHERE name IN ('Ram Shah', 'Gita KC')`); err != nil {
		t.Fatal(err)
	}

	if code, _ := cc.call("GET", "/api/admin/campaigns", ""); code != 403 {
		t.Fatalf("counsellor campaigns: %d", code)
	}
	code, out := mc.call("GET", "/api/admin/campaigns/options", "")
	expect(code, 200, "options", out)

	aud := func(channel, audience string) map[string]any {
		t.Helper()
		code, out := mc.call("POST", "/api/admin/campaigns/audience", `{"name":"","channel":"`+channel+`","audience":`+audience+`,"subject":"News for {{first_name}}","body":"Hi {{first_name}}, {{staff_name}} here."}`)
		expect(code, 200, "audience "+audience, out)
		return out
	}
	count := func(out map[string]any) int64 { return num(out["stats"].(map[string]any)["count"]) }
	if n := count(aud("email", `{"kind":"enquiries"}`)); n != 3 {
		t.Fatalf("everyone, one per person: %d", n)
	}
	if n := count(aud("email", `{"kind":"enquiries","statuses":["contacted"]}`)); n != 2 {
		t.Fatalf("contacted: %d", n)
	}
	if n := count(aud("email", `{"kind":"enquiries","country":"australia"}`)); n != 1 {
		t.Fatalf("Australia: %d", n)
	}
	if n := count(aud("email", `{"kind":"enquiries","sources":["visa"]}`)); n != 1 {
		t.Fatalf("visa source: %d", n)
	}
	o := aud("sms", `{"kind":"enquiries"}`)
	if s := o["stats"].(map[string]any); num(s["count"]) != 2 || num(s["noAddress"]) != 1 {
		t.Fatalf("sms audience: %v", s)
	}
	if n := count(aud("email", `{"kind":"subscribers"}`)); n != 2 {
		t.Fatalf("subscribers: %d", n)
	}

	// Do-not-contact: counsellors may add; duplicates refused; only managers remove.
	code, out = cc.call("POST", "/api/admin/opt-outs", `{"address":" GITA@example.com ","note":"Asked on the phone"}`)
	expect(code, 201, "add opt-out", out)
	if code, _ := cc.call("POST", "/api/admin/opt-outs", `{"address":"gita@example.com"}`); code != 400 {
		t.Fatalf("duplicate opt-out: %d", code)
	}
	if code, _ := cc.call("POST", "/api/admin/opt-outs", `{"address":"01-4000000"}`); code != 400 {
		t.Fatalf("landline opt-out: %d", code)
	}
	o = aud("email", `{"kind":"enquiries"}`)
	if s := o["stats"].(map[string]any); num(s["count"]) != 2 || num(s["optedOut"]) != 1 {
		t.Fatalf("after opt-out: %v", s)
	}
	pv := o["preview"].(map[string]any)
	if !strings.HasPrefix(pv["body"].(string), "Hi ") || !strings.Contains(pv["body"].(string), "Ram Manager here.") || !strings.Contains(pv["body"].(string), "To stop these emails") {
		t.Fatalf("preview: %v", pv)
	}

	// Validation.
	for _, body := range []string{
		`{"name":"x","channel":"email","audience":{"kind":"enquiries"}}`,
		`{"name":"News","channel":"sms","audience":{"kind":"subscribers"}}`,
		`{"name":"News","channel":"email","audience":{"kind":"enquiries","statuses":["happy"]}}`,
		`{"name":"News","channel":"email","audience":{"kind":"enquiries","from":"2026-12-31","to":"2026-01-01"}}`,
		`{"name":"News","channel":"email","audience":{"kind":"everyone"}}`,
		`{"name":"News","channel":"email","audience":{"kind":"enquiries"},"body":"{{password}}"}`,
	} {
		if code, out := mc.call("POST", "/api/admin/campaigns", body); code != 400 {
			t.Errorf("want 400 for %s: %d %v", body, code, out)
		}
	}

	// An email campaign: draft, test, confirm, send in the background.
	code, out = mc.call("POST", "/api/admin/campaigns", `{"name":"January intake","channel":"email","audience":{"kind":"enquiries"},"subject":"","body":""}`)
	expect(code, 201, "create draft", out)
	cid := num(out["id"])
	path := fmt.Sprintf("/api/admin/campaigns/%d", cid)
	if code, _ := mc.call("POST", path+"/send", `{"count":2}`); code != 400 {
		t.Fatalf("send empty: %d", code)
	}
	code, out = mc.call("PUT", path, `{"name":"January intake","channel":"email","audience":{"kind":"enquiries"},"subject":"News for {{first_name}}","body":"Hi {{first_name}}, {{staff_name}} here."}`)
	expect(code, 200, "update draft", out)
	if code, _ := mc.call("POST", path+"/test", `{}`); code != 503 {
		t.Fatalf("test without email: %d", code)
	}
	code, out = mc.call("POST", path+"/send", `{"count":3}`)
	expect(code, 409, "stale count", out)
	if num(out["count"]) != 2 {
		t.Fatalf("stale count: %v", out)
	}
	code, out = mc.call("POST", path+"/send", `{"count":2}`)
	expect(code, 200, "send", out)
	if c := out["campaign"].(map[string]any); c["status"] != "sending" || out["ready"] != false {
		t.Fatalf("started: %v", out)
	}
	if code, _ := mc.call("POST", path+"/send", `{"count":2}`); code != 409 {
		t.Fatalf("send twice: %d", code)
	}
	if code, _ := mc.call("PUT", path, `{"name":"Changed","channel":"email","audience":{"kind":"enquiries"}}`); code != 409 {
		t.Fatalf("edit after send: %d", code)
	}
	if code, _ := mc.call("DELETE", path, ""); code != 409 {
		t.Fatalf("delete after send: %d", code)
	}
	server.campaignTick(ctx) // email not set up: nothing goes
	if n := len(mails("News for")); n != 0 {
		t.Fatalf("sent while not set up: %d", n)
	}
	mailer.ready, sms.ready = true, true
	server.campaignTick(ctx)
	got := mails("News for")
	if len(got) != 2 {
		t.Fatalf("campaign emails: %d", len(got))
	}
	var sitaMail notify.Message
	for _, m := range got {
		if m.To[0] == "sita@example.com" {
			sitaMail = m
		}
	}
	if sitaMail.Subject != "News for Sita" || !strings.HasPrefix(sitaMail.Body, "Hi Sita, Ram Manager here.") || sitaMail.ReplyTo != "manager@kansas.test" ||
		!strings.HasPrefix(sitaMail.ListUnsubscribe, "https://kansas.test/unsubscribe/") || !strings.Contains(sitaMail.Body, sitaMail.ListUnsubscribe) {
		t.Fatalf("Sita's email: %+v", sitaMail)
	}
	_, out = mc.call("GET", path, "")
	if c := out["campaign"].(map[string]any); c["status"] != "done" || num(c["counts"].(map[string]any)["sent"]) != 2 {
		t.Fatalf("done: %v", c)
	}

	// Unsubscribe from the link.
	token := strings.TrimPrefix(sitaMail.ListUnsubscribe, "https://kansas.test/unsubscribe/")
	code, out = pub.call("GET", "/api/unsubscribe/"+token, "")
	expect(code, 200, "unsubscribe info", out)
	if out["address"] != "si***@example.com" || out["done"] != false {
		t.Fatalf("unsubscribe info: %v", out)
	}
	code, out = pub.call("POST", "/api/unsubscribe/"+token, "{}")
	expect(code, 200, "unsubscribe", out)
	if _, out = pub.call("GET", "/api/unsubscribe/"+token, ""); out["done"] != true {
		t.Fatalf("after unsubscribe: %v", out)
	}
	if code, _ := pub.call("GET", "/api/unsubscribe/"+strings.Repeat("x", 32), ""); code != 404 {
		t.Fatalf("unknown token: %d", code)
	}
	if code, _ := pub.call("GET", "/api/unsubscribe/bad!", ""); code != 404 {
		t.Fatalf("malformed token: %d", code)
	}
	_, out = mc.call("GET", path+"/recipients?status=unsubscribed", "")
	if num(out["total"]) != 1 {
		t.Fatalf("unsubscribed recipients: %v", out)
	}
	_, out = mc.call("GET", "/api/admin/opt-outs", "")
	if num(out["total"]) != 2 {
		t.Fatalf("opt-outs: %v", out["total"])
	}
	// Sita's newsletter sign-up went too, and future email campaigns skip her.
	if n := count(aud("email", `{"kind":"subscribers"}`)); n != 1 {
		t.Fatalf("subscribers after unsubscribe: %d", n)
	}

	// SMS: pause stops sending; cancel stops it for good.
	code, out = mc.call("POST", "/api/admin/campaigns", `{"name":"Fair","channel":"sms","audience":{"kind":"enquiries"},"body":"Namaste {{first_name}}, education fair on Saturday at {{office_short}}."}`)
	expect(code, 201, "sms draft", out)
	sp := fmt.Sprintf("/api/admin/campaigns/%d", num(out["id"]))
	if code, _ := mc.call("POST", sp+"/test", `{}`); code != 400 {
		t.Fatalf("sms test: %d", code)
	}
	code, out = mc.call("POST", sp+"/send", `{"count":2}`)
	expect(code, 200, "send sms", out)
	code, out = mc.call("POST", sp+"/pause", `{}`)
	expect(code, 200, "pause", out)
	server.campaignTick(ctx)
	if len(sms.sent) != 0 {
		t.Fatalf("sent while paused: %v", sms.sent)
	}
	if code, _ := mc.call("POST", sp+"/pause", `{}`); code != 409 {
		t.Fatalf("pause twice: %d", code)
	}
	mc.call("POST", sp+"/resume", `{}`)
	code, out = mc.call("POST", sp+"/cancel", `{}`)
	expect(code, 200, "cancel", out)
	server.campaignTick(ctx)
	if c := out["campaign"].(map[string]any); c["status"] != "cancelled" || num(c["counts"].(map[string]any)["cancelled"]) != 2 || len(sms.sent) != 0 {
		t.Fatalf("cancelled: %v %v", c, sms.sent)
	}

	// A second SMS campaign goes out; a number opted out after the start is skipped.
	code, out = mc.call("POST", "/api/admin/campaigns", `{"name":"Fair 2","channel":"sms","audience":{"kind":"enquiries"},"body":"Hi {{first_name}}"}`)
	expect(code, 201, "sms draft 2", out)
	sp = fmt.Sprintf("/api/admin/campaigns/%d", num(out["id"]))
	expect2, _ := mc.call("POST", sp+"/send", `{"count":2}`)
	expect(expect2, 200, "send sms 2", nil)
	mc.call("POST", "/api/admin/opt-outs", `{"address":"+977 980-000-0003"}`)
	server.campaignTick(ctx)
	_, out = mc.call("GET", sp, "")
	c := out["campaign"].(map[string]any)["counts"].(map[string]any)
	if len(sms.sent) != 1 || sms.sent[0] != "9841000000|Hi Sita" || num(c["skipped"]) != 1 {
		t.Fatalf("sms 2: %v %v", sms.sent, c)
	}

	// Sends cut off by a restart are not retried.
	if _, err := st.Pool().Exec(ctx, `UPDATE campaign_recipients SET status = 'sending' WHERE id = (SELECT min(id) FROM campaign_recipients)`); err != nil {
		t.Fatal(err)
	}
	if n, err := st.FailInterruptedRecipients(ctx); err != nil || n != 1 {
		t.Fatalf("interrupted: %d %v", n, err)
	}
	// Removing from the do-not-contact list is for Managers.
	_, out = mc.call("GET", "/api/admin/opt-outs?q=980", "")
	oid := num(out["items"].([]any)[0].(map[string]any)["id"])
	if code, _ := cc.call("DELETE", fmt.Sprintf("/api/admin/opt-outs/%d", oid), ""); code != 403 {
		t.Fatalf("counsellor removes opt-out: %d", code)
	}
	if code, _ := mc.call("DELETE", fmt.Sprintf("/api/admin/opt-outs/%d", oid), ""); code != 204 {
		t.Fatalf("manager removes opt-out: %d", code)
	}
	// A draft can be deleted.
	_, out = mc.call("POST", "/api/admin/campaigns", `{"name":"Scrap","channel":"email","audience":{"kind":"subscribers"}}`)
	if code, _ := mc.call("DELETE", fmt.Sprintf("/api/admin/campaigns/%d", num(out["id"])), ""); code != 204 {
		t.Fatalf("delete draft: %d", code)
	}
	// Test email to yourself.
	code, out = mc.call("POST", path+"/test", `{}`)
	if code != 409 && code != 200 {
		t.Fatalf("test on sent campaign: %d %v", code, out)
	}
	if got := mails("[Test]"); code == 200 && (len(got) != 1 || got[0].To[0] != "manager@kansas.test") {
		t.Fatalf("test mail: %+v", got)
	}
}
