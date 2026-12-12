package api

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"testing"
)

func TestRoleBasedAccess(t *testing.T) {
	st := testDB(t)
	ctx := context.Background()
	srv := httptest.NewServer(New(st, Config{}, slog.New(slog.NewTextHandler(io.Discard, nil))).Handler())
	defer srv.Close()
	login := func(email, pw string) *client {
		jar, _ := cookiejar.New(nil)
		c := &client{t: t, base: srv.URL, http: &http.Client{Jar: jar}}
		if code, out := c.call("POST", "/api/admin/auth/login", fmt.Sprintf(`{"email":%q,"password":%q}`, email, pw)); code != 200 {
			t.Fatalf("login %s: %d %v", email, code, out)
		}
		return c
	}

	// The migration seeds six roles, and existing staff keep full access.
	roles, err := st.ListRoles(ctx)
	if err != nil || len(roles) != 6 || roles[0].Name != "Admin" || !roles[0].BuiltIn {
		t.Fatalf("seeded roles: %v %v", roles, err)
	}
	roleID := map[string]int64{}
	for _, r := range roles {
		roleID[r.Name] = r.ID
	}
	hash, _ := HashPassword("correct horse battery")
	if _, err := st.CreateUser(ctx, "owner@kansas.test", "Owner", hash, roleID["Admin"], false); err != nil {
		t.Fatal(err)
	}
	admin := login("owner@kansas.test", "correct horse battery")
	code, me := admin.call("GET", "/api/admin/auth/me", "")
	if code != 200 || me["user"].(map[string]any)["role"] != "Admin" {
		t.Fatalf("me: %d %v", code, me)
	}
	var created, auditor, mgr map[string]any
	ownerID := int64(me["user"].(map[string]any)["id"].(float64))

	// Creating staff needs a role; the new account must change its password first.
	if code, out := admin.call("POST", "/api/admin/users", `{"email":"t@kansas.test","name":"Tara","password":"Teacher@6174"}`); code != 400 || out["fields"].(map[string]any)["roleId"] == nil {
		t.Fatalf("no role: %d %v", code, out)
	}
	code, created = admin.call("POST", "/api/admin/users", fmt.Sprintf(`{"email":"t@kansas.test","name":"Tara","password":"Teacher@6174","roleId":%d}`, roleID["Teacher"]))
	if code != 201 || created["role"] != "Teacher" || created["mustChangePassword"] != true {
		t.Fatalf("create teacher: %d %v", code, created)
	}
	teacher := login("t@kansas.test", "Teacher@6174")
	if code, out := teacher.call("GET", "/api/admin/ielts", ""); code != 403 || out["mustChangePassword"] != true {
		t.Fatalf("before changing password: %d %v", code, out)
	}
	if code, _ := teacher.call("GET", "/api/admin/auth/me", ""); code != 200 {
		t.Fatalf("me allowed while changing password: %d", code)
	}
	if code, _ := teacher.call("POST", "/api/admin/auth/password", `{"currentPassword":"Teacher@6174","newPassword":"Teacher@6174"}`); code != 400 {
		t.Fatalf("same password accepted: %d", code)
	}
	if code, out := teacher.call("POST", "/api/admin/auth/password", `{"currentPassword":"Teacher@6174","newPassword":"a much better passphrase"}`); code != 200 {
		t.Fatalf("change password: %d %v", code, out)
	}

	// A teacher can work on IELTS and see students, and nothing else.
	for path, want := range map[string]int{
		"/api/admin/ielts":                     200,
		"/api/admin/student-accounts":          200,
		"/api/admin/stats":                     200, // dashboard counts are for all staff
		"/api/admin/enquiries":                 403,
		"/api/admin/users":                     403,
		"/api/admin/roles":                     403,
		"/api/admin/settings":                  403,
		"/api/admin/chats":                     403,
		"/api/admin/analytics/overview?days=7": 403,
	} {
		if code, _ := teacher.call("GET", path, ""); code != want {
			t.Errorf("teacher GET %s: %d, want %d", path, code, want)
		}
	}
	// Files: teachers may list them to pick recordings (503 here only because tests have no file store).
	if code, _ := teacher.call("GET", "/api/admin/files", ""); code == 403 {
		t.Errorf("teacher list files: forbidden")
	}
	if code, _ := teacher.call("POST", "/api/admin/student-accounts/1/impersonate", `{}`); code != 403 {
		t.Errorf("teacher impersonate: %d", code)
	}
	if code, _ := teacher.call("DELETE", "/api/admin/files/abc", ""); code != 403 {
		t.Errorf("teacher delete file: %d", code)
	}

	// Roles: the Admin role is fixed; custom roles can be made, given and removed.
	if code, _ := admin.call("PUT", fmt.Sprintf("/api/admin/roles/%d", roleID["Admin"]), `{"name":"Admin","permissions":[]}`); code != 400 {
		t.Errorf("edit Admin role: %d", code)
	}
	if code, out := admin.call("POST", "/api/admin/roles", `{"name":"Auditor","permissions":["nope"]}`); code != 400 || out["fields"].(map[string]any)["permissions"] == nil {
		t.Errorf("unknown permission: %d %v", code, out)
	}
	code, auditor = admin.call("POST", "/api/admin/roles", `{"name":"Auditor","description":"Reads enquiries","permissions":["enquiries.manage","enquiries.manage"]}`)
	if code != 200 || len(auditor["permissions"].([]any)) != 1 {
		t.Fatalf("create role: %d %v", code, auditor)
	}
	aid := int64(auditor["id"].(float64))
	tid := int64(created["id"].(float64))
	if code, out := admin.call("PUT", fmt.Sprintf("/api/admin/users/%d/role", tid), fmt.Sprintf(`{"roleId":%d}`, aid)); code != 200 || out["role"] != "Auditor" {
		t.Fatalf("change role: %d %v", code, out)
	}
	// Permissions follow the role straight away, without signing in again.
	if code, _ := teacher.call("GET", "/api/admin/enquiries", ""); code != 200 {
		t.Errorf("after role change, enquiries: %d", code)
	}
	if code, _ := teacher.call("GET", "/api/admin/ielts", ""); code != 403 {
		t.Errorf("after role change, ielts: %d", code)
	}
	if code, _ := admin.call("DELETE", fmt.Sprintf("/api/admin/roles/%d", aid), ""); code != 400 {
		t.Errorf("delete role in use: %d", code)
	}
	if code, _ := admin.call("PUT", fmt.Sprintf("/api/admin/users/%d/role", ownerID), fmt.Sprintf(`{"roleId":%d}`, aid)); code != 400 {
		t.Errorf("change own role: %d", code)
	}

	// Safety: the last account that can manage staff can't be removed.
	if code, _ := admin.call("DELETE", fmt.Sprintf("/api/admin/users/%d", tid), ""); code != 200 {
		t.Errorf("delete auditor: %d", code)
	}
	if code, _ := admin.call("DELETE", fmt.Sprintf("/api/admin/roles/%d", aid), ""); code != 200 {
		t.Errorf("delete unused role: %d", code)
	}

	// A password set by another admin has to be changed at next sign-in.
	code, mgr = admin.call("POST", "/api/admin/users", fmt.Sprintf(`{"email":"m@kansas.test","name":"Maya","password":"Manager@6174","roleId":%d}`, roleID["Manager"]))
	if code != 201 {
		t.Fatalf("create manager: %d %v", code, mgr)
	}
	manager := login("m@kansas.test", "Manager@6174")
	manager.call("POST", "/api/admin/auth/password", `{"currentPassword":"Manager@6174","newPassword":"another good passphrase"}`)
	if code, _ := manager.call("GET", "/api/admin/enquiries", ""); code != 200 {
		t.Errorf("manager enquiries: %d", code)
	}
	if code, _ := manager.call("GET", "/api/admin/users", ""); code != 403 {
		t.Errorf("manager staff list: %d", code)
	}
	mid := int64(mgr["id"].(float64))
	if code, _ := admin.call("POST", fmt.Sprintf("/api/admin/users/%d/password", mid), `{"password":"Temporary@6174"}`); code != 200 {
		t.Fatalf("reset manager password: %d", code)
	}
	manager = login("m@kansas.test", "Temporary@6174")
	if code, out := manager.call("GET", "/api/admin/enquiries", ""); code != 403 || out["mustChangePassword"] != true {
		t.Errorf("after reset: %d %v", code, out)
	}
}
