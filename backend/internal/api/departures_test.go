package api

import (
	"context"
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

	"github.com/rraj78502/Kansas/backend/internal/store"
)

func TestDepartures(t *testing.T) {
	st := testDB(t)
	ctx := context.Background()
	hash, _ := HashPassword("correct horse battery")
	if _, err := st.CreateUser(ctx, "admin@kansas.test", "Asha Admin", hash, adminRoleID(t, st), false); err != nil {
		t.Fatal(err)
	}
	for _, role := range []string{"Receptionist", "Counsellor"} {
		r, err := st.GetRoleByName(ctx, role)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := st.CreateUser(ctx, strings.ToLower(role)+"@kansas.test", "Ramesh "+role, hash, r.ID, false); err != nil {
			t.Fatal(err)
		}
	}
	srv := httptest.NewServer(New(st, Config{UploadDir: t.TempDir(), Mailer: &fakeMailer{}, PublicURL: "https://kansas.test"},
		slog.New(slog.NewTextHandler(io.Discard, nil))).Handler())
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
	pub, ac, rc, cc := login(""), login("admin@kansas.test"), login("receptionist@kansas.test"), login("counsellor@kansas.test")

	// A lead, an interest, an application.
	if code, out := pub.call("POST", "/api/enquiries", `{"name":"Sita Rai","email":"sita@example.com","phone":"9841000000",
		"country":"UK","course":"IT","visaType":"Student Visa","source":"contact"}`); code != 201 {
		t.Fatalf("contact: %d %v", code, out)
	}
	_, list := ac.call("GET", "/api/admin/interests", "")
	iid := int64(list["items"].([]any)[0].(map[string]any)["id"].(float64))
	code, out := cc.call("POST", fmt.Sprintf("/api/admin/interests/%d/convert", iid), "{}")
	if code != 201 {
		t.Fatalf("convert: %d %v", code, out)
	}
	appID := int64(out["application"].(map[string]any)["id"].(float64))
	appPath := fmt.Sprintf("/api/admin/applications/%d", appID)

	// No departure before the visa; the visa opens one, once.
	if _, out := cc.call("GET", appPath+"/departure", ""); out["id"] != nil {
		t.Fatalf("departure before visa: %v", out)
	}
	if code, out := cc.call("PATCH", appPath, `{"stage":"visa_granted"}`); code != 200 {
		t.Fatalf("visa granted: %d %v", code, out)
	}
	cc.call("PATCH", appPath, `{"stage":"ready_to_fly"}`)
	_, out = cc.call("GET", appPath+"/departure", "")
	if out["id"] == nil {
		t.Fatalf("no departure after visa: %v", out)
	}
	depID := int64(out["id"].(float64))
	dpath := fmt.Sprintf("/api/admin/departures/%d", depID)
	if n, _, _ := st.ListDepartures(ctx, store.DepartureFilter{}); len(n) != 1 {
		t.Fatalf("departures: %d", len(n))
	}

	// A UK-only task applies to this "UK" student; an Australian one does not.
	if code, out := ac.call("POST", "/api/admin/departure-tasks", `{"key":"uk-evisa","country":"United Kingdom","section":"documents",
		"label":"Check your eVisa in your UKVI account","dueDays":-7,"required":true,"active":true}`); code != 200 {
		t.Fatalf("uk task: %d %v", code, out)
	}
	ac.call("POST", "/api/admin/departure-tasks", `{"key":"au-oshc","country":"Australia","section":"health","label":"OSHC","required":true,"active":true}`)
	if code, _ := cc.call("POST", "/api/admin/departure-tasks", `{"key":"x-y","section":"documents","label":"Nope","active":true}`); code != 403 {
		t.Fatalf("counsellor edits tasks: %d", code)
	}
	if code, _ := ac.call("POST", "/api/admin/departure-tasks", `{"key":"uk-evisa","section":"documents","label":"Duplicate","active":true}`); code != 400 {
		t.Fatalf("duplicate key: %d", code)
	}

	// Flight in 20 days: tasks due earlier are overdue.
	flight := time.Now().In(nepal).AddDate(0, 0, 20).Format("2006-01-02")
	code, out = cc.call("PATCH", dpath, `{"flightDate":"`+flight+`","flightDetails":"QR 653 via Doha","airportPickup":"university","notes":"Nervous flyer"}`)
	if code != 200 {
		t.Fatalf("patch: %d %v", code, out)
	}
	d := out["departure"].(map[string]any)
	tasks := out["tasks"].([]any)
	var uk, au, passport map[string]any
	for _, x := range tasks {
		m := x.(map[string]any)
		switch m["key"] {
		case "uk-evisa":
			uk = m
		case "au-oshc":
			au = m
		case "passport-valid":
			passport = m
		}
	}
	if uk == nil || au != nil {
		t.Fatalf("country tasks: uk=%v au=%v", uk, au)
	}
	wantDue := time.Now().In(nepal).AddDate(0, 0, 20-56).Format("2006-01-02")
	if passport["dueDate"] != wantDue {
		t.Fatalf("due date %v, want %s", passport["dueDate"], wantDue)
	}
	if d["overdue"].(float64) < 2 || d["requiredTotal"].(float64) < 15 || d["requiredDone"] != 0.0 {
		t.Fatalf("readiness: %v", d)
	}

	// Staff tick a task; it records who.
	code, out = cc.call("PUT", dpath+"/tasks/passport-valid", `{"done":true}`)
	if code != 200 || out["departure"].(map[string]any)["requiredDone"] != 1.0 {
		t.Fatalf("tick: %d %v", code, out)
	}
	for _, x := range out["tasks"].([]any) {
		if m := x.(map[string]any); m["key"] == "passport-valid" && m["doneBy"] != "Ramesh Counsellor" {
			t.Fatalf("done by: %v", m)
		}
	}
	if code, _ := cc.call("PUT", dpath+"/tasks/au-oshc", `{"done":true}`); code != 404 {
		t.Fatalf("tick task for another country: %d", code)
	}

	// Receptionists can see the board but not change anything.
	if code, out := rc.call("GET", "/api/admin/departures", ""); code != 200 || out["total"] != 1.0 {
		t.Fatalf("receptionist board: %d %v", code, out)
	}
	if code, _ := rc.call("PATCH", dpath, `{"city":"Leeds"}`); code != 403 {
		t.Fatalf("receptionist patch: %d", code)
	}
	if _, out := cc.call("GET", "/api/admin/departures?days=14", ""); out["total"] != 0.0 {
		t.Fatalf("days filter: %v", out)
	}

	// A briefing: invite, then mark attended.
	code, out = cc.call("POST", "/api/admin/briefings", `{"title":"UK September briefing","startsAt":"2027-08-01T14:00","place":"Kansas office"}`)
	if code != 200 {
		t.Fatalf("briefing: %d %v", code, out)
	}
	bid := int64(out["briefing"].(map[string]any)["id"].(float64))
	if code, out := cc.call("POST", fmt.Sprintf("/api/admin/briefings/%d/invite", bid), fmt.Sprintf(`{"departureIds":[%d]}`, depID)); code != 200 || out["invited"] != 1.0 {
		t.Fatalf("invite: %d %v", code, out)
	}
	cc.call("PATCH", dpath, `{"briefingAttended":true}`)
	if _, out := cc.call("GET", fmt.Sprintf("/api/admin/briefings/%d", bid), ""); out["briefing"].(map[string]any)["attended"] != 1.0 {
		t.Fatalf("attendance: %v", out)
	}

	// Country guide: sources required; saved under one spelling.
	if code, _ := ac.call("PUT", "/api/admin/country-guides/UK/emergency", `{"body":"Call the emergency number.","sources":""}`); code != 400 {
		t.Fatalf("guide without sources: %d", code)
	}
	if code, out := ac.call("PUT", "/api/admin/country-guides/UK/emergency", `{"body":"Test text.","sources":"https://www.gov.uk","checkedOn":"2026-12-26"}`); code != 200 {
		t.Fatalf("guide: %d %v", code, out)
	}
	if _, out := cc.call("GET", "/api/admin/country-guides/United%20Kingdom", ""); len(out["items"].([]any)) != 1 {
		t.Fatalf("guide by other spelling: %v", out)
	}

	// The student: own departure only, no staff fields, can set travel details and tick.
	acct, err := st.CreateStudentPassword(ctx, "sita@example.com", "Sita Rai", "+9779841000000", "x")
	if err != nil {
		t.Fatal(err)
	}
	if err := st.CreateStudentSession(ctx, hashToken("tok-sita"), acct.ID, time.Now().Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	jar, _ := cookiejar.New(nil)
	u, _ := url.Parse(srv.URL + "/api")
	jar.SetCookies(u, []*http.Cookie{{Name: studentCookie, Value: "tok-sita", Path: "/api"}})
	stu := &client{t: t, base: srv.URL, http: &http.Client{Jar: jar}}
	code, out = stu.call("GET", "/api/student/departures", "")
	if code != 200 || len(out["items"].([]any)) != 1 {
		t.Fatalf("student departures: %d %v", code, out)
	}
	sd := out["items"].([]any)[0].(map[string]any)
	for _, k := range []string{"notes", "emergencyContact", "ownerName", "ownerId", "events"} {
		if _, ok := sd[k]; ok {
			t.Errorf("student sees %s", k)
		}
	}
	if sd["stage"] != "Ready to fly" || sd["briefing"].(map[string]any)["attended"] != true || len(sd["guide"].([]any)) != 1 {
		t.Fatalf("student view: %v", sd)
	}
	spath := fmt.Sprintf("/api/student/departures/%d", depID)
	// Staff-only fields in a student's request are ignored.
	if code, out := stu.call("PUT", spath, `{"accommodation":"Leeds halls","arrivalDate":"`+flight+`","notes":"hacked","ownerId":1}`); code != 200 {
		t.Fatalf("student update: %d %v", code, out)
	}
	if code, out := stu.call("PUT", spath+"/tasks/flight-booked", `{"done":true}`); code != 200 {
		t.Fatalf("student tick: %d %v", code, out)
	}
	dd, err := st.GetDeparture(ctx, depID)
	if err != nil || dd.Accommodation != "Leeds halls" || dd.Notes != "Nervous flyer" || dd.OwnerID != nil || dd.RequiredDone != 2 {
		t.Fatalf("after student edits: %+v %v", dd, err)
	}
	if code, _ := stu.call("PUT", spath, `{"arrivalDate":"2000-01-01"}`); code != 400 {
		t.Fatalf("arrival before flight: %d", code)
	}

	// Another student can't see or change it.
	other, _ := st.CreateStudentPassword(ctx, "hari@example.com", "Hari KC", "+9779800000001", "x")
	st.CreateStudentSession(ctx, hashToken("tok-hari"), other.ID, time.Now().Add(time.Hour)) //nolint:errcheck
	jar2, _ := cookiejar.New(nil)
	jar2.SetCookies(u, []*http.Cookie{{Name: studentCookie, Value: "tok-hari", Path: "/api"}})
	hari := &client{t: t, base: srv.URL, http: &http.Client{Jar: jar2}}
	if _, out := hari.call("GET", "/api/student/departures", ""); len(out["items"].([]any)) != 0 {
		t.Fatalf("other student sees: %v", out)
	}
	if code, _ := hari.call("PUT", spath+"/tasks/check-in", `{"done":true}`); code != 404 {
		t.Fatalf("other student ticks: %d", code)
	}

	// History has the flight date, the ticks and the briefing.
	_, out = cc.call("GET", dpath+"/events", "")
	fields := []string{}
	for _, e := range out["items"].([]any) {
		fields = append(fields, e.(map[string]any)["field"].(string))
	}
	joined := strings.Join(fields, ",")
	for _, f := range []string{"flight date", "task", "briefing", "briefing attended", "accommodation"} {
		if !strings.Contains(joined, f) {
			t.Errorf("history lacks %q: %s", f, joined)
		}
	}

	// Deleting the person removes the departure with the application.
	if code, _ := ac.call("DELETE", fmt.Sprintf("/api/admin/enquiries/%d/person", int64(d["enquiryId"].(float64))), ""); code != 200 {
		t.Fatalf("delete person: %d", code)
	}
	if _, err := st.GetDeparture(ctx, depID); err == nil {
		t.Fatal("departure survived delete person")
	}
}
