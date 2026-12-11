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
	if _, err := st.CreateUser(ctx, "admin@kansas.test", "Admin", hash); err != nil {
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
}
