package api

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"testing"
)

func TestCourseFinder(t *testing.T) {
	st := testDB(t)
	ctx := context.Background()
	hash, _ := HashPassword("correct horse battery")
	if _, err := st.CreateUser(ctx, "admin@kansas.test", "Admin", hash, adminRoleID(t, st), false); err != nil {
		t.Fatal(err)
	}
	// Three courses in the shape deploy/import-ucas.sh produces.
	_, err := st.Pool().Exec(ctx, `INSERT INTO ucas_courses (id, course_id, title, application_code, study_level, academic_year,
		provider_id, provider_name, provider_town, qualification, study_mode, start_month, start_year, duration_text,
		campus, country, tariff_min, tariff_max, international, subjects, subjects_text, data) VALUES
	('a1', 'c1', 'Adult Nursing', 'B740', 'Undergraduate', 2027, 'p1', 'University of Surrey', 'Guildford', 'BSc (Hons)', 'Full-time',
	 'September', 2027, '3 years', 'Guildford', 'England', 112, 128, true, '{Nursing}', 'Nursing',
	 '{"academicEntryRequirements":[{"name":"A level","notAccepted":false,"offer":{"grades":"BBB","requirements":"Biology preferred."}},
	   {"name":"Scottish Higher","notAccepted":true,"offer":{"grades":"","requirements":""}},
	   {"name":"Access to HE Diploma","notAccepted":false,"offer":{"grades":"","requirements":""}}],"vacancies":["England","International (Non-EU)"]}'),
	('a2', 'c2', 'Mental Health Nursing', NULL, 'Undergraduate', 2027, 'p2', 'Aston University, Birmingham', 'Birmingham', 'BSc (Hons)', 'Full-time',
	 'September', 2027, '3 years', 'Birmingham', 'England', 96, 112, false, '{Nursing}', 'Nursing', '{"vacancies":["England"]}'),
	('a3', 'c3', 'Computer Science', NULL, 'Postgraduate', 2026, 'p3', 'University of Strathclyde', 'Glasgow', 'MSc', 'Full-time',
	 'September', 2026, '12 months', 'Glasgow', 'Scotland', NULL, NULL, true, '{Computing}', 'Computing', '{}')`)
	if err != nil {
		t.Fatal(err)
	}

	srv := httptest.NewServer(New(st, Config{}, slog.New(slog.NewTextHandler(io.Discard, nil))).Handler())
	defer srv.Close()
	jar, _ := cookiejar.New(nil)
	c := &client{t: t, base: srv.URL, http: &http.Client{Jar: jar}}

	// Admins only
	for _, path := range []string{"/api/admin/courses", "/api/admin/courses/filters", "/api/admin/courses/a1"} {
		if code, _ := c.call("GET", path, ""); code != 401 {
			t.Fatalf("%s without login: %d", path, code)
		}
	}
	if code, _ := c.call("POST", "/api/admin/auth/login", `{"email":"admin@kansas.test","password":"correct horse battery"}`); code != 200 {
		t.Fatal("login")
	}

	search := func(params string) (int, []string) {
		t.Helper()
		code, out := c.call("GET", "/api/admin/courses?"+params, "")
		if code != 200 {
			return code, nil
		}
		ids := []string{}
		for _, it := range out["items"].([]any) {
			ids = append(ids, it.(map[string]any)["id"].(string))
		}
		if int(out["total"].(float64)) != len(ids) {
			t.Fatalf("total %v for %v", out["total"], ids)
		}
		return code, ids
	}
	cases := []struct {
		params string
		want   []string
	}{
		{"", []string{"a1", "a3", "a2"}},                        // title order
		{"q=nursing", []string{"a1", "a2"}},                     // text search
		{"q=" + url.QueryEscape("nurse"), []string{"a1", "a2"}}, // stemming
		{"q=nursing&intl=1", []string{"a1"}},                    // international only
		{"points=100", []string{"a2"}},                          // lowest offer within the student's points
		{"level=Postgraduate", []string{"a3"}},                  // level
		{"country=Scotland", []string{"a3"}},                    // country
		{"provider=" + url.QueryEscape("University of Surrey"), []string{"a1"}},
		{"year=2026", []string{"a3"}},
		{"sort=points", []string{"a2", "a1", "a3"}},     // no points last
		{"sort=university", []string{"a2", "a3", "a1"}}, // Aston, Strathclyde, Surrey
		{"q=glasgow", []string{"a3"}},                   // university town
	}
	for _, tc := range cases {
		code, ids := search(tc.params)
		if code != 200 || len(ids) != len(tc.want) {
			t.Fatalf("%q: %d %v, want %v", tc.params, code, ids, tc.want)
		}
		for i := range ids {
			if ids[i] != tc.want[i] {
				t.Fatalf("%q: %v, want %v", tc.params, ids, tc.want)
			}
		}
	}
	for _, bad := range []string{"level=Phd", "sort=x", "points=-1", "page=0", "year=abc"} {
		if code, _ := search(bad); code != 400 {
			t.Fatalf("%q: %d", bad, code)
		}
	}
	if code, out := c.call("GET", "/api/admin/courses?page=5", ""); code != 200 || out["total"].(float64) != 3 || len(out["items"].([]any)) != 0 {
		t.Fatalf("past last page: %d %v", code, out)
	}

	code, f := c.call("GET", "/api/admin/courses/filters", "")
	if code != 200 || f["total"].(float64) != 3 || len(f["providers"].([]any)) != 3 || len(f["countries"].([]any)) != 2 {
		t.Fatalf("filters: %d %v", code, f)
	}

	code, d := c.call("GET", "/api/admin/courses/a1", "")
	entry := d["entry"].([]any)
	if code != 200 || len(entry) != 2 || entry[0].(map[string]any)["grades"] != "BBB" || entry[1].(map[string]any)["grades"] != "" ||
		len(d["notAccepted"].([]any)) != 1 || d["code"] != "B740" {
		t.Fatalf("detail: %d %v", code, d)
	}
	if code, _ := c.call("GET", "/api/admin/courses/nope", ""); code != 404 {
		t.Fatalf("missing course: %d", code)
	}

	// --- University requirements ---
	code, ul := c.call("GET", "/api/admin/universities", "")
	unis := ul["items"].([]any)
	if code != 200 || len(unis) != 3 || unis[0].(map[string]any)["name"] != "Aston University, Birmingham" ||
		unis[0].(map[string]any)["requirement"] != nil || unis[2].(map[string]any)["ugCourses"].(float64) != 1 {
		t.Fatalf("universities: %d %v", code, ul)
	}
	bad := `{"ugMinPercent":120,"ugMinGpa":4.5,"ieltsUgOverall":6.3,"ieltsUgMin":7,"feeUgMin":20000,"feeUgMax":10000,
		"ugFoundation":"maybe","nepalUrl":"javascript:alert(1)","verifiedOn":"2999-01-01"}`
	code, out := c.call("PUT", "/api/admin/universities/p1", bad)
	fields, _ := out["fields"].(map[string]any)
	for _, f := range []string{"ugMinPercent", "ugMinGpa", "ieltsUgOverall", "feeUgMax", "ugFoundation", "nepalUrl", "verifiedOn"} {
		if fields[f] == nil {
			t.Fatalf("expected error for %s: %d %v", f, code, out)
		}
	}
	if code, _ := c.call("PUT", "/api/admin/universities/nope", `{}`); code != 404 {
		t.Fatalf("unknown university: %d", code)
	}
	good := `{"partner":true,"ugMinPercent":60,"ugMinGpa":2.8,"ugFoundation":"below_min","pgMinPercent":55,"pgThreeYearOk":false,
		"ieltsUgOverall":6,"ieltsUgMin":5.5,"englishWaiver":"  NEB English B+ accepted  ","feeUgMin":19000,"feeUgMax":24000,
		"deposit":4000,"intakes":"September","nepalUrl":"https://www.surrey.ac.uk/nepal","verifiedOn":"2026-12-01",
		"providerName":"ignored, taken from the data"}`
	code, saved := c.call("PUT", "/api/admin/universities/p1", good)
	if code != 200 || saved["providerName"] != "University of Surrey" || saved["englishWaiver"] != "NEB English B+ accepted" ||
		saved["ugMinGpa"].(float64) != 2.8 || saved["pgThreeYearOk"] != false || saved["pgMinGpa"] != nil ||
		saved["verifiedOn"] != "2026-12-01" || saved["updatedBy"] != "Admin" {
		t.Fatalf("save: %d %v", code, saved)
	}
	// Saving again updates in place
	if code, again := c.call("PUT", "/api/admin/universities/p1", `{"partner":true,"ugMinPercent":65}`); code != 200 || again["ugMinPercent"].(float64) != 65 || again["deposit"] != nil {
		t.Fatalf("update: %d %v", code, again)
	}
	if code, _ := c.call("PUT", "/api/admin/universities/p3", `{"pgMinPercent":50}`); code != 200 {
		t.Fatal("save p3")
	}
	// Course finder filters
	for params, want := range map[string]int{"partner=1": 1, "saved=1": 2, "saved=1&level=Postgraduate": 1} {
		if code, ids := search(params); code != 200 || len(ids) != want {
			t.Fatalf("%s: %d %v", params, code, ids)
		}
	}
	if _, err := st.Pool().Exec(ctx, `INSERT INTO ucas_providers (provider_id, name, ucas_code, ukprn, region, website, data)
		VALUES ('p1', 'University of Surrey', 'S85', '10007160', 'South East', 'https://www.surrey.ac.uk', '{}')`); err != nil {
		t.Fatal(err)
	}
	if _, err := st.Pool().Exec(ctx, `INSERT INTO ucas_scholarships (id, provider_id, provider_name, name, nationalities, levels, value_text, amount_min, amount_max, deadline, data) VALUES
		('s1', 'p1', 'Surrey', 'International Merit', '{International}', '{Undergraduate}', '£3,000.00', 3000, 3000, '2027-05-01', '{}'),
		('s2', 'p1', 'Surrey', 'Home Bursary', '{UK}', '{Undergraduate}', '£1,000.00', 1000, 1000, NULL, '{}'),
		('s3', 'p1', 'Surrey', 'Masters Award', '{International}', '{Postgraduate}', '10% of tuition fee', NULL, NULL, NULL, '{}')`); err != nil {
		t.Fatal(err)
	}
	code, one := c.call("GET", "/api/admin/universities/p1", "")
	if sch := one["scholarships"].([]any); len(sch) != 3 || sch[0].(map[string]any)["name"] != "International Merit" || one["intlScholarships"].(float64) != 2 {
		t.Fatalf("university scholarships: %v", one)
	}
	if code, d := c.call("GET", "/api/admin/courses/a1", ""); code != 200 || len(d["scholarships"].([]any)) != 1 ||
		d["scholarships"].([]any)[0].(map[string]any)["deadline"] != "2027-05-01" {
		t.Fatalf("course scholarships: %d %v", code, d["scholarships"])
	}
	if code != 200 || one["requirement"].(map[string]any)["partner"] != true || one["courses"].(float64) != 1 ||
		one["website"] != "https://www.surrey.ac.uk" || one["ucasCode"] != "S85" || one["region"] != "South East" {
		t.Fatalf("get university: %d %v", code, one)
	}
	// A saved university that leaves the course data stays listed
	if _, err := st.Pool().Exec(ctx, `DELETE FROM ucas_courses WHERE provider_id = 'p3'`); err != nil {
		t.Fatal(err)
	}
	code, ul = c.call("GET", "/api/admin/universities", "")
	if code != 200 || len(ul["items"].([]any)) != 3 {
		t.Fatalf("after reload: %d %v", code, ul)
	}
	if code, _ := c.call("DELETE", "/api/admin/universities/p1", ""); code != 200 {
		t.Fatal("delete")
	}
	if code, _ := c.call("DELETE", "/api/admin/universities/p1", ""); code != 404 {
		t.Fatal("delete twice")
	}
}
