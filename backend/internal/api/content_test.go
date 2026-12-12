package api

import (
	"bytes"
	"context"
	"encoding/json"
	"image"
	"image/png"
	"io"
	"log/slog"
	"mime/multipart"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/rraj78502/Kansas/backend/internal/content"
	"github.com/rraj78502/Kansas/backend/internal/notify"
)

type fakeMailer struct {
	mu   sync.Mutex
	sent []notify.Message
}

func (m *fakeMailer) Configured() bool { return true }
func (m *fakeMailer) Send(_ context.Context, msg notify.Message) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.sent = append(m.sent, msg)
	return nil
}
func (m *fakeMailer) count() int {
	m.mu.Lock()
	defer m.mu.Unlock()
	return len(m.sent)
}

func waitFor(t *testing.T, what string, cond func() bool) {
	t.Helper()
	for i := 0; i < 100; i++ {
		if cond() {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for %s", what)
}

func TestSettingsValidation(t *testing.T) {
	s := content.Defaults()
	s.Company.Email = "not-an-email"
	s.Social.Facebook = "javascript:alert(1)"
	s.Payments = []string{"Paypal"}
	s.Notifications.EnquiryEmails = "a@b.co, nope"
	errs := s.Validate()
	for _, k := range []string{"company.email", "social.facebook", "payments", "notifications.enquiryEmails"} {
		if errs[k] == "" {
			t.Errorf("expected error for %s, got %v", k, errs)
		}
	}
	if errs := content.Defaults(); len(errs.Validate()) != 0 {
		t.Errorf("defaults should be valid: %v", errs.Validate())
	}
}

func TestContentAdmin(t *testing.T) {
	st := testDB(t)
	ctx := context.Background()
	hash, _ := HashPassword("correct horse battery")
	if _, err := st.CreateUser(ctx, "admin@kansas.test", "Admin", hash, adminRoleID(t, st), false); err != nil {
		t.Fatal(err)
	}

	var revalMu sync.Mutex
	revalCount := 0
	next := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Revalidate-Secret") != "s3cret" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		revalMu.Lock()
		revalCount++
		revalMu.Unlock()
	}))
	defer next.Close()

	mailer := &fakeMailer{}
	srv := httptest.NewServer(New(st, Config{
		UploadDir: t.TempDir(), RevalidateURL: next.URL, RevalidateSecret: "s3cret", Mailer: mailer, PublicURL: "https://kansas.test",
	}, slog.New(slog.NewTextHandler(io.Discard, nil))).Handler())
	defer srv.Close()
	jar, _ := cookiejar.New(nil)
	c := &client{t: t, base: srv.URL, http: &http.Client{Jar: jar}}
	if code, _ := c.call("POST", "/api/admin/auth/login", `{"email":"admin@kansas.test","password":"correct horse battery"}`); code != 200 {
		t.Fatalf("login: %d", code)
	}

	// Defaults are served before anything is saved; seeded students and pages exist.
	code, pub := c.call("GET", "/api/content", "")
	if code != 200 || pub["settings"].(map[string]any)["company"].(map[string]any)["email"] != "info.kansasconsulting@gmail.com" {
		t.Fatalf("public content: %d %v", code, pub)
	}
	if n := len(pub["students"].([]any)); n != 12 {
		t.Fatalf("seeded students = %d, want 12", n)
	}
	if n := len(pub["pages"].([]any)); n != 0 {
		t.Fatalf("draft pages should not be public, got %d", n)
	}

	// Save settings
	_, got := c.call("GET", "/api/admin/settings", "")
	settings := got["settings"].(map[string]any)
	settings["company"].(map[string]any)["phone"] = "+977 1-6630000"
	settings["social"].(map[string]any)["facebook"] = "https://facebook.com/kansas"
	settings["notifications"].(map[string]any)["enquiryEmails"] = "office@kansas.test, boss@kansas.test"
	body, _ := json.Marshal(settings)
	if code, res := c.call("PUT", "/api/admin/settings", string(body)); code != 200 {
		t.Fatalf("save settings: %d %v", code, res)
	}
	bad := strings.Replace(string(body), "https://facebook.com/kansas", "javascript:alert(1)", 1)
	if code, _ := c.call("PUT", "/api/admin/settings", bad); code != 400 {
		t.Fatalf("invalid link accepted: %d", code)
	}
	_, pub = c.call("GET", "/api/content", "")
	ps := pub["settings"].(map[string]any)
	if ps["company"].(map[string]any)["phone"] != "+977 1-6630000" {
		t.Fatalf("saved phone not public: %v", ps["company"])
	}
	if ps["notifications"].(map[string]any)["enquiryEmails"] != "" {
		t.Fatal("notification addresses leaked in public content")
	}

	// Enquiry triggers an email to both recipients with Reply-To the student
	c.call("POST", "/api/enquiries", `{"name":"Ram Thapa","email":"ram@example.com","phone":"9800000000","source":"contact"}`)
	waitFor(t, "notification email", func() bool { return mailer.count() == 1 })
	msg := mailer.sent[0]
	if len(msg.To) != 2 || msg.ReplyTo != "ram@example.com" || !strings.Contains(msg.Body, "https://kansas.test/admin/enquiries/") {
		t.Fatalf("email: %+v", msg)
	}

	// Upload a photo (multipart needs the custom header)
	img := image.NewRGBA(image.Rect(0, 0, 200, 200))
	var pngBuf bytes.Buffer
	png.Encode(&pngBuf, img) //nolint:errcheck
	upload := func(withHeader bool, data []byte) (int, map[string]any) {
		var b bytes.Buffer
		mw := multipart.NewWriter(&b)
		fw, _ := mw.CreateFormFile("file", "photo.png")
		fw.Write(data) //nolint:errcheck
		mw.Close()
		req, _ := http.NewRequest("POST", srv.URL+"/api/admin/uploads", &b)
		req.Header.Set("Content-Type", mw.FormDataContentType())
		if withHeader {
			req.Header.Set("X-Requested-With", "kansas-admin")
		}
		res, err := c.http.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		var out map[string]any
		json.NewDecoder(res.Body).Decode(&out) //nolint:errcheck
		return res.StatusCode, out
	}
	if code, _ := upload(false, pngBuf.Bytes()); code != 415 {
		t.Fatalf("upload without header: %d, want 415", code)
	}
	if code, _ := upload(true, []byte("<svg onload=alert(1)>")); code != 400 {
		t.Fatalf("non-image upload: %d, want 400", code)
	}
	code, up := upload(true, pngBuf.Bytes())
	if code != 201 {
		t.Fatalf("upload: %d %v", code, up)
	}
	photo := up["url"].(string)
	res, _ := http.Get(srv.URL + photo)
	if res.StatusCode != 200 || res.Header.Get("Content-Type") != "image/png" {
		t.Fatalf("serve upload: %d %s", res.StatusCode, res.Header.Get("Content-Type"))
	}
	res.Body.Close()

	// Students: create, validate, hide, reorder, delete
	code, created := c.call("POST", "/api/admin/students", `{"name":"Sita Sharma","country":"au","course":"Nursing","photo":"`+photo+`","published":true}`)
	if code != 201 {
		t.Fatalf("create student: %d %v", code, created)
	}
	sid := jsonNum(created["id"])
	if code, _ := c.call("POST", "/api/admin/students", `{"name":"X","country":"zz","photo":"https://evil.example/x.jpg","published":true}`); code != 400 {
		t.Fatalf("invalid student accepted: %d", code)
	}
	if code, _ := c.call("PUT", "/api/admin/students/"+sid, `{"name":"Sita Sharma","country":"au","course":"Nursing","photo":"`+photo+`","published":false}`); code != 200 {
		t.Fatalf("hide student: %d", code)
	}
	_, pub = c.call("GET", "/api/content", "")
	if n := len(pub["students"].([]any)); n != 12 {
		t.Fatalf("hidden student is public: %d", n)
	}
	_, all := c.call("GET", "/api/admin/students", "")
	items := all["items"].([]any)
	last := jsonNum(items[len(items)-1].(map[string]any)["id"])
	first := jsonNum(items[0].(map[string]any)["id"])
	if code, _ := c.call("POST", "/api/admin/students/reorder", `{"ids":[`+last+`,`+first+`]}`); code != 200 {
		t.Fatalf("reorder: %d", code)
	}
	_, all = c.call("GET", "/api/admin/students", "")
	if jsonNum(all["items"].([]any)[0].(map[string]any)["id"]) != last {
		t.Fatal("reorder didn't move the student to the top")
	}
	if code, _ := c.call("DELETE", "/api/admin/students/"+sid, ""); code != 200 {
		t.Fatalf("delete student: %d", code)
	}
	res, _ = http.Get(srv.URL + photo)
	res.Body.Close()
	if res.StatusCode != 404 {
		t.Fatalf("photo of deleted student still served: %d", res.StatusCode)
	}

	// Pages: can't publish empty, publish with body, then it's public
	if code, _ := c.call("PUT", "/api/admin/pages/faq", `{"title":"Help & FAQ","body":"","published":true}`); code != 400 {
		t.Fatalf("publish empty page: %d", code)
	}
	if code, _ := c.call("GET", "/api/pages/faq", ""); code != 404 {
		t.Fatalf("draft page visible: %d", code)
	}
	if code, _ := c.call("PUT", "/api/admin/pages/faq", `{"title":"Help & FAQ","body":"## How long does a visa take?\nUsually 4–8 weeks.","published":true}`); code != 200 {
		t.Fatalf("publish page: %d", code)
	}
	if code, p := c.call("GET", "/api/pages/faq", ""); code != 200 || !strings.Contains(p["body"].(string), "4–8 weeks") {
		t.Fatalf("published page: %d %v", code, p)
	}
	_, pub = c.call("GET", "/api/content", "")
	if n := len(pub["pages"].([]any)); n != 1 {
		t.Fatalf("published pages in content = %d, want 1", n)
	}

	// Every content change asked the website to refresh
	waitFor(t, "revalidation calls", func() bool { revalMu.Lock(); defer revalMu.Unlock(); return revalCount >= 6 })
}
