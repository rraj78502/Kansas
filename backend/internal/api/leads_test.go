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
)

func TestLeadsAndBlog(t *testing.T) {
	st := testDB(t)
	hash, _ := HashPassword("correct horse battery")
	if _, err := st.CreateUser(context.Background(), "admin@kansas.test", "Admin", hash, adminRoleID(t, st), false); err != nil {
		t.Fatal(err)
	}
	mail := &fakeMailer{}
	srv := httptest.NewServer(New(st, Config{UploadDir: t.TempDir(), Mailer: mail, PublicURL: "https://kansas.test"},
		slog.New(slog.NewTextHandler(io.Discard, nil))).Handler())
	defer srv.Close()
	jar, _ := cookiejar.New(nil)
	c := &client{t: t, base: srv.URL, http: &http.Client{Jar: jar}}

	// Visa eligibility check
	if code, out := c.call("POST", "/api/visa-check", `{"name":"R","phone":"123","country":"xx","refused":"maybe","englishTest":"ielts"}`); code != 400 || len(out["fields"].(map[string]any)) < 8 {
		t.Fatalf("bad visa check: %d %v", code, out)
	}
	good := `{"name":"Ram Thapa","email":"ram@example.com","phone":"9812345678","dateOfBirth":"2004-05-01",
		"qualification":"plus2","grade":"3.2 GPA","englishTest":"ielts","englishScore":"6.5","country":"uk","level":"bachelor",
		"budget":"20-35","refused":"no","intake":"6m","heardFrom":"facebook"}`
	if code, out := c.call("POST", "/api/visa-check", good); code != 201 {
		t.Fatalf("visa check: %d %v", code, out)
	}
	waitFor(t, "visa check email", func() bool { return mail.count() == 1 })
	mail.mu.Lock()
	m := mail.sent[0]
	mail.mu.Unlock()
	if m.To[0] != "info.kansasconsulting@gmail.com" || !strings.Contains(m.Subject, "eligibility") ||
		!strings.Contains(m.Body, "English test: IELTS 6.5") || !strings.Contains(m.Body, "+9779812345678") {
		t.Fatalf("email: %+v", m)
	}

	// Popup lead: email and phone only
	if code, out := c.call("POST", "/api/enquiries", `{"email":"sita@example.com","phone":"9801234567","source":"popup"}`); code != 201 {
		t.Fatalf("popup: %d %v", code, out)
	}
	if code, _ := c.call("POST", "/api/enquiries", `{"email":"sita@example.com","phone":"9801234567"}`); code != 400 {
		t.Fatalf("contact form still needs a name: %d", code)
	}

	if code, _ := c.call("POST", "/api/admin/auth/login", `{"email":"admin@kansas.test","password":"correct horse battery"}`); code != 200 {
		t.Fatal("login")
	}
	code, list := c.call("GET", "/api/admin/enquiries?source=visa-check", "")
	items := list["items"].([]any)
	if code != 200 || len(items) != 1 || len(items[0].(map[string]any)["details"].([]any)) != 10 {
		t.Fatalf("visa-check in inbox: %d %v", code, list)
	}

	// Blog
	if code, out := c.call("POST", "/api/admin/blog", `{"slug":"Bad Slug","title":"Hi","published":true,"image":"/etc/passwd"}`); code != 400 || len(out["fields"].(map[string]any)) < 4 {
		t.Fatalf("bad post: %d %v", code, out)
	}
	body := strings.Repeat("Studying abroad needs planning. ", 10)
	code, post := c.call("POST", "/api/admin/blog", `{"slug":"study-in-uk","title":"Study in the UK","body":"`+body+`","tags":["Test Tag","Visa Tips","test-tag"],"published":false}`)
	if code != 201 || post["publishedAt"] != nil || len(post["tags"].([]any)) != 2 {
		t.Fatalf("create draft: %d %v", code, post)
	}
	id := itoa(int(post["id"].(float64)))
	if code, _ := c.call("GET", "/api/blog/study-in-uk", ""); code != 404 {
		t.Fatalf("draft is public: %d", code)
	}
	code, post = c.call("PUT", "/api/admin/blog/"+id, `{"slug":"study-in-uk","title":"Study in the UK","body":"`+body+`","tags":["test-tag"],"published":true}`)
	if code != 200 || post["publishedAt"] == nil {
		t.Fatalf("publish: %d %v", code, post)
	}
	if code, out := c.call("GET", "/api/blog/study-in-uk", ""); code != 200 || out["post"].(map[string]any)["title"] != "Study in the UK" {
		t.Fatalf("public post: %d", code)
	}
	if code, out := c.call("GET", "/api/blog?tag=test-tag", ""); code != 200 || len(out["items"].([]any)) != 1 || out["items"].([]any)[0].(map[string]any)["body"] != "" {
		t.Fatalf("list by tag: %d %v", code, out)
	}
	if code, out := c.call("GET", "/api/content", ""); code != 200 || len(out["recentPosts"].([]any)) != 3 || out["recentPosts"].([]any)[0].(map[string]any)["slug"] != "study-in-uk" {
		t.Fatalf("recent posts: %v", out["recentPosts"])
	}
	if code, out := c.call("POST", "/api/admin/blog", `{"slug":"study-in-uk","title":"Duplicate post"}`); code != 400 || out["fields"].(map[string]any)["slug"] == nil {
		t.Fatalf("duplicate slug: %d", code)
	}
	if code, _ := c.call("DELETE", "/api/admin/blog/"+id, ""); code != 204 {
		t.Fatalf("delete: %d", code)
	}
	if code, _ := c.call("GET", "/api/blog/study-in-uk", ""); code != 404 {
		t.Fatalf("deleted post: %d", code)
	}
}
