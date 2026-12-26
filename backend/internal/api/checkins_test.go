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
)

func TestOfficeCheckin(t *testing.T) {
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
	srv := httptest.NewServer(New(st, Config{UploadDir: t.TempDir()}, slog.New(slog.NewTextHandler(io.Discard, nil))).Handler())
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
	num := func(v any) int64 { f, _ := v.(float64); return int64(f) }

	// Closed until a manager turns it on.
	if code, _ := pub.call("GET", "/api/check-in/anything", ""); code != 404 {
		t.Fatalf("check-in before setup: %d", code)
	}
	if code, _ := rc.call("PUT", "/api/admin/check-ins/setup", `{"enabled":true}`); code != 403 {
		t.Fatalf("receptionist sets up: %d", code)
	}
	code, out := mc.call("PUT", "/api/admin/check-ins/setup", `{"enabled":true,"welcome":"Welcome to Kansas!"}`)
	key, _ := out["key"].(string)
	if code != 200 || len(key) < 12 {
		t.Fatalf("setup: %d %v", code, out)
	}
	if code, _ := pub.call("GET", "/api/check-in/wrong-key", ""); code != 404 {
		t.Fatalf("wrong key: %d", code)
	}
	code, out = pub.call("GET", "/api/check-in/"+key, "")
	if code != 200 || out["welcome"] != "Welcome to Kansas!" || len(out["reasons"].([]any)) != 7 {
		t.Fatalf("form: %d %v", code, out)
	}

	// A first-time visitor.
	if code, _ := pub.call("POST", "/api/check-in/"+key, `{"name":"Hari Thapa","phone":"9800000001","reason":"counselling"}`); code != 400 {
		t.Fatalf("no consent: %d", code)
	}
	body1 := `{"name":"Hari Thapa","phone":"9800000001","reason":"counselling","note":"Thinking about Australia","consent":true}`
	code, out = pub.call("POST", "/api/check-in/"+key, body1)
	tok1, _ := out["token"].(string)
	if s := out["status"].(map[string]any); code != 201 || num(s["number"]) != 1 || num(s["ahead"]) != 0 || s["returning"] != false {
		t.Fatalf("first visitor: %d %v", code, out)
	}
	// A double tap gives the same number.
	_, out = pub.call("POST", "/api/check-in/"+key, body1)
	if out["token"] != tok1 {
		t.Fatalf("double tap: %v", out)
	}
	_, out = ac.call("GET", "/api/admin/enquiries?source=walk-in", "")
	if items := out["items"].([]any); len(items) != 1 || !strings.Contains(items[0].(map[string]any)["message"].(string), "Australia") {
		t.Fatalf("walk-in enquiry: %v", out)
	}

	// Someone who enquired online is recognised by email; no second enquiry.
	pub.call("POST", "/api/enquiries", `{"name":"Sita Rai","email":"sita@example.com","phone":"9841000000","country":"UK","visaType":"Student Visa","source":"contact"}`)
	code, out = pub.call("POST", "/api/check-in/"+key, `{"name":"Sita Rai","phone":"9811111111","email":"SITA@example.com","reason":"documents","consent":true}`)
	tok2, _ := out["token"].(string)
	if s := out["status"].(map[string]any); code != 201 || num(s["number"]) != 2 || num(s["ahead"]) != 1 || s["returning"] != true {
		t.Fatalf("returning visitor: %d %v", code, out)
	}
	_, out = ac.call("GET", "/api/admin/enquiries", "")
	if num(out["total"]) != 2 {
		t.Fatalf("enquiries after returning visitor: %v", out["total"])
	}

	// Front desk adds a walk-in (no consent box on the desk form).
	if code, _ := tc.call("GET", "/api/admin/check-ins", ""); code != 403 {
		t.Fatalf("teacher sees queue: %d", code)
	}
	code, out = rc.call("POST", "/api/admin/check-ins", `{"name":"Gita KC","phone":"9800000003","reason":"payment"}`)
	v3 := out["visit"].(map[string]any)
	if code != 201 || num(v3["number"]) != 3 || v3["via"] != "desk" {
		t.Fatalf("desk walk-in: %d %v", code, out)
	}
	id3 := num(v3["id"])

	_, out = cc.call("GET", "/api/admin/check-ins", "")
	visits := out["visits"].([]any)
	if len(visits) != 3 {
		t.Fatalf("queue: %v", out)
	}
	id1, id2 := num(visits[0].(map[string]any)["id"]), num(visits[1].(map[string]any)["id"])
	if visits[1].(map[string]any)["enquiryId"] == nil || visits[1].(map[string]any)["returning"] != true {
		t.Fatalf("returning visitor linked: %v", visits[1])
	}

	// Counsellor calls #1 in; #2 moves to the front; #1's phone shows who.
	code, out = cc.call("POST", fmt.Sprintf("/api/admin/check-ins/%d", id1), `{"action":"call"}`)
	if code != 200 || out["status"] != "with_staff" || num(out["assignedTo"]) != ids["Counsellor"] {
		t.Fatalf("call in: %d %v", code, out)
	}
	_, out = pub.call("GET", "/api/check-in/status/"+tok1, "")
	if out["status"] != "with_staff" || out["with"] != "Ram" {
		t.Fatalf("visitor 1 status: %v", out)
	}
	if _, out = pub.call("GET", "/api/check-in/status/"+tok2, ""); num(out["ahead"]) != 0 {
		t.Fatalf("visitor 2 ahead: %v", out)
	}
	if out["with"] != "" || out["number"] == nil {
		t.Fatalf("visitor 2 sees: %v", out)
	}
	if code, _ := pub.call("GET", "/api/check-in/status/nope", ""); code != 404 {
		t.Fatalf("bad token: %d", code)
	}

	// Assign, leave, done, undo.
	if code, out := rc.call("POST", fmt.Sprintf("/api/admin/check-ins/%d", id2), fmt.Sprintf(`{"action":"assign","assignee":%d}`, ids["Counsellor"])); code != 200 || out["status"] != "waiting" {
		t.Fatalf("assign: %d %v", code, out)
	}
	if code, _ := rc.call("POST", fmt.Sprintf("/api/admin/check-ins/%d", id3), `{"action":"left","outcome":"Had to go, will come back Sunday"}`); code != 200 {
		t.Fatalf("left: %d", code)
	}
	if code, _ := rc.call("POST", fmt.Sprintf("/api/admin/check-ins/%d", id3), `{"action":"done"}`); code != 409 {
		t.Fatalf("done after left: %d", code)
	}
	if code, out := rc.call("POST", fmt.Sprintf("/api/admin/check-ins/%d", id3), `{"action":"wait"}`); code != 200 || out["status"] != "waiting" || out["outcome"] != "" {
		t.Fatalf("undo left: %d %v", code, out)
	}
	if code, out := cc.call("POST", fmt.Sprintf("/api/admin/check-ins/%d", id1), `{"action":"done","outcome":"Explained Australia options; booked IELTS"}`); code != 200 || out["status"] != "done" || out["finishedAt"] == nil {
		t.Fatalf("done: %d %v", code, out)
	}
	if code, _ := cc.call("POST", fmt.Sprintf("/api/admin/check-ins/%d", id1), `{"action":"fly"}`); code != 400 {
		t.Fatalf("bad action: %d", code)
	}

	_, out = mc.call("GET", "/api/admin/check-ins", "")
	if s := out["stats"].(map[string]any); num(s["visits"]) != 3 || num(s["new"]) != 2 || num(s["done"]) != 1 || num(s["waiting"]) != 2 || s["avgWaitMin"] == nil {
		t.Fatalf("stats: %v", out["stats"])
	}
	// The visit shows on the person's enquiry.
	_, out = ac.call("GET", "/api/admin/enquiries?source=walk-in", "")
	hari := num(out["items"].([]any)[0].(map[string]any)["id"])
	if _, out = rc.call("GET", fmt.Sprintf("/api/admin/check-ins?enquiry=%d", hari), ""); len(out["visits"].([]any)) != 1 {
		t.Fatalf("enquiry visits: %v", out)
	}
	if _, out = mc.call("GET", "/api/admin/check-ins/stats", ""); num(out["stats"].(map[string]any)["visits"]) != 3 {
		t.Fatalf("30-day stats: %v", out)
	}

	// Yesterday's open visits are closed by the daily job.
	if _, err := st.Pool().Exec(ctx, `UPDATE office_visits SET day = day - 1 WHERE id IN ($1, $2)`, id2, id3); err != nil {
		t.Fatal(err)
	}
	if n, err := st.CloseOldVisits(ctx); err != nil || n != 2 {
		t.Fatalf("close old: %d %v", n, err)
	}
	v, _ := st.GetVisit(ctx, id2)
	if v.Status != "left" || !strings.Contains(v.Outcome, "automatically") {
		t.Fatalf("closed: %+v", v)
	}

	// A new key retires the old poster.
	_, out = mc.call("PUT", "/api/admin/check-ins/setup", `{"enabled":true,"newKey":true}`)
	if out["key"] == key {
		t.Fatal("key not replaced")
	}
	if code, _ := pub.call("GET", "/api/check-in/"+key, ""); code != 404 {
		t.Fatalf("old key after replace: %d", code)
	}
}
