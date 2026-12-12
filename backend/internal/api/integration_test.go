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
	"os"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/rraj78502/Kansas/backend/internal/store"
)

// These tests run against a real, throwaway PostgreSQL database.
// Set TEST_DATABASE_URL to run them; every table in it is dropped first.
func testDB(t *testing.T) *store.Postgres {
	t.Helper()
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL not set")
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	if _, err := pool.Exec(ctx, `DROP SCHEMA public CASCADE; CREATE SCHEMA public;`); err != nil {
		t.Fatal(err)
	}
	if err := store.Migrate(ctx, pool); err != nil {
		t.Fatal(err)
	}
	return store.NewPostgres(pool)
}

type client struct {
	t    *testing.T
	base string
	http *http.Client
}

func (c *client) call(method, path, body string) (int, map[string]any) {
	c.t.Helper()
	req, _ := http.NewRequest(method, c.base+path, strings.NewReader(body))
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	res, err := c.http.Do(req)
	if err != nil {
		c.t.Fatal(err)
	}
	defer res.Body.Close()
	raw, _ := io.ReadAll(res.Body)
	var out map[string]any
	json.Unmarshal(raw, &out) //nolint:errcheck
	return res.StatusCode, out
}

func TestAdminFlow(t *testing.T) {
	st := testDB(t)
	ctx := context.Background()
	hash, _ := HashPassword("correct horse battery")
	if _, err := st.CreateUser(ctx, "admin@kansas.test", "Admin", hash, adminRoleID(t, st), false); err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(New(st, Config{}, slog.New(slog.NewTextHandler(io.Discard, nil))).Handler())
	defer srv.Close()
	jar, _ := cookiejar.New(nil)
	c := &client{t: t, base: srv.URL, http: &http.Client{Jar: jar}}

	// Public submissions
	for _, body := range []string{
		`{"name":"Taniya Gautam","email":"t@example.com","phone":"9800000001","country":"United Kingdom","source":"contact"}`,
		`{"name":"Urmila Ghimire","email":"u@example.com","phone":"9800000002","visaType":"Student Visa","country":"Canada","source":"visa"}`,
	} {
		if code, _ := c.call("POST", "/api/enquiries", body); code != 201 {
			t.Fatalf("enquiry: %d", code)
		}
	}
	c.call("POST", "/api/newsletter", `{"email":"news@example.com"}`)

	// Login
	if code, _ := c.call("POST", "/api/admin/auth/login", `{"email":"admin@kansas.test","password":"wrong password"}`); code != 401 {
		t.Fatalf("bad password: %d", code)
	}
	if code, _ := c.call("POST", "/api/admin/auth/login", `{"email":"ADMIN@kansas.test","password":"correct horse battery"}`); code != 200 {
		t.Fatalf("login: %d", code)
	}
	if code, body := c.call("GET", "/api/admin/auth/me", ""); code != 200 || body["user"].(map[string]any)["email"] != "admin@kansas.test" {
		t.Fatalf("me: %d %v", code, body)
	}

	// Stats
	code, stats := c.call("GET", "/api/admin/stats", "")
	if code != 200 || stats["totalEnquiries"].(float64) != 2 || stats["newEnquiries"].(float64) != 2 || len(stats["daily"].([]any)) != 30 {
		t.Fatalf("stats: %d %v", code, stats)
	}

	// List, filter, search
	_, list := c.call("GET", "/api/admin/enquiries?source=visa", "")
	if list["total"].(float64) != 1 {
		t.Fatalf("filter by source: %v", list)
	}
	_, list = c.call("GET", "/api/admin/enquiries?q=taniya", "")
	if list["total"].(float64) != 1 {
		t.Fatalf("search: %v", list)
	}
	_, list = c.call("GET", "/api/admin/enquiries?q=%25", "")
	if list["total"].(float64) != 0 {
		t.Fatalf("search for a literal %% should match nothing: %v", list)
	}
	_, list = c.call("GET", "/api/admin/enquiries", "")
	first := list["items"].([]any)[0].(map[string]any)
	path := "/api/admin/enquiries/" + jsonNum(first["id"])

	// Update status and notes
	code, updated := c.call("PATCH", path, `{"status":"contacted","notes":"Called, sending checklist"}`)
	if code != 200 || updated["status"] != "contacted" || updated["notes"] != "Called, sending checklist" {
		t.Fatalf("update: %d %v", code, updated)
	}
	if code, _ := c.call("PATCH", path, `{"status":"bogus"}`); code != 400 {
		t.Fatalf("bad status: %d", code)
	}
	_, list = c.call("GET", "/api/admin/enquiries?status=new", "")
	if list["total"].(float64) != 1 {
		t.Fatalf("status filter after update: %v", list)
	}

	// CSV export
	res, err := c.http.Get(srv.URL + "/api/admin/enquiries/export")
	if err != nil {
		t.Fatal(err)
	}
	csvBody, _ := io.ReadAll(res.Body)
	res.Body.Close()
	if !strings.Contains(string(csvBody), "Taniya Gautam") || !strings.HasPrefix(res.Header.Get("Content-Type"), "text/csv") {
		t.Fatalf("export: %s", csvBody)
	}

	// Subscribers
	_, subs := c.call("GET", "/api/admin/subscribers", "")
	if subs["total"].(float64) != 1 {
		t.Fatalf("subscribers: %v", subs)
	}

	// Users: create, can't delete self, delete other
	code, created := c.call("POST", "/api/admin/users", fmt.Sprintf(`{"email":"staff@kansas.test","name":"Staff","password":"another long password","roleId":%d}`, adminRoleID(t, st)))
	if code != 201 {
		t.Fatalf("create user: %d %v", code, created)
	}
	if _, ok := created["passwordHash"]; ok {
		t.Fatal("password hash leaked in response")
	}
	if code, _ := c.call("POST", "/api/admin/users", fmt.Sprintf(`{"email":"staff@kansas.test","name":"Dup","password":"another long password","roleId":%d}`, adminRoleID(t, st))); code != 400 {
		t.Fatalf("duplicate user: %d", code)
	}
	_, me := c.call("GET", "/api/admin/auth/me", "")
	if code, _ := c.call("DELETE", "/api/admin/users/"+jsonNum(me["user"].(map[string]any)["id"]), ""); code != 400 {
		t.Fatalf("delete self: %d", code)
	}
	// Set another admin's password: too short, own account, then it works
	staffPw := "/api/admin/users/" + jsonNum(created["id"]) + "/password"
	if code, out := c.call("POST", staffPw, `{"password":"short"}`); code != 400 || out["fields"] == nil {
		t.Fatalf("short admin password: %d %v", code, out)
	}
	if code, _ := c.call("POST", "/api/admin/users/"+jsonNum(me["user"].(map[string]any)["id"])+"/password", `{"password":"a very long password"}`); code != 400 {
		t.Fatalf("set own password via users: %d", code)
	}
	if code, _ := c.call("POST", "/api/admin/users/999999/password", `{"password":"a very long password"}`); code != 404 {
		t.Fatalf("set password unknown admin: %d", code)
	}
	if code, _ := c.call("POST", staffPw, `{"password":"staff new password"}`); code != 200 {
		t.Fatalf("set admin password: %d", code)
	}
	sjar, _ := cookiejar.New(nil)
	staff := &client{t: t, base: c.base, http: &http.Client{Jar: sjar}}
	if code, _ := staff.call("POST", "/api/admin/auth/login", `{"email":"staff@kansas.test","password":"another long password"}`); code != 401 {
		t.Fatalf("old staff password still works: %d", code)
	}
	if code, _ := staff.call("POST", "/api/admin/auth/login", `{"email":"staff@kansas.test","password":"staff new password"}`); code != 200 {
		t.Fatalf("new staff password: %d", code)
	}
	if code, _ := c.call("DELETE", "/api/admin/users/"+jsonNum(created["id"]), ""); code != 200 {
		t.Fatalf("delete other: %d", code)
	}

	// Change password, then old password stops working
	if code, _ := c.call("POST", "/api/admin/auth/password", `{"currentPassword":"nope","newPassword":"brand new password 1"}`); code != 400 {
		t.Fatalf("wrong current password: %d", code)
	}
	if code, _ := c.call("POST", "/api/admin/auth/password", `{"currentPassword":"correct horse battery","newPassword":"brand new password 1"}`); code != 200 {
		t.Fatalf("change password: %d", code)
	}

	// Delete enquiry
	if code, _ := c.call("DELETE", path, ""); code != 200 {
		t.Fatalf("delete enquiry: %d", code)
	}
	if code, _ := c.call("GET", path, ""); code != 404 {
		t.Fatalf("deleted enquiry still there: %d", code)
	}

	// Logout ends the session
	c.call("POST", "/api/admin/auth/logout", `{}`)
	if code, _ := c.call("GET", "/api/admin/stats", ""); code != 401 {
		t.Fatalf("after logout: %d", code)
	}
	if code, _ := c.call("POST", "/api/admin/auth/login", `{"email":"admin@kansas.test","password":"correct horse battery"}`); code != 401 {
		t.Fatalf("old password still works: %d", code)
	}
}

func jsonNum(v any) string {
	b, _ := json.Marshal(v)
	return string(b)
}

// adminRoleID is the built-in full-access role that migration 020 creates.
func adminRoleID(t testing.TB, st *store.Postgres) int64 {
	t.Helper()
	r, err := st.GetRoleByName(context.Background(), "Admin")
	if err != nil {
		t.Fatalf("Admin role: %v", err)
	}
	return r.ID
}
