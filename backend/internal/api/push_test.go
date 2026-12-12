package api

import (
	"context"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"

	"github.com/rraj78502/Kansas/backend/internal/notify"
)

func TestGoogleSessionAndPush(t *testing.T) {
	st := testDB(t)
	ctx := context.Background()
	hash, _ := HashPassword("correct horse battery")
	if _, err := st.CreateUser(ctx, "admin@kansas.test", "Admin", hash, adminRoleID(t, st), false); err != nil {
		t.Fatal(err)
	}

	// Fake Google token endpoint + FCM, checking the service-account JWT signature.
	key, _ := rsa.GenerateKey(rand.Reader, 2048)
	var mu sync.Mutex
	var sentTo []string
	var lastMsg map[string]any
	google := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/token":
			r.ParseForm() //nolint:errcheck
			parts := strings.Split(r.Form.Get("assertion"), ".")
			sig, _ := base64.RawURLEncoding.DecodeString(parts[2])
			sum := sha256.Sum256([]byte(parts[0] + "." + parts[1]))
			if rsa.VerifyPKCS1v15(&key.PublicKey, crypto.SHA256, sum[:], sig) != nil {
				http.Error(w, `{"error_description":"bad sig"}`, 400)
				return
			}
			w.Write([]byte(`{"access_token":"tok123","expires_in":3600}`)) //nolint:errcheck
		case r.URL.Path == "/v1/projects/proj/messages:send":
			if r.Header.Get("Authorization") != "Bearer tok123" {
				w.WriteHeader(401)
				return
			}
			var body map[string]any
			json.NewDecoder(r.Body).Decode(&body) //nolint:errcheck
			msg := body["message"].(map[string]any)
			tok := msg["token"].(string)
			if strings.HasPrefix(tok, "dead") {
				w.WriteHeader(404)
				w.Write([]byte(`{"error":{"status":"NOT_FOUND","details":[{"errorCode":"UNREGISTERED"}]}}`)) //nolint:errcheck
				return
			}
			mu.Lock()
			sentTo = append(sentTo, tok)
			lastMsg = msg
			mu.Unlock()
			w.Write([]byte(`{"name":"projects/proj/messages/1"}`)) //nolint:errcheck
		default:
			w.WriteHeader(404)
		}
	}))
	defer google.Close()
	fcm := notify.NewFCMWithKey("proj", "svc@proj.iam.gserviceaccount.com", google.URL+"/token", key)
	fcm.Endpoint = google.URL

	srv := httptest.NewServer(New(st, Config{
		PublicURL: "https://kansas.test", Pusher: fcm, InternalSecret: "internal-s3cret",
	}, slog.New(slog.NewTextHandler(io.Discard, nil))).Handler())
	defer srv.Close()

	internal := func(secret, body string) (*http.Response, map[string]any) {
		req, _ := http.NewRequest("POST", srv.URL+"/api/internal/google-session", strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		if secret != "" {
			req.Header.Set("X-Internal-Secret", secret)
		}
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		var out map[string]any
		json.NewDecoder(res.Body).Decode(&out) //nolint:errcheck
		res.Body.Close()
		return res, out
	}

	// --- Google sign-in bridge ---
	ok := `{"email":"Admin@Kansas.test","emailVerified":true,"sub":"google-1"}`
	if res, _ := internal("", ok); res.StatusCode != 404 {
		t.Fatalf("no secret: %d", res.StatusCode)
	}
	if res, _ := internal("wrong", ok); res.StatusCode != 404 {
		t.Fatalf("wrong secret: %d", res.StatusCode)
	}
	if res, out := internal("internal-s3cret", `{"email":"someone@else.test","emailVerified":true,"sub":"g-9"}`); res.StatusCode != 403 || out["reason"] != "not-admin" {
		t.Fatalf("non-admin: %d %v", res.StatusCode, out)
	}
	if res, out := internal("internal-s3cret", `{"email":"admin@kansas.test","emailVerified":false,"sub":"google-1"}`); res.StatusCode != 403 || out["reason"] != "unverified" {
		t.Fatalf("unverified: %d %v", res.StatusCode, out)
	}
	res, _ := internal("internal-s3cret", ok)
	if res.StatusCode != 200 {
		t.Fatalf("google session: %d", res.StatusCode)
	}
	var cookie *http.Cookie
	for _, c := range res.Cookies() {
		if c.Name == sessionCookie {
			cookie = c
		}
	}
	if cookie == nil || cookie.Path != "/api/admin" || !cookie.HttpOnly {
		t.Fatalf("session cookie: %+v", cookie)
	}
	// The issued cookie works for the admin API
	jar, _ := cookiejar.New(nil)
	u, _ := url.Parse(srv.URL + "/api/admin")
	jar.SetCookies(u, []*http.Cookie{{Name: sessionCookie, Value: cookie.Value, Path: "/api/admin"}})
	c := &client{t: t, base: srv.URL, http: &http.Client{Jar: jar}}
	if code, me := c.call("GET", "/api/admin/auth/me", ""); code != 200 {
		t.Fatalf("me with google session: %d %v", code, me)
	}
	// A different Google account with the same email is refused
	if res, out := internal("internal-s3cret", `{"email":"admin@kansas.test","emailVerified":true,"sub":"google-2"}`); res.StatusCode != 403 || out["reason"] != "mismatch" {
		t.Fatalf("other google account: %d %v", res.StatusCode, out)
	}

	// --- Push ---
	pub := &client{t: t, base: srv.URL, http: &http.Client{}}
	if code, _ := c.call("POST", "/api/admin/push/send", `{"title":"Hi","body":"There"}`); code != 409 {
		t.Fatalf("send with no subscribers: %d", code)
	}
	good := "fcm-token-" + strings.Repeat("a", 40)
	dead := "dead-token-" + strings.Repeat("b", 40)
	for _, tok := range []string{good, dead, good} {
		if code, _ := pub.call("POST", "/api/push/subscribe", `{"token":"`+tok+`"}`); code != 200 {
			t.Fatalf("subscribe: %d", code)
		}
	}
	if code, _ := pub.call("POST", "/api/push/subscribe", `{"token":"<script>"}`); code != 400 {
		t.Fatalf("bad token accepted: %d", code)
	}
	_, info := c.call("GET", "/api/admin/push", "")
	if info["subscribers"].(float64) != 2 || info["configured"] != true {
		t.Fatalf("push info: %v", info)
	}
	if code, out := c.call("POST", "/api/admin/push/send", `{"title":"","body":"x","link":"javascript:alert(1)"}`); code != 400 ||
		out["fields"].(map[string]any)["title"] == nil || out["fields"].(map[string]any)["link"] == nil {
		t.Fatalf("validation: %d %v", code, out)
	}
	code, n := c.call("POST", "/api/admin/push/send", `{"title":"New intake","body":"Australia July intake is open.","link":"/abroad"}`)
	if code != 202 || n["recipients"].(float64) != 2 {
		t.Fatalf("send: %d %v", code, n)
	}
	waitFor(t, "push finished", func() bool {
		_, info := c.call("GET", "/api/admin/push", "")
		return info["items"].([]any)[0].(map[string]any)["status"] != "sending"
	})
	_, info = c.call("GET", "/api/admin/push", "")
	item := info["items"].([]any)[0].(map[string]any)
	if item["status"] != "sent" || item["delivered"].(float64) != 1 || item["failed"].(float64) != 1 || item["sentBy"] != "Admin" {
		t.Fatalf("result: %v", item)
	}
	if info["subscribers"].(float64) != 1 {
		t.Fatalf("dead token not removed: %v", info["subscribers"])
	}
	mu.Lock()
	link := lastMsg["webpush"].(map[string]any)["fcm_options"].(map[string]any)["link"]
	mu.Unlock()
	if len(sentTo) != 1 || sentTo[0] != good || link != "https://kansas.test/abroad" {
		t.Fatalf("delivery: %v link=%v", sentTo, link)
	}
	if code, _ := pub.call("POST", "/api/push/unsubscribe", `{"token":"`+good+`"}`); code != 200 {
		t.Fatal("unsubscribe")
	}
	if n, _ := st.CountPushTokens(ctx); n != 0 {
		t.Fatalf("tokens after unsubscribe: %d", n)
	}
	// Public site can't reach admin push without a session
	if code, _ := pub.call("GET", "/api/admin/push", ""); code != 401 {
		t.Fatalf("admin push unauthenticated: %d", code)
	}
}
