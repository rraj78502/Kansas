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

func TestPersonKey(t *testing.T) {
	st := testDB(t)
	ctx := context.Background()
	for _, c := range []struct{ email, phone, want string }{
		{" Sita@Example.COM ", "9841000000", "e:sita@example.com"},
		{"", "9841000000", "p:9841000000"},
		{"", "+977 984-100 0000", "p:9841000000"},
		{"", "977-9841000000", "p:9841000000"},
		{"", "01-5550000", "p:015550000"},
		{"", "123", ""},
		{"", "", ""},
	} {
		got, err := st.PersonKeyFor(ctx, c.email, c.phone)
		if err != nil || got != c.want {
			t.Errorf("personKey(%q, %q) = %q, %v; want %q", c.email, c.phone, got, err, c.want)
		}
	}
}

func TestInterestedServices(t *testing.T) {
	st := testDB(t)
	ctx := context.Background()
	hash, _ := HashPassword("correct horse battery")
	admin, err := st.CreateUser(ctx, "admin@kansas.test", "Asha Admin", hash, adminRoleID(t, st), false)
	if err != nil {
		t.Fatal(err)
	}
	for _, role := range []string{"Receptionist", "Teacher", "Counsellor"} {
		r, err := st.GetRoleByName(ctx, role)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := st.CreateUser(ctx, strings.ToLower(role)+"@kansas.test", role, hash, r.ID, false); err != nil {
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
	pub, ac := login(""), login("admin@kansas.test")
	rc, tc, cc := login("receptionist@kansas.test"), login("teacher@kansas.test"), login("counsellor@kansas.test")

	// Public services come with the site content; the seeded list is there.
	_, content := pub.call("GET", "/api/content", "")
	if svc, _ := content["services"].([]any); len(svc) != 10 || svc[0] != "Student Visa" {
		t.Fatalf("public services: %v", content["services"])
	}

	// Contact form with a visa type: a draft interest for that person.
	if code, out := pub.call("POST", "/api/enquiries", `{"name":"Sita Rai","email":"Sita@Example.com","phone":"9841000000",
		"country":"Australia","course":"IT","visaType":"Student Visa","source":"contact"}`); code != 201 {
		t.Fatalf("contact: %d %v", code, out)
	}
	// The same person again, by the pop-up (no interest) and the visa check
	// (same service and country: the draft is not duplicated, it gains the level).
	pub.call("POST", "/api/enquiries", `{"name":"Sita Rai","email":"sita@example.com","phone":"9841000000","source":"popup"}`)
	vc := `{"name":"Sita Rai","email":"sita@example.com","phone":"9841000000","dateOfBirth":"2004-05-01","qualification":"plus2",
		"grade":"3.2","englishTest":"ielts","englishScore":"6.5","country":"au","level":"master","budget":"20-35","refused":"no",
		"intake":"6m","heardFrom":"facebook"}`
	if code, out := pub.call("POST", "/api/visa-check", vc); code != 201 {
		t.Fatalf("visa check: %d %v", code, out)
	}
	// A phone-only lead from a lead form with the "service" and "intake" questions.
	if code, out := ac.call("POST", "/api/admin/forms", `{"slug":"walk-in-test","name":"Walk-in","title":"Welcome","active":true,"fields":[
		{"key":"service","type":"select","preset":"service","label":"Service"},
		{"key":"intake","type":"select","preset":"intake","label":"Intake"}]}`); code != 200 && code != 201 {
		t.Fatalf("form: %d %v", code, out)
	}
	_, pf := pub.call("GET", "/api/forms/walk-in-test", "")
	var opts []any
	for _, fl := range pf["fields"].([]any) {
		if m := fl.(map[string]any); m["key"] == "service" {
			opts, _ = m["options"].([]any)
		}
	}
	if len(opts) != 10 {
		t.Fatalf("service choices: %v", pf)
	}
	intake := intakeOptions(time.Now())[0]
	if code, out := pub.call("POST", "/api/forms/walk-in-test/submit", `{"answers":{"name":"Hari KC","phone":"+977 980-000 0001",
		"service":"Working Visa","intake":"`+intake+`"}}`); code != 201 {
		t.Fatalf("form submit: %d %v", code, out)
	}
	if code, _ := pub.call("POST", "/api/forms/walk-in-test/submit", `{"answers":{"name":"Hari KC","phone":"9800000001","service":"Free money"}}`); code != 400 {
		t.Fatalf("unknown service accepted: %d", code)
	}

	code, out := ac.call("GET", "/api/admin/interests?drafts=1", "")
	if code != 200 || out["total"].(float64) != 2 {
		t.Fatalf("drafts: %d %v", code, out)
	}
	var sita map[string]any
	for _, it := range out["items"].([]any) {
		if m := it.(map[string]any); m["person"].(map[string]any)["name"] == "Sita Rai" {
			sita = m
		}
	}
	if sita == nil || sita["serviceName"] != "Student Visa" || sita["country"] != "Australia" || sita["course"] != "IT" ||
		sita["studyLevel"] != "Master's" || sita["autoCreated"] != true || sita["personKey"] != nil {
		t.Fatalf("sita's draft: %v", sita)
	}
	sitaID := int64(sita["id"].(float64))
	if hari, _ := st.InterestsByPerson(ctx, "p:9800000001"); len(hari) != 1 || hari[0].ServiceName != "Working Visa" || hari[0].Intake == nil || *hari[0].Intake != intakeMonth(intake) {
		t.Fatalf("hari's draft: %+v", hari)
	}

	// The enquiry page shows the person's interests and other enquiries.
	enqs, _, _ := st.ListEnquiries(ctx, store.EnquiryFilter{Query: "Sita", Limit: 10})
	if len(enqs) != 3 {
		t.Fatalf("sita enquiries: %d", len(enqs))
	}
	first := enqs[len(enqs)-1].ID
	code, out = ac.call("GET", fmt.Sprintf("/api/admin/enquiries/%d/person", first), "")
	if code != 200 || len(out["interests"].([]any)) != 1 || len(out["enquiries"].([]any)) != 2 {
		t.Fatalf("person: %d %v", code, out)
	}

	// Permissions: a Teacher sees nothing; a Receptionist can record interests but not applications.
	if code, _ := tc.call("GET", "/api/admin/interests", ""); code != 403 {
		t.Fatalf("teacher interests: %d", code)
	}
	if code, _ := rc.call("GET", "/api/admin/interests", ""); code != 200 {
		t.Fatalf("receptionist interests: %d", code)
	}
	if code, _ := rc.call("POST", fmt.Sprintf("/api/admin/interests/%d/convert", sitaID), "{}"); code != 403 {
		t.Fatalf("receptionist convert: %d", code)
	}
	if code, _ := rc.call("GET", "/api/admin/applications", ""); code != 403 {
		t.Fatalf("receptionist applications: %d", code)
	}
	if code, _ := rc.call("POST", "/api/admin/services", `{"name":"Air tickets","category":"other"}`); code != 403 {
		t.Fatalf("receptionist services: %d", code)
	}

	// Validation.
	code, out = ac.call("PATCH", fmt.Sprintf("/api/admin/interests/%d", sitaID), `{"intake":"Feb 2027","nextFollowUp":"tomorrow","priority":"urgent","status":"converted","ownerId":9999}`)
	if code != 400 {
		t.Fatalf("bad update accepted: %d %v", code, out)
	}
	if f := out["fields"].(map[string]any); f["intake"] == nil || f["nextFollowUp"] == nil || f["priority"] == nil || f["status"] == nil {
		t.Fatalf("missing errors: %v", f)
	}
	if code, out := ac.call("PATCH", fmt.Sprintf("/api/admin/interests/%d", sitaID), `{"status":"dropped"}`); code != 400 || out["fields"].(map[string]any)["dropReason"] == nil {
		t.Fatalf("drop without reason: %d %v", code, out)
	}

	// Confirm the draft, assign it and set a follow-up for today (Nepal time).
	today := time.Now().In(nepal).Format("2006-01-02")
	code, out = ac.call("PATCH", fmt.Sprintf("/api/admin/interests/%d", sitaID), fmt.Sprintf(
		`{"confirm":true,"ownerId":%d,"nextFollowUp":"%s","intake":"2027-02","budgetNpr":2500000,"priority":"high","status":"discussed"}`, admin.ID, today))
	if code != 200 {
		t.Fatalf("update: %d %v", code, out)
	}
	in := out["interest"].(map[string]any)
	if in["autoCreated"] != false || in["ownerName"] != "Asha Admin" || in["intake"] != "2027-02" || in["budgetNpr"].(float64) != 2500000 {
		t.Fatalf("updated: %v", in)
	}
	code, out = ac.call("GET", fmt.Sprintf("/api/admin/interests/%d/events", sitaID), "")
	if code != 200 || len(out["items"].([]any)) < 4 {
		t.Fatalf("events: %d %v", code, out)
	}

	// Follow-ups due and stats.
	code, out = ac.call("GET", "/api/admin/interests?due=today&owner=me", "")
	if code != 200 || out["total"].(float64) != 1 {
		t.Fatalf("due today: %d %v", code, out)
	}
	code, out = ac.call("GET", "/api/admin/interests/stats", "")
	if code != 200 || out["myDueToday"].(float64) != 1 || out["drafts"].(float64) != 1 || out["openInterests"].(float64) != 2 {
		t.Fatalf("stats: %d %v", code, out)
	}
	var feb float64
	for _, m := range out["byIntake"].([]any) {
		if m.(map[string]any)["label"] == "2027-02" {
			feb = m.(map[string]any)["count"].(float64)
		}
	}
	if len(out["byIntake"].([]any)) != 12 || (time.Now().Before(time.Date(2027, 2, 1, 0, 0, 0, 0, nepal)) && feb != 1) {
		t.Fatalf("by intake: %v", out["byIntake"])
	}

	// A counsellor adds a second interest by hand.
	code, out = cc.call("POST", "/api/admin/interests", fmt.Sprintf(`{"enquiryId":%d,"serviceId":8,"notes":"Wants evening classes"}`, first))
	if code != 201 || out["interest"].(map[string]any)["serviceName"] != "IELTS / PTE Classes" {
		t.Fatalf("add interest: %d %v", code, out)
	}
	if code, _ := cc.call("POST", "/api/admin/interests", fmt.Sprintf(`{"enquiryId":%d,"serviceId":999}`, first)); code != 400 {
		t.Fatalf("unknown service: %d", code)
	}

	// Convert: an application starts, the interest and the enquiry are converted; twice is a conflict.
	code, out = cc.call("POST", fmt.Sprintf("/api/admin/interests/%d/convert", sitaID), "{}")
	if code != 201 {
		t.Fatalf("convert: %d %v", code, out)
	}
	app := out["application"].(map[string]any)
	appID := int64(app["id"].(float64))
	if app["stage"] != "documents" || app["ownerName"] != "Asha Admin" || app["intake"] != "2027-02" {
		t.Fatalf("application: %v", app)
	}
	if code, _ := cc.call("POST", fmt.Sprintf("/api/admin/interests/%d/convert", sitaID), "{}"); code != 409 {
		t.Fatalf("convert twice: %d", code)
	}
	if e, _ := st.GetEnquiry(ctx, *mustInterest(t, st, sitaID).EnquiryID); e.Status != "converted" {
		t.Fatalf("enquiry status: %s", e.Status)
	}
	if code, _ := ac.call("DELETE", fmt.Sprintf("/api/admin/interests/%d", sitaID), ""); code != 409 {
		t.Fatalf("delete converted interest: %d", code)
	}
	if code, out := cc.call("PATCH", fmt.Sprintf("/api/admin/applications/%d", appID), `{"stage":"applied","university":"University of Sydney"}`); code != 200 ||
		out["application"].(map[string]any)["stage"] != "applied" {
		t.Fatalf("stage: %d %v", code, out)
	}
	if code, _ := cc.call("PATCH", fmt.Sprintf("/api/admin/applications/%d", appID), `{"stage":"flying"}`); code != 400 {
		t.Fatalf("bad stage: %d", code)
	}
	code, out = cc.call("GET", fmt.Sprintf("/api/admin/applications/%d", appID), "")
	if code != 200 || len(out["events"].([]any)) < 3 || out["application"].(map[string]any)["person"].(map[string]any)["name"] != "Sita Rai" {
		t.Fatalf("application detail: %d %v", code, out)
	}
	if code, out := cc.call("GET", "/api/admin/applications?stage=open", ""); code != 200 || out["total"].(float64) != 1 {
		t.Fatalf("applications: %d %v", code, out)
	}

	// The student sees plain words and no staff-only fields.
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
	code, out = stu.call("GET", "/api/student/plans", "")
	if code != 200 {
		t.Fatalf("plans: %d %v", code, out)
	}
	apps, plans := out["applications"].([]any), out["plans"].([]any)
	if len(apps) != 1 || apps[0].(map[string]any)["stage"] != "Applied" || len(plans) != 1 {
		t.Fatalf("plans: %v", out)
	}
	for _, k := range []string{"notes", "budgetNpr", "priority", "dropReason", "ownerName", "ownerId"} {
		if _, leaked := plans[0].(map[string]any)[k]; leaked {
			t.Fatalf("student sees %s", k)
		}
	}
	// Updating the portal profile adds a draft for a new destination.
	if code, _ := stu.call("PUT", "/api/student/me", `{"name":"Sita Rai","phone":"9841000000","destination":"gb","studyLevel":"master","course":"Data Science"}`); code != 200 {
		t.Fatalf("profile: %d", code)
	}
	if got, _ := st.InterestsByPerson(ctx, "e:sita@example.com"); len(got) != 3 {
		t.Fatalf("after profile: %d interests", len(got))
	}

	// Bulk assign, CSV export, and services admin.
	code, out = ac.call("GET", "/api/admin/interests?status=open", "")
	ids := []string{}
	for _, it := range out["items"].([]any) {
		ids = append(ids, fmt.Sprint(it.(map[string]any)["id"]))
	}
	if code, out := ac.call("POST", "/api/admin/interests/bulk", fmt.Sprintf(`{"ids":[%s],"ownerId":%d}`, strings.Join(ids, ","), admin.ID)); code != 200 || out["updated"].(float64) != float64(len(ids)) {
		t.Fatalf("bulk: %d %v", code, out)
	}
	res, err := ac.http.Get(srv.URL + "/api/admin/interests/export")
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(res.Body)
	res.Body.Close()
	if res.StatusCode != 200 || !strings.Contains(string(body), "Sita Rai") || !strings.Contains(string(body), "Budget (NPR)") {
		t.Fatalf("export: %d %s", res.StatusCode, body)
	}
	if code, out := ac.call("POST", "/api/admin/services", `{"name":"Student Visa","category":"visa"}`); code != 400 || out["fields"].(map[string]any)["name"] == nil {
		t.Fatalf("duplicate service: %d %v", code, out)
	}
	if code, _ := ac.call("POST", "/api/admin/services", `{"name":"Air tickets","category":"other","public":false,"active":true,"sort":200}`); code != 200 {
		t.Fatalf("add service: %d", code)
	}
	if _, content := pub.call("GET", "/api/content", ""); len(content["services"].([]any)) != 10 {
		t.Fatal("hidden service is public")
	}

	// Delete person removes everything for them; only staff.manage may.
	if code, _ := cc.call("DELETE", fmt.Sprintf("/api/admin/enquiries/%d/person", first), ""); code != 403 {
		t.Fatalf("counsellor delete person: %d", code)
	}
	if code, out := ac.call("DELETE", fmt.Sprintf("/api/admin/enquiries/%d/person", first), ""); code != 200 || out["enquiries"].(float64) != 3 {
		t.Fatalf("delete person: %d %v", code, out)
	}
	if got, _ := st.InterestsByPerson(ctx, "e:sita@example.com"); len(got) != 0 {
		t.Fatalf("interests left: %d", len(got))
	}
	if code, out := ac.call("GET", "/api/admin/applications", ""); out["total"].(float64) != 0 {
		t.Fatalf("applications left: %d %v", code, out)
	}
}

func mustInterest(t *testing.T, st store.Store, id int64) store.Interest {
	t.Helper()
	i, err := st.GetInterest(context.Background(), id)
	if err != nil {
		t.Fatal(err)
	}
	return i
}

func TestIntakeMonth(t *testing.T) {
	for in, want := range map[string]string{"Feb 2027": "2027-02", "Sep 2028": "2028-09", "Not sure yet": "", "": ""} {
		if got := intakeMonth(in); got != want {
			t.Errorf("intakeMonth(%q) = %q, want %q", in, got, want)
		}
	}
}
