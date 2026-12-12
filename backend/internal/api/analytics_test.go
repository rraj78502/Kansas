package api

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestDeviceAndPaths(t *testing.T) {
	for ua, want := range map[string]string{
		"Mozilla/5.0 (iPhone; CPU iPhone OS 17_0 like Mac OS X) Mobile/15E148":              "mobile",
		"Mozilla/5.0 (Linux; Android 14; SM-S918B) AppleWebKit/537.36 Mobile Safari/537.36": "mobile",
		"Mozilla/5.0 (Linux; Android 13; SM-X700) AppleWebKit/537.36 Safari/537.36":         "tablet",
		"Mozilla/5.0 (iPad; CPU OS 16_0 like Mac OS X)":                                     "tablet",
		"Mozilla/5.0 (Windows NT 10.0; Win64; x64) Chrome/120.0":                            "desktop",
	} {
		if got := deviceType(ua); got != want {
			t.Errorf("%s: got %s, want %s", ua, got, want)
		}
	}
	for in, want := range map[string]string{"/": "/", "/blog/": "/blog", "/account/reset?token=abc": "/account/reset", "/admin": "", "/admin/x": "", "//evil.com": "", "blog": "", "/api/track": ""} {
		got, ok := cleanPage(in)
		if (want == "") == ok || got != want {
			t.Errorf("cleanPage(%q) = %q %v", in, got, ok)
		}
	}
}

func TestAnalytics(t *testing.T) {
	st := testDB(t)
	ctx := context.Background()
	hash, _ := HashPassword("correct horse battery")
	if _, err := st.CreateUser(ctx, "admin@kansas.test", "Admin", hash, adminRoleID(t, st), false); err != nil {
		t.Fatal(err)
	}
	var asked []string
	geo := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		json.NewDecoder(r.Body).Decode(&asked) //nolint:errcheck
		out := []map[string]any{}
		for _, ip := range asked {
			if ip == "8.8.8.8" {
				out = append(out, map[string]any{"status": "success", "countryCode": "GB", "city": "London", "lat": 51.5, "lon": -0.12, "query": ip})
			} else {
				out = append(out, map[string]any{"status": "fail", "query": ip})
			}
		}
		json.NewEncoder(w).Encode(out) //nolint:errcheck
	}))
	defer geo.Close()
	api := New(st, Config{TrustProxy: true, GeoIPURL: geo.URL}, slog.New(slog.NewTextHandler(io.Discard, nil)))
	srv := httptest.NewServer(api.Handler())
	defer srv.Close()

	const chrome = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 Chrome/120.0 Safari/537.36"
	const iphone = "Mozilla/5.0 (iPhone; CPU iPhone OS 17_0 like Mac OS X) Mobile/15E148 Safari/604.1"
	track := func(body string, h map[string]string) int {
		t.Helper()
		req, _ := http.NewRequest("POST", srv.URL+"/api/track", strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("User-Agent", chrome)
		for k, v := range h {
			req.Header.Set(k, v)
		}
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		res.Body.Close()
		return res.StatusCode
	}
	viaCF := map[string]string{"X-Forwarded-For": "162.158.1.1", "CF-Connecting-IP": "8.8.8.8", "CF-IPCountry": "GB"}

	if code := track(`{"path":"/","entry":true,"referrer":"https://www.google.com/search?q=study+uk"}`, viaCF); code != 204 {
		t.Fatalf("track: %d", code)
	}
	track(`{"path":"/","entry":true}`, viaCF)  // same page within the hour: not logged again
	track(`{"path":"/visa-check?x=1"}`, viaCF) // query dropped
	track(`{"path":"/blog"}`, map[string]string{"X-Forwarded-For": "162.158.1.1", "CF-Connecting-IP": "8.8.8.8", "DNT": "1"})
	track(`{"path":"/blog"}`, map[string]string{"X-Forwarded-For": "162.158.1.1", "CF-Connecting-IP": "8.8.8.8", "User-Agent": "Googlebot/2.1"})
	if code := track(`{"path":"/admin/enquiries"}`, viaCF); code != 400 {
		t.Fatalf("admin page logged: %d", code)
	}
	// Not from Cloudflare: its headers are ignored, so they can't be spoofed.
	track(`{"path":"/about","entry":true,"referrer":"`+srv.URL+`/contact"}`, map[string]string{
		"X-Forwarded-For": "1.2.3.4", "CF-Connecting-IP": "8.8.8.8", "CF-IPCountry": "US", "User-Agent": iphone})
	// Cloudflare location headers: known straight away, no IP kept.
	track(`{"path":"/","entry":true,"referrer":"https://m.facebook.com/"}`, map[string]string{
		"X-Forwarded-For": "162.158.1.1", "CF-Connecting-IP": "27.34.0.1", "CF-IPCountry": "NP",
		"CF-IPCity": "Bhaktapur", "CF-IPLatitude": "27.67", "CF-IPLongitude": "85.43"})

	var pending int
	st.Pool().QueryRow(ctx, `SELECT count(*) FROM visitor_logs WHERE ip IS NOT NULL`).Scan(&pending) //nolint:errcheck
	if pending != 3 {                                                                                // 8.8.8.8 twice, 1.2.3.4 once
		t.Fatalf("raw IPs before lookup: %d", pending)
	}
	api.resolveLocations(ctx)
	if len(asked) != 2 {
		t.Fatalf("looked up %v", asked)
	}
	st.Pool().QueryRow(ctx, `SELECT count(*) FROM visitor_logs WHERE ip IS NOT NULL`).Scan(&pending) //nolint:errcheck
	if pending != 0 {
		t.Fatalf("raw IPs kept after lookup: %d", pending)
	}
	// A returning visitor reuses the known location without keeping the IP.
	track(`{"path":"/blog"}`, viaCF)
	var city string
	st.Pool().QueryRow(ctx, `SELECT city FROM visitor_logs WHERE page_url = '/blog' AND ip IS NULL`).Scan(&city) //nolint:errcheck
	if city != "London" {
		t.Fatalf("returning visitor city %q", city)
	}

	jar, _ := cookiejar.New(nil)
	c := &client{t: t, base: srv.URL, http: &http.Client{Jar: jar}}
	if code, _ := c.call("GET", "/api/admin/analytics/overview", ""); code != 401 {
		t.Fatalf("overview without login: %d", code)
	}
	if code, _ := c.call("POST", "/api/admin/auth/login", `{"email":"admin@kansas.test","password":"correct horse battery"}`); code != 200 {
		t.Fatal("login")
	}
	code, out := c.call("GET", "/api/admin/analytics/overview", "")
	o := out["overview"].(map[string]any)
	today := o["today"].(map[string]any)
	if code != 200 || today["visits"] != 5.0 || today["visitors"] != 3.0 || out["online"] != 3.0 ||
		o["topPage"].(map[string]any)["label"] != "/" || o["topReferrer"].(map[string]any)["label"] == "" {
		t.Fatalf("overview: %d %v", code, out)
	}
	_, out = c.call("GET", "/api/admin/analytics/referrers?period=today", "")
	refs := map[string]float64{}
	for _, r := range out["items"].([]any) {
		m := r.(map[string]any)
		refs[m["label"].(string)] = m["visitors"].(float64)
	}
	if refs["google.com"] != 1 || refs["facebook.com"] != 0 && refs["m.facebook.com"] != 1 || refs[""] != 1 {
		t.Fatalf("referrers: %v", refs)
	}
	_, out = c.call("GET", "/api/admin/analytics/map?period=week", "")
	if items := out["items"].([]any); len(items) != 2 {
		t.Fatalf("map: %v", out)
	}
	_, out = c.call("GET", "/api/admin/analytics/visitors?period=all", "")
	if items := out["items"].([]any); len(items) != 3 { // London, Bhaktapur, unknown
		t.Fatalf("locations: %v", out)
	}
	_, out = c.call("GET", "/api/admin/analytics/devices?period=month", "")
	if items := out["items"].([]any); len(items) != 2 {
		t.Fatalf("devices: %v", out)
	}
	_, out = c.call("GET", "/api/admin/analytics/pages?period=today", "")
	if items := out["items"].([]any); len(items) != 4 || items[0].(map[string]any)["label"] != "/" {
		t.Fatalf("pages: %v", out)
	}
	if code, _ := c.call("GET", "/api/admin/analytics/pages?period=year", ""); code != 400 {
		t.Fatalf("bad period: %d", code)
	}
	_, out = c.call("GET", "/api/admin/analytics/realtime", "")
	if out["online"] != 3.0 {
		t.Fatalf("realtime: %v", out)
	}

	// With lookups off the raw IP is never stored.
	noGeo := httptest.NewServer(New(st, Config{TrustProxy: true}, slog.New(slog.NewTextHandler(io.Discard, nil))).Handler())
	defer noGeo.Close()
	req, _ := http.NewRequest("POST", noGeo.URL+"/api/track", strings.NewReader(`{"path":"/no-geo"}`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", chrome)
	req.Header.Set("X-Forwarded-For", "162.158.1.1")
	req.Header.Set("CF-Connecting-IP", "9.9.9.9")
	req.Header.Set("CF-IPCountry", "DE")
	if res, err := http.DefaultClient.Do(req); err != nil || res.StatusCode != 204 {
		t.Fatalf("track without lookups: %v", err)
	}
	var rawIP *string
	var country string
	st.Pool().QueryRow(ctx, `SELECT ip, country FROM visitor_logs WHERE page_url = '/no-geo'`).Scan(&rawIP, &country) //nolint:errcheck
	if rawIP != nil || country != "DE" {
		t.Fatalf("no-lookup visit: ip %v country %q", rawIP, country)
	}

	future := time.Now().Add(time.Hour)
	if n, err := st.PurgeVisits(ctx, future, future); err != nil || n != 6 {
		t.Fatalf("purge: %d %v", n, err)
	}
}
