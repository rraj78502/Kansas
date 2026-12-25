package api

import (
	"context"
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

func TestLeadForms(t *testing.T) {
	st := testDB(t)
	ctx := context.Background()
	hash, _ := HashPassword("correct horse battery")
	if _, err := st.CreateUser(ctx, "admin@kansas.test", "Admin", hash, adminRoleID(t, st), false); err != nil {
		t.Fatal(err)
	}
	teacher, err := st.GetRoleByName(ctx, "Teacher")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.CreateUser(ctx, "teacher@kansas.test", "Teacher", hash, teacher.ID, false); err != nil {
		t.Fatal(err)
	}
	mail := &fakeMailer{}
	srv := httptest.NewServer(New(st, Config{UploadDir: t.TempDir(), Mailer: mail, PublicURL: "https://kansas.test"},
		slog.New(slog.NewTextHandler(io.Discard, nil))).Handler())
	defer srv.Close()
	newClient := func() *client {
		jar, _ := cookiejar.New(nil)
		return &client{t: t, base: srv.URL, http: &http.Client{Jar: jar}}
	}
	pub := newClient()

	// Starter forms are seeded switched off, so visitors can't see them.
	if code, _ := pub.call("GET", "/api/forms/seminar", ""); code != 404 {
		t.Fatalf("inactive starter form is public: %d", code)
	}

	// Only staff with enquiries.manage can manage forms.
	tc := newClient()
	if code, _ := tc.call("POST", "/api/admin/auth/login", `{"email":"teacher@kansas.test","password":"correct horse battery"}`); code != 200 {
		t.Fatal("teacher login")
	}
	if code, _ := tc.call("GET", "/api/admin/forms", ""); code != 403 {
		t.Fatalf("teacher can list forms: %d", code)
	}

	ac := newClient()
	if code, _ := ac.call("POST", "/api/admin/auth/login", `{"email":"admin@kansas.test","password":"correct horse battery"}`); code != 200 {
		t.Fatal("admin login")
	}
	code, out := ac.call("GET", "/api/admin/forms", "")
	if code != 200 || len(out["items"].([]any)) != 3 || len(out["presets"].([]any)) < 5 {
		t.Fatalf("list forms: %d %v", code, out)
	}

	// Validation: bad link, no name, duplicate keys, a choice question without choices, wrong type for a column key.
	code, out = ac.call("POST", "/api/admin/forms", `{"slug":"Bad Slug!","name":"","fields":[
		{"key":"q","type":"text","label":"A"},{"key":"q","type":"text","label":"B"},
		{"key":"pick","type":"select","label":"Pick","options":[]},{"key":"email","type":"text","label":"Email"}]}`)
	if code != 400 {
		t.Fatalf("bad form accepted: %d %v", code, out)
	}
	if f := out["fields"].(map[string]any); f["slug"] == nil || f["name"] == nil || f["fields.1"] == nil || f["fields.2"] == nil || f["fields.3"] == nil {
		t.Fatalf("missing errors: %v", f)
	}

	// A seminar form: name and phone are added (and required) even when left out.
	form := `{"slug":"seminar-jan","name":"Seminar Jan","title":"Register","defaultSource":"Seminar","active":true,"fields":[
		{"key":"email","type":"email","label":"Email","required":false},
		{"key":"country","type":"select","preset":"country","label":"Country","required":true},
		{"key":"intake","type":"select","preset":"intake","label":"Intake"},
		{"key":"topics","type":"checkboxes","label":"Topics","options":["Visa","Scholarships","Visa"]},
		{"key":"ok","type":"consent","label":"I agree to be contacted","required":true}]}`
	code, out = ac.call("POST", "/api/admin/forms", form)
	if code != 201 {
		t.Fatalf("create form: %d %v", code, out)
	}
	created := out["form"].(map[string]any)
	id := itoa(int(created["id"].(float64)))
	fields := created["fields"].([]any)
	if len(fields) != 7 || fields[0].(map[string]any)["key"] != "name" || fields[1].(map[string]any)["key"] != "phone" ||
		fields[1].(map[string]any)["required"] != true || created["defaultSource"] != "seminar" {
		t.Fatalf("name/phone not added or source not cleaned: %v", created)
	}
	if topics := fields[5].(map[string]any)["options"].([]any); len(topics) != 2 {
		t.Fatalf("duplicate choice kept: %v", topics)
	}
	if code, _ := ac.call("POST", "/api/admin/forms", form); code != 400 {
		t.Fatalf("duplicate link accepted: %d", code)
	}

	// Public view: preset choices filled in, no internal name or counts.
	code, out = pub.call("GET", "/api/forms/seminar-jan", "")
	if code != 200 || out["name"] != nil || out["leads"] != nil {
		t.Fatalf("public form: %d %v", code, out)
	}
	intake := out["fields"].([]any)[4].(map[string]any)["options"].([]any)
	if len(intake) < 4 || intake[len(intake)-1] != "Not sure yet" {
		t.Fatalf("intake options: %v", intake)
	}
	firstIntake := intake[0].(string)

	// Submissions are checked against the stored questions.
	code, out = pub.call("POST", "/api/forms/seminar-jan/submit", `{"answers":{"name":"R","phone":"12","email":"bad","country":"Mars","topics":["Visa","Hacking"]}}`)
	if code != 400 {
		t.Fatalf("bad submission: %d %v", code, out)
	}
	if f := out["fields"].(map[string]any); f["name"] == nil || f["phone"] == nil || f["email"] == nil || f["country"] == nil || f["topics"] == nil || f["ok"] == nil {
		t.Fatalf("missing submission errors: %v", f)
	}
	// Honeypot: looks fine, stores nothing.
	if code, _ := pub.call("POST", "/api/forms/seminar-jan/submit", `{"answers":{},"website":"spam"}`); code != 201 {
		t.Fatalf("honeypot: %d", code)
	}
	good := `{"answers":{"name":"Sita Rai","phone":"9801234567","country":"Australia","intake":"` + firstIntake + `",
		"topics":["Scholarships"],"ok":true,"unknown":"dropped"},
		"tracking":{"campaign":"Seminar Bhaktapur!","utmSource":"FB","referrer":"https://www.facebook.com/some/page","landing":"/f/seminar-jan?x=1","channel":"qr"}}`
	if code, out = pub.call("POST", "/api/forms/seminar-jan/submit", good); code != 201 || out["message"] == "" {
		t.Fatalf("submit: %d %v", code, out)
	}
	// No campaign tag: the form's default source is used. Our own site isn't a referrer.
	if code, out = pub.call("POST", "/api/forms/seminar-jan/submit",
		`{"answers":{"name":"Hari KC","phone":"+977 9812345678","country":"Not sure yet","ok":true},"tracking":{"referrer":"https://kansas.test/visa","channel":"bogus"}}`); code != 201 {
		t.Fatalf("submit 2: %d %v", code, out)
	}

	waitFor(t, "form lead emails", func() bool { return mail.count() == 2 })
	mail.mu.Lock()
	m := mail.sent[0]
	if !strings.Contains(m.Body, "Sita") {
		m = mail.sent[1]
	}
	mail.mu.Unlock()
	if !strings.Contains(m.Subject, "Seminar Jan") || !strings.Contains(m.Body, `form "Seminar Jan"`) || !strings.Contains(m.Body, "Source: seminar-bhaktapur") ||
		!strings.Contains(m.Body, "Topics: Scholarships") {
		t.Fatalf("email: %+v", m)
	}

	code, out = ac.call("GET", "/api/admin/enquiries?form="+id, "")
	items := out["items"].([]any)
	if code != 200 || len(items) != 2 {
		t.Fatalf("leads by form: %d %v", code, out)
	}
	var sita, hari map[string]any
	for _, it := range items {
		e := it.(map[string]any)
		if e["name"] == "Sita Rai" {
			sita = e
		} else {
			hari = e
		}
	}
	if sita["source"] != "form" || sita["formName"] != "Seminar Jan" || sita["campaign"] != "seminar-bhaktapur" || sita["utmSource"] != "fb" ||
		sita["referrerHost"] != "facebook.com" || sita["landingPath"] != "/f/seminar-jan" || sita["channel"] != "qr" || sita["country"] != "Australia" {
		t.Fatalf("stored lead: %v", sita)
	}
	details := map[string]string{}
	for _, d := range sita["details"].([]any) {
		dm := d.(map[string]any)
		details[dm["label"].(string)] = dm["value"].(string)
	}
	if details["Intake"] != firstIntake || details["Topics"] != "Scholarships" || !strings.HasPrefix(details["I agree to be contacted"], "Agreed") || len(details) != 3 {
		t.Fatalf("answers: %v", details)
	}
	if hari["campaign"] != "seminar" || hari["referrerHost"] != "" || hari["channel"] != "link" {
		t.Fatalf("defaults: %v", hari)
	}
	if code, out = ac.call("GET", "/api/admin/enquiries?campaign=Seminar-Bhaktapur", ""); code != 200 || len(out["items"].([]any)) != 1 {
		t.Fatalf("filter by campaign: %d %v", code, out)
	}

	// The built-in forms record tracking too.
	if code, _ := pub.call("POST", "/api/enquiries", `{"name":"Gita","email":"gita@example.com","phone":"9811111111","tracking":{"utmSource":"google","referrer":"google.com"}}`); code != 201 {
		t.Fatal("contact with tracking")
	}
	code, out = ac.call("GET", "/api/admin/stats", "")
	if code != 200 || !hasLabel(out["byCampaign"], "seminar-bhaktapur") || !hasLabel(out["byCampaign"], "google") || !hasLabel(out["byForm"], "Seminar Jan") {
		t.Fatalf("stats: %v %v", out["byCampaign"], out["byForm"])
	}

	// Counts, copy, delete rules.
	code, out = ac.call("GET", "/api/admin/forms/"+id, "")
	if code != 200 || out["form"].(map[string]any)["leads"].(float64) != 2 {
		t.Fatalf("lead count: %d %v", code, out)
	}
	if code, _ := ac.call("DELETE", "/api/admin/forms/"+id, ""); code != 409 {
		t.Fatalf("deleted a form with leads: %d", code)
	}
	code, out = ac.call("POST", "/api/admin/forms/"+id+"/duplicate", "{}")
	cp, _ := out["form"].(map[string]any)
	if code != 201 || cp["active"] != false || cp["slug"] != "seminar-jan-2" {
		t.Fatalf("duplicate: %d %v", code, out)
	}
	if code, _ := ac.call("DELETE", "/api/admin/forms/"+itoa(int(cp["id"].(float64))), ""); code != 204 {
		t.Fatalf("delete copy: %d", code)
	}

	// Switching a form off hides it and stops submissions; its leads stay.
	off := strings.Replace(form, `"active":true`, `"active":false`, 1)
	if code, _ := ac.call("PUT", "/api/admin/forms/"+id, off); code != 200 {
		t.Fatal("switch off")
	}
	if code, _ := pub.call("POST", "/api/forms/seminar-jan/submit", good); code != 404 {
		t.Fatalf("switched-off form accepts leads: %d", code)
	}
	if code, out = ac.call("GET", "/api/admin/enquiries?form="+id, ""); len(out["items"].([]any)) != 2 {
		t.Fatalf("leads lost: %d %v", code, out)
	}
}

func hasLabel(v any, label string) bool {
	list, _ := v.([]any)
	for _, it := range list {
		if it.(map[string]any)["label"] == label {
			return true
		}
	}
	return false
}

func TestTrackingClean(t *testing.T) {
	got := trackingInput{
		Campaign: "  Facebook Ad #1 ", Referrer: "javascript:alert(1)", Landing: "//evil.example/x", Channel: "QR",
	}.clean("website", "kansas.edu.np")
	want := store.Tracking{Campaign: "facebook-ad-1", Channel: "qr"}
	if got != want {
		t.Fatalf("clean: %+v, want %+v", got, want)
	}
	if got := (trackingInput{Referrer: "www.Kansas.edu.np"}).clean("link", "kansas.edu.np"); got.ReferrerHost != "" {
		t.Fatalf("own site counted as referrer: %+v", got)
	}
	if got := cleanTag(strings.Repeat("a", 200)); len(got) != 80 {
		t.Fatalf("tag not limited: %d", len(got))
	}
}

func TestIntakeOptions(t *testing.T) {
	got := intakeOptions(time.Date(2026, 12, 15, 0, 0, 0, 0, time.UTC))
	if got[0] != "Jan 2027" || got[len(got)-1] != "Not sure yet" {
		t.Fatalf("intakes: %v", got)
	}
	for _, o := range got[:len(got)-1] {
		if !intakeRe.MatchString(o) {
			t.Fatalf("intake %q doesn't match the pattern", o)
		}
	}
}
