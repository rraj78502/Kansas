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

func TestPartnersInvoicing(t *testing.T) {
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
	pub, ac, rc, cc, mc := login(""), login("admin@kansas.test"), login("receptionist@kansas.test"), login("counsellor@kansas.test"), login("manager@kansas.test")
	num := func(v any) float64 { f, _ := v.(float64); return f }

	// Partners: managers create, counsellors only look (without rates).
	body := `{"name":"University of Leeds","kind":"university","country":"United Kingdom","website":"https://www.leeds.ac.uk","billingAddress":"Woodhouse, Leeds LS2 9JT",
		"active":true,"contacts":[{"name":"Jo Finance","role":"Agent payments","email":"agents@leeds.test","isBilling":true}]}`
	if code, _ := cc.call("POST", "/api/admin/partners", body); code != 403 {
		t.Fatalf("counsellor creates partner: %d", code)
	}
	code, out := mc.call("POST", "/api/admin/partners", body)
	if code != 201 {
		t.Fatalf("create partner: %d %v", code, out)
	}
	pid := int64(num(out["id"]))
	if code, _ := mc.call("POST", "/api/admin/partners", body); code != 400 {
		t.Fatalf("duplicate partner name: %d", code)
	}
	if code, _ := mc.call("POST", fmt.Sprintf("/api/admin/partners/%d/commissions", pid), `{"label":"PG","basis":"gross","kind":"percent","rate":150,"triggerStage":"enrolled"}`); code != 400 {
		t.Fatalf("150%% commission: %d", code)
	}
	code, out = mc.call("POST", fmt.Sprintf("/api/admin/partners/%d/commissions", pid), `{"label":"Postgraduate, first year","basis":"gross","kind":"percent","rate":15,"triggerStage":"enrolled","active":true}`)
	if code != 200 {
		t.Fatalf("add commission: %d %v", code, out)
	}
	_, out = cc.call("GET", fmt.Sprintf("/api/admin/partners/%d", pid), "")
	if p := out["partner"].(map[string]any); p["commissions"] != nil || out["invoices"] != nil {
		t.Fatalf("counsellor sees commissions: %v", out)
	}

	// An application linked to the partner, with its tuition fee.
	pub.call("POST", "/api/enquiries", `{"name":"Sita Rai","email":"sita@example.com","phone":"9841000000","country":"UK","course":"MSc Data Science","visaType":"Student Visa","source":"contact"}`)
	_, list := ac.call("GET", "/api/admin/interests", "")
	iid := int64(list["items"].([]any)[0].(map[string]any)["id"].(float64))
	_, out = cc.call("POST", fmt.Sprintf("/api/admin/interests/%d/convert", iid), "{}")
	appID := int64(out["application"].(map[string]any)["id"].(float64))
	appPath := fmt.Sprintf("/api/admin/applications/%d", appID)
	if code, out := cc.call("PUT", appPath+"/money", fmt.Sprintf(`{"partnerId":%d,"tuitionFee":16500,"tuitionCurrency":"gbp"}`, pid)); code != 200 {
		t.Fatalf("link partner: %d %v", code, out)
	}
	_, out = cc.call("GET", appPath+"/money", "")
	if m := out["money"].(map[string]any); m["partnerName"] != "University of Leeds" || m["tuitionCurrency"] != "GBP" || m["commissions"] != nil {
		t.Fatalf("counsellor money view: %v", out)
	}

	// Nothing to invoice before enrolment.
	_, out = mc.call("GET", "/api/admin/invoices/stats", "")
	if len(out["due"].([]any)) != 0 {
		t.Fatalf("due before enrolment: %v", out["due"])
	}
	// A planned student payment at Offer, and the application moves on to Enrolled.
	if code, out := mc.call("POST", appPath+"/schedules", `{"description":"Service fee, second half","amount":25000,"currency":"NPR","dueStage":"offer"}`); code != 201 {
		t.Fatalf("add schedule: %d %v", code, out)
	}
	if code, out := cc.call("PATCH", appPath, `{"stage":"enrolled"}`); code != 200 {
		t.Fatalf("enrol: %d %v", code, out)
	}
	_, out = mc.call("GET", "/api/admin/invoices/stats", "")
	due := out["due"].([]any)
	var comm, sched map[string]any
	for _, d := range due {
		m := d.(map[string]any)
		switch m["kind"] {
		case "commission":
			comm = m
		case "schedule":
			sched = m
		}
	}
	if comm == nil || num(comm["amount"]) != 2475 || comm["currency"] != "GBP" || sched == nil {
		t.Fatalf("due: %v", due)
	}

	// Commission draft → issue → payments.
	code, out = mc.call("POST", "/api/admin/invoices/from-due", fmt.Sprintf(`{"applicationId":%d,"commissionId":%d}`, appID, int64(num(comm["commissionId"]))))
	if code != 201 {
		t.Fatalf("draft from due: %d %v", code, out)
	}
	inv := fmt.Sprintf("/api/admin/invoices/%d", int64(num(out["id"])))
	_, out = mc.call("GET", inv, "")
	d := out["invoice"].(map[string]any)
	if d["status"] != "draft" || num(d["total"]) != 2475 || !strings.Contains(d["billTo"].(string), "LS2 9JT") ||
		!strings.Contains(d["items"].([]any)[0].(map[string]any)["description"].(string), "Sita Rai") {
		t.Fatalf("draft: %v", d)
	}
	if code, _ := rc.call("GET", inv, ""); code != 403 {
		t.Fatalf("receptionist opens invoice: %d", code)
	}
	// Edit the draft: add VAT and a discount.
	upd := fmt.Sprintf(`{"kind":"commission","partnerId":%d,"applicationId":%d,"commissionId":%d,"billTo":"University of Leeds","currency":"GBP","taxLabel":"VAT","taxPercent":13,"discount":75,
		"items":[{"description":"Commission: Sita Rai","quantity":1,"unitAmount":2475}]}`, pid, appID, int64(num(comm["commissionId"])))
	code, out = mc.call("PUT", inv, upd)
	if d := out["invoice"].(map[string]any); code != 200 || num(d["tax"]) != 312 || num(d["total"]) != 2712 {
		t.Fatalf("edit draft: %d %v", code, out)
	}
	code, out = mc.call("POST", inv+"/issue", `{"issueDate":"2026-12-26","dueDate":"2027-01-25"}`)
	d = out["invoice"].(map[string]any)
	if code != 200 || d["number"] != "KSC-2026-0001" || d["status"] != "issued" {
		t.Fatalf("issue: %d %v", code, out)
	}
	if code, _ := mc.call("PUT", inv, upd); code != 409 {
		t.Fatalf("edit issued: %d", code)
	}
	if code, _ := mc.call("POST", inv+"/payments", `{"amount":5000,"paidOn":"2026-12-26","method":"bank"}`); code != 400 {
		t.Fatalf("overpayment: %d", code)
	}
	code, out = mc.call("POST", inv+"/payments", `{"amount":1000,"paidOn":"2026-12-26","method":"bank","reference":"SWIFT 123"}`)
	if code != 200 || out["invoice"].(map[string]any)["status"] != "part_paid" {
		t.Fatalf("part payment: %d %v", code, out)
	}
	_, out = mc.call("GET", "/api/admin/invoices/stats", "")
	if o := out["stats"].(map[string]any)["outstanding"].([]any); len(o) != 1 || num(o[0].(map[string]any)["amount"]) != 1712 {
		t.Fatalf("outstanding: %v", out["stats"])
	}
	if code, _ := mc.call("POST", inv+"/void", `{"reason":"Wrong student"}`); code != 409 {
		t.Fatalf("void with payments: %d", code)
	}
	// Email goes to the billing contact.
	before := mailer.count()
	if code, out := mc.call("POST", inv+"/email", `{}`); code != 200 {
		t.Fatalf("email: %d %v", code, out)
	}
	mailer.mu.Lock()
	m := mailer.sent[before]
	mailer.mu.Unlock()
	if m.To[0] != "agents@leeds.test" || !strings.Contains(m.Body, "KSC-2026-0001") || !strings.Contains(m.Body, "GBP 2,712.00") {
		t.Fatalf("invoice email: %v %s", m.To, m.Body)
	}
	code, out = mc.call("POST", inv+"/payments", `{"amount":1712,"paidOn":"2026-12-26","method":"bank"}`)
	if code != 200 || out["invoice"].(map[string]any)["status"] != "paid" {
		t.Fatalf("paid: %d %v", code, out)
	}

	// Client invoice from the planned payment; the schedule is then taken.
	code, out = mc.call("POST", "/api/admin/invoices/from-due", fmt.Sprintf(`{"applicationId":%d,"scheduleId":%d}`, appID, int64(num(sched["scheduleId"]))))
	if code != 201 {
		t.Fatalf("client draft: %d %v", code, out)
	}
	cinv := fmt.Sprintf("/api/admin/invoices/%d", int64(num(out["id"])))
	if code, _ := mc.call("DELETE", fmt.Sprintf("%s/schedules/%d", appPath, int64(num(sched["scheduleId"]))), ""); code != 409 {
		t.Fatalf("delete invoiced schedule: %d", code)
	}
	_, out = mc.call("GET", "/api/admin/invoices/stats", "")
	if len(out["due"].([]any)) != 0 {
		t.Fatalf("due after drafting both: %v", out["due"])
	}
	code, out = mc.call("POST", cinv+"/issue", `{"issueDate":"2026-12-27"}`)
	if code != 200 || out["invoice"].(map[string]any)["number"] != "KSC-2026-0002" || out["invoice"].(map[string]any)["personName"] != "Sita Rai" {
		t.Fatalf("issue client: %d %v", code, out)
	}
	if code, _ := mc.call("POST", cinv+"/void", `{"reason":"no"}`); code != 400 {
		t.Fatalf("void without reason: %d", code)
	}
	if code, out := mc.call("POST", cinv+"/void", `{"reason":"Fee waived by manager"}`); code != 200 || out["invoice"].(map[string]any)["status"] != "void" {
		t.Fatalf("void: %d %v", code, out)
	}
	// Voiding frees the planned payment again; the number is never reused.
	_, out = mc.call("GET", "/api/admin/invoices/stats", "")
	if len(out["due"].([]any)) != 1 {
		t.Fatalf("schedule back in due after void: %v", out["due"])
	}
	code, out = mc.call("POST", "/api/admin/invoices", fmt.Sprintf(`{"kind":"client","applicationId":%d,"currency":"NPR","items":[{"description":"Visa file fee","quantity":1,"unitAmount":5000}]}`, appID))
	if code != 201 {
		t.Fatalf("manual draft: %d %v", code, out)
	}
	_, out = mc.call("POST", fmt.Sprintf("/api/admin/invoices/%d/issue", int64(num(out["id"]))), `{"issueDate":"2026-12-28"}`)
	if out["invoice"].(map[string]any)["number"] != "KSC-2026-0003" {
		t.Fatalf("number after void: %v", out["invoice"])
	}

	// Lists and history.
	_, out = mc.call("GET", fmt.Sprintf("/api/admin/invoices?partner=%d", pid), "")
	if num(out["total"]) != 1 {
		t.Fatalf("partner invoices: %v", out)
	}
	_, out = mc.call("GET", inv, "")
	j, _ := json.Marshal(out["events"])
	for _, f := range []string{"issued as KSC-2026-0001", "payment", "agents@leeds.test"} {
		if !strings.Contains(string(j), f) {
			t.Errorf("invoice history lacks %q", f)
		}
	}
	_, out = cc.call("GET", appPath, "")
	j, _ = json.Marshal(out["events"])
	if !strings.Contains(string(j), "University of Leeds") || !strings.Contains(string(j), "GBP 16500.00") {
		t.Errorf("application history lacks partner/fee: %s", j)
	}

	// Settings: prefix must be short capitals.
	if code, _ := mc.call("PUT", "/api/admin/invoicing-settings", `{"prefix":"kansas-inv","dueDays":30}`); code != 400 {
		t.Fatalf("bad prefix: %d", code)
	}
	if code, out := mc.call("PUT", "/api/admin/invoicing-settings", `{"prefix":"kns","taxNumber":"TEST-PAN","bankDetails":"Test bank","dueDays":14}`); code != 200 ||
		out["invoicing"].(map[string]any)["prefix"] != "KNS" {
		t.Fatalf("settings: %d %v", code, out)
	}

	// Morning digest to managers, once a day.
	s := New(st, Config{Mailer: mailer, PublicURL: "https://kansas.test"}, slog.New(slog.NewTextHandler(io.Discard, nil)))
	before = mailer.count()
	morning := time.Date(2027, 2, 10, 4, 0, 0, 0, time.UTC) // 09:45 in Nepal; invoice 0003 is overdue by then
	s.invoiceDigest(ctx, morning)
	s.invoiceDigest(ctx, morning.Add(time.Hour))
	if got := mailer.count() - before; got != 1 {
		t.Fatalf("digests sent: %d", got)
	}
}
