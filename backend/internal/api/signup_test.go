package api

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"
)

func TestNormalizePhone(t *testing.T) {
	for in, want := range map[string]string{
		"9841234567":        "+9779841234567",
		"+977 984-123-4567": "+9779841234567",
		"00977 9761234567":  "+9779761234567",
		"977-9612345678":    "+9779612345678",
		"+44 7700 900123":   "+447700900123",
		"0044 7700900123":   "+447700900123",
		"(+61) 412 345 678": "+61412345678",
	} {
		if got, ok := normalizePhone(in); !ok || got != want {
			t.Errorf("normalizePhone(%q) = %q, %v; want %q", in, got, ok, want)
		}
	}
	for _, in := range []string{"", "12345", "01-4412345", "9512345678", "984123456", "+977 01 4412345", "+977984123456", "abc", "+0123456789"} {
		if got, ok := normalizePhone(in); ok {
			t.Errorf("normalizePhone(%q) = %q, want invalid", in, got)
		}
	}
}

var linkRe = regexp.MustCompile(`/account/(verify|reset)\?token=([A-Za-z0-9_-]{43})`)

func TestStudentSignup(t *testing.T) {
	st := testDB(t)
	mail := &fakeMailer{}
	srv := httptest.NewServer(New(st, Config{PublicURL: "https://kansas.test", InternalSecret: "internal-s3cret", Mailer: mail},
		slog.New(slog.NewTextHandler(io.Discard, nil))).Handler())
	defer srv.Close()
	newClient := func() *client {
		jar, _ := cookiejar.New(nil)
		return &client{t: t, base: srv.URL, http: &http.Client{Jar: jar}}
	}
	lastLink := func(n int) (string, string) {
		t.Helper()
		waitFor(t, "email", func() bool { return mail.count() >= n })
		mail.mu.Lock()
		defer mail.mu.Unlock()
		m := linkRe.FindStringSubmatch(mail.sent[n-1].Body)
		if m == nil {
			t.Fatalf("no link in email: %s", mail.sent[n-1].Body)
		}
		return m[1], m[2]
	}
	c := newClient()

	if code, out := c.call("POST", "/api/student/signup", `{"name":"Hari","email":"hari@example","phone":"123","password":"short"}`); code != 400 || len(out["fields"].(map[string]any)) != 3 {
		t.Fatalf("bad signup: %d %v", code, out)
	}
	if code, _ := c.call("POST", "/api/student/signup", `{"name":"Hari Thapa","email":"Hari@Example.com","phone":"9801234567","password":"long enough pass"}`); code != 202 {
		t.Fatalf("signup: %d", code)
	}
	purpose, token := lastLink(1)
	if purpose != "verify" || !strings.Contains(mail.sent[0].Subject, "Confirm") || mail.sent[0].To[0] != "hari@example.com" {
		t.Fatalf("verify email: %v", mail.sent[0])
	}
	// Can't sign in before confirming; a fresh link is sent
	if code, out := c.call("POST", "/api/student/login", `{"email":"hari@example.com","password":"long enough pass"}`); code != 403 || out["unverified"] != true {
		t.Fatalf("login unverified: %d %v", code, out)
	}
	_, token2 := lastLink(2)
	if code, _ := c.call("POST", "/api/student/verify", `{"token":"`+token+`"}`); code != 400 {
		t.Fatalf("old link should be replaced: %d", code)
	}
	if code, out := c.call("POST", "/api/student/verify", `{"token":"`+token2+`"}`); code != 200 || out["student"].(map[string]any)["phone"] != "+9779801234567" {
		t.Fatalf("verify: %d %v", code, out)
	}
	if code, _ := c.call("GET", "/api/student/checklist", ""); code != 200 {
		t.Fatalf("signed in after verify: %d", code)
	}
	if code, _ := c.call("POST", "/api/student/verify", `{"token":"`+token2+`"}`); code != 400 {
		t.Fatalf("link reused: %d", code)
	}

	// Password sign-in
	c2 := newClient()
	if code, _ := c2.call("POST", "/api/student/login", `{"email":"hari@example.com","password":"wrong password!"}`); code != 401 {
		t.Fatalf("wrong password: %d", code)
	}
	if code, _ := c2.call("POST", "/api/student/login", `{"email":"HARI@example.com","password":"long enough pass"}`); code != 200 {
		t.Fatalf("login: %d", code)
	}

	// Signing up again with a taken address looks the same but emails a reset link
	before := mail.count()
	if code, _ := newClient().call("POST", "/api/student/signup", `{"name":"Someone","email":"hari@example.com","phone":"9801234567","password":"another password"}`); code != 202 {
		t.Fatalf("duplicate signup: %d", code)
	}
	if purpose, _ := lastLink(before + 1); purpose != "reset" {
		t.Fatalf("duplicate signup sent %s", purpose)
	}
	if code, _ := c2.call("POST", "/api/student/login", `{"email":"hari@example.com","password":"another password"}`); code != 401 {
		t.Fatalf("duplicate signup changed the password: %d", code)
	}

	// Password reset signs out other sessions
	if code, _ := newClient().call("POST", "/api/student/forgot", `{"email":"nobody@example.com"}`); code != 202 {
		t.Fatalf("forgot unknown: %d", code)
	}
	n := mail.count()
	if code, _ := newClient().call("POST", "/api/student/forgot", `{"email":"hari@example.com"}`); code != 202 {
		t.Fatalf("forgot: %d", code)
	}
	_, reset := lastLink(n + 1)
	c3 := newClient()
	if code, _ := c3.call("POST", "/api/student/reset", `{"token":"`+reset+`","password":"brand new password"}`); code != 200 {
		t.Fatalf("reset: %d", code)
	}
	if code, _ := c2.call("GET", "/api/student/me", ""); code != 401 {
		t.Fatalf("old session after reset: %d", code)
	}
	if code, _ := c3.call("GET", "/api/student/me", ""); code != 200 {
		t.Fatalf("new session after reset: %d", code)
	}

	// Someone signs up with another person's address but never confirms it.
	// When the real owner signs in with Google, the stranger's password is dropped.
	if code, _ := newClient().call("POST", "/api/student/signup", `{"name":"Imposter","email":"gita@example.com","phone":"9801234567","password":"imposter password"}`); code != 202 {
		t.Fatalf("imposter signup: %d", code)
	}
	req, _ := http.NewRequest("POST", srv.URL+"/api/internal/student-session", strings.NewReader(`{"email":"gita@example.com","emailVerified":true,"sub":"g-gita","name":"Gita"}`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Internal-Secret", "internal-s3cret")
	res, err := http.DefaultClient.Do(req)
	if err != nil || res.StatusCode != 200 {
		t.Fatalf("google link: %v %v", err, res.StatusCode)
	}
	res.Body.Close()
	if code, _ := newClient().call("POST", "/api/student/login", `{"email":"gita@example.com","password":"imposter password"}`); code != 401 {
		t.Fatalf("imposter password still works: %d", code)
	}
	a, _, _ := st.StudentByEmail(context.Background(), "gita@example.com")
	if !a.HasGoogle || a.HasPassword || !a.EmailVerified {
		t.Fatalf("linked account: %+v", a)
	}
}
