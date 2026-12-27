package api

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/rraj78502/Kansas/backend/internal/store"
)

// Cloudflare's published ranges (https://www.cloudflare.com/ips/). Its
// CF-Connecting-IP and location headers are only believed when the request
// really came through one of these.
var cloudflareNets = func() []*net.IPNet {
	var out []*net.IPNet
	for _, c := range []string{
		"173.245.48.0/20", "103.21.244.0/22", "103.22.200.0/22", "103.31.4.0/22", "141.101.64.0/18",
		"108.162.192.0/18", "190.93.240.0/20", "188.114.96.0/20", "197.234.240.0/22", "198.41.128.0/17",
		"162.158.0.0/15", "104.16.0.0/13", "104.24.0.0/14", "172.64.0.0/13", "131.0.72.0/22",
		"2400:cb00::/32", "2606:4700::/32", "2803:f800::/32", "2405:b500::/32", "2405:8100::/32",
		"2a06:98c0::/29", "2c0f:f248::/32",
	} {
		_, n, _ := net.ParseCIDR(c)
		out = append(out, n)
	}
	return out
}()

func (s *Server) fromCloudflare(r *http.Request) bool {
	ip := net.ParseIP(s.peerIP(r))
	if ip == nil {
		return false
	}
	for _, n := range cloudflareNets {
		if n.Contains(ip) {
			return true
		}
	}
	return false
}

const onlineWindow = 5 * time.Minute

type analytics struct {
	keyMu sync.Mutex
	key   []byte

	mu     sync.Mutex
	online map[string]onlineVisitor // by visitor hash
}

type onlineVisitor struct {
	page    string
	country string
	seen    time.Time
}

func (s *Server) visitorHash(r *http.Request, ip string) (string, error) {
	a := s.analytics
	a.keyMu.Lock()
	defer a.keyMu.Unlock()
	if a.key == nil {
		key, err := s.store.AnalyticsKey(r.Context())
		if err != nil {
			return "", err
		}
		a.key = key
	}
	m := hmac.New(sha256.New, a.key)
	m.Write([]byte(ip))
	return hex.EncodeToString(m.Sum(nil))[:32], nil
}

var (
	botRe = regexp.MustCompile(`(?i)bot|crawl|spider|slurp|headless|lighthouse|pagespeed|preview|facebookexternalhit|curl|wget|python|go-http|java/|scrapy|phantom`)
)

// deviceType sorts a browser into mobile, tablet or desktop by its user agent.
func deviceType(ua string) string {
	l := strings.ToLower(ua)
	switch {
	case strings.Contains(l, "ipad") || strings.Contains(l, "tablet") || strings.Contains(l, "kindle") || strings.Contains(l, "silk/"):
		return "tablet"
	case strings.Contains(l, "android") && !strings.Contains(l, "mobile"):
		return "tablet"
	case strings.Contains(l, "mobi") || strings.Contains(l, "iphone") || strings.Contains(l, "ipod") || strings.Contains(l, "android"):
		return "mobile"
	}
	return "desktop"
}

// cleanPage keeps the path of a site page; query strings (which can hold
// tokens) and the admin panel are never logged.
func cleanPage(p string) (string, bool) {
	if i := strings.IndexAny(p, "?#"); i >= 0 {
		p = p[:i]
	}
	if !strings.HasPrefix(p, "/") || strings.HasPrefix(p, "//") || len(p) > 200 || strings.ContainsAny(p, " \t\r\n\\") {
		return "", false
	}
	if p != "/" {
		p = strings.TrimRight(p, "/")
	}
	if p == "/admin" || strings.HasPrefix(p, "/admin/") || strings.HasPrefix(p, "/api/") {
		return "", false
	}
	return p, true
}

func bareHost(h string) string {
	h = strings.ToLower(h)
	if host, _, err := net.SplitHostPort(h); err == nil {
		h = host
	}
	return strings.TrimPrefix(h, "www.")
}

// cleanReferrer returns the referring page (without its query string) and its
// domain, or empty strings for a missing, invalid or same-site referrer.
func cleanReferrer(raw string, r *http.Request) (string, string) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || (u.Scheme != "http" && u.Scheme != "https" && u.Scheme != "android-app") || u.Host == "" {
		return "", ""
	}
	host := bareHost(u.Host)
	if host == bareHost(r.Host) || host == bareHost(r.Header.Get("X-Forwarded-Host")) {
		return "", ""
	}
	ref := u.Scheme + "://" + u.Host + u.EscapedPath()
	if len(ref) > 300 {
		ref = ref[:300]
	}
	return ref, host
}

var countryRe = regexp.MustCompile(`^[A-Z]{2}$`)

// track logs a page view sent by the website after the visitor accepted cookies.
func (s *Server) track(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Path     string `json:"path"`
		Referrer string `json:"referrer"`
		Entry    bool   `json:"entry"`
	}
	if !decodeJSONMax(w, r, &req, 2<<10) {
		return
	}
	ua := r.UserAgent()
	if r.Header.Get("DNT") == "1" || r.Header.Get("Sec-GPC") == "1" || ua == "" || botRe.MatchString(ua) {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	page, ok := cleanPage(req.Path)
	if !ok {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "Invalid page."})
		return
	}
	ip := s.clientIP(r)
	hash, err := s.visitorHash(r, ip)
	if err != nil {
		s.serverError(w, "analytics key", err)
		return
	}
	v := store.Visit{IPHash: hash, PageURL: page, Entry: req.Entry, DeviceType: deviceType(ua), UserAgent: ua}
	if len(v.UserAgent) > 400 {
		v.UserAgent = v.UserAgent[:400]
	}
	// The raw IP is kept only for the background lookup, so not at all when lookups are off.
	if parsed := net.ParseIP(ip); s.cfg.GeoIPURL != "" && parsed != nil && parsed.IsGlobalUnicast() && !parsed.IsPrivate() {
		v.IP = ip
	}
	if s.fromCloudflare(r) {
		if c := strings.ToUpper(r.Header.Get("CF-IPCountry")); countryRe.MatchString(c) && c != "XX" {
			v.Country = c
		}
		// Present when "Add visitor location headers" is on in Cloudflare.
		lat, err1 := strconv.ParseFloat(r.Header.Get("CF-IPLatitude"), 64)
		lng, err2 := strconv.ParseFloat(r.Header.Get("CF-IPLongitude"), 64)
		if err1 == nil && err2 == nil && lat >= -90 && lat <= 90 && lng >= -180 && lng <= 180 {
			v.Lat, v.Lng = &lat, &lng
			v.City = truncate(r.Header.Get("CF-IPCity"), 100)
		}
	}
	if req.Entry {
		v.Referrer, v.ReferrerHost = cleanReferrer(req.Referrer, r)
	}

	s.analytics.mu.Lock()
	s.analytics.online[hash] = onlineVisitor{page: page, country: v.Country, seen: time.Now()}
	s.analytics.mu.Unlock()

	if _, err := s.store.LogVisit(r.Context(), v); err != nil {
		s.serverError(w, "log visit", err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func truncate(s string, n int) string {
	if len(s) > n {
		return s[:n]
	}
	return s
}

// ---------- Admin ----------

func periodStart(period string, now time.Time) (time.Time, bool) {
	switch period {
	case "today":
		y, m, d := now.In(nepal).Date()
		return time.Date(y, m, d, 0, 0, 0, 0, nepal), true
	case "", "week":
		return now.Add(-7 * 24 * time.Hour), true
	case "month":
		return now.Add(-30 * 24 * time.Hour), true
	case "all":
		return time.Unix(0, 0), true
	}
	return time.Time{}, false
}

// periodHandler serves an analytics list for ?period=today|week|month|all.
func periodHandler[T any](s *Server, op string, list func(r *http.Request, since time.Time) ([]T, error)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		period := r.URL.Query().Get("period")
		since, ok := periodStart(period, time.Now())
		if !ok {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "period must be today, week, month or all."})
			return
		}
		items, err := list(r, since)
		if err != nil {
			s.serverError(w, op, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"items": items})
	}
}

func (s *Server) analyticsOverview(w http.ResponseWriter, r *http.Request) {
	now := time.Now()
	today, _ := periodStart("today", now)
	week, _ := periodStart("week", now)
	month, _ := periodStart("month", now)
	o, err := s.store.AnalyticsOverview(r.Context(), today, week, month)
	if err != nil {
		s.serverError(w, "analytics overview", err)
		return
	}
	online, _ := s.onlineNow(now)
	writeJSON(w, http.StatusOK, map[string]any{"overview": o, "online": online})
}

func (s *Server) onlineNow(now time.Time) (int, []store.PageRow) {
	a := s.analytics
	a.mu.Lock()
	defer a.mu.Unlock()
	counts := map[string]int{}
	for k, v := range a.online {
		if now.Sub(v.seen) > onlineWindow {
			delete(a.online, k)
			continue
		}
		counts[v.page]++
	}
	pages := make([]store.PageRow, 0, len(counts))
	for p, n := range counts {
		pages = append(pages, store.PageRow{Label: p, Visitors: n})
	}
	sort.Slice(pages, func(i, j int) bool {
		if pages[i].Visitors != pages[j].Visitors {
			return pages[i].Visitors > pages[j].Visitors
		}
		return pages[i].Label < pages[j].Label
	})
	return len(a.online), pages
}

func (s *Server) analyticsRealtime(w http.ResponseWriter, r *http.Request) {
	online, pages := s.onlineNow(time.Now())
	writeJSON(w, http.StatusOK, map[string]any{"online": online, "pages": pages, "windowMinutes": int(onlineWindow.Minutes())})
}

func (s *Server) analyticsRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/admin/analytics/overview", s.need("dashboard.view", s.analyticsOverview))
	mux.HandleFunc("GET /api/admin/analytics/realtime", s.need("dashboard.view", s.analyticsRealtime))
	mux.HandleFunc("GET /api/admin/analytics/visitors", s.need("dashboard.view", periodHandler(s, "analytics visitors",
		func(r *http.Request, since time.Time) ([]store.LocationRow, error) {
			return s.store.AnalyticsLocations(r.Context(), since)
		})))
	mux.HandleFunc("GET /api/admin/analytics/map", s.need("dashboard.view", periodHandler(s, "analytics map",
		func(r *http.Request, since time.Time) ([]store.MapPoint, error) {
			return s.store.AnalyticsMap(r.Context(), since)
		})))
	mux.HandleFunc("GET /api/admin/analytics/pages", s.need("dashboard.view", periodHandler(s, "analytics pages",
		func(r *http.Request, since time.Time) ([]store.PageRow, error) {
			return s.store.AnalyticsPages(r.Context(), since, 10)
		})))
	mux.HandleFunc("GET /api/admin/analytics/devices", s.need("dashboard.view", periodHandler(s, "analytics devices",
		func(r *http.Request, since time.Time) ([]store.PageRow, error) {
			return s.store.AnalyticsDevices(r.Context(), since)
		})))
	mux.HandleFunc("GET /api/admin/analytics/referrers", s.need("dashboard.view", periodHandler(s, "analytics referrers",
		func(r *http.Request, since time.Time) ([]store.PageRow, error) {
			return s.store.AnalyticsReferrers(r.Context(), since, 20)
		})))
}

// ---------- Background jobs ----------

const (
	retainVisits = 90 * 24 * time.Hour
	retainRawIP  = 24 * time.Hour
	geoBatch     = 100 // ip-api.com's batch maximum
)

// RunAnalyticsJobs looks up visitor locations every 5 minutes and deletes
// old logs every 6 hours, until ctx ends.
func (s *Server) RunAnalyticsJobs(ctx context.Context) {
	s.purgeVisits(ctx)
	geo := time.NewTicker(5 * time.Minute)
	purge := time.NewTicker(6 * time.Hour)
	defer geo.Stop()
	defer purge.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-geo.C:
			s.resolveLocations(ctx)
		case <-purge.C:
			s.purgeVisits(ctx)
		}
	}
}

func (s *Server) purgeVisits(ctx context.Context) {
	now := time.Now()
	n, err := s.store.PurgeVisits(ctx, now.Add(-retainVisits), now.Add(-retainRawIP))
	if err != nil {
		s.log.Error("purge visitor logs", "err", err)
	} else if n > 0 {
		s.log.Info("purged old visitor logs", "rows", n)
	}
	s.documentReminders(ctx, now)
	s.visaReminders(ctx, now)
	s.closeOldVisits(ctx)
	s.flushQueuedMessages(ctx)
	s.invoiceDigest(ctx, now)
	s.taskDigest(ctx, now)
	s.sendWeeklySummaries(ctx, now)
	if n, err := s.store.ExpireQuotations(ctx); err != nil {
		s.log.Error("expire quotations", "err", err)
	} else if n > 0 {
		s.log.Info("expired quotations", "rows", n)
	}
}

// resolveLocations sends up to three batches of unknown IPs to the lookup
// service, staying well under its limit of 15 batch requests a minute.
func (s *Server) resolveLocations(ctx context.Context) {
	if s.cfg.GeoIPURL == "" {
		return
	}
	for i := 0; i < 3; i++ {
		ips, err := s.store.PendingGeoIPs(ctx, geoBatch)
		if err != nil {
			s.log.Error("pending geo ips", "err", err)
			return
		}
		if len(ips) == 0 {
			return
		}
		results, err := s.lookupLocations(ctx, ips)
		if err != nil {
			s.log.Warn("ip location lookup", "err", err)
			return
		}
		if err := s.store.SaveGeo(ctx, results); err != nil {
			s.log.Error("save locations", "err", err)
			return
		}
		if len(ips) < geoBatch {
			return
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(5 * time.Second):
		}
	}
}

var geoClient = &http.Client{Timeout: 20 * time.Second}

func (s *Server) lookupLocations(ctx context.Context, ips []string) ([]store.GeoResult, error) {
	u, err := url.Parse(s.cfg.GeoIPURL)
	if err != nil {
		return nil, err
	}
	q := u.Query()
	q.Set("fields", "status,countryCode,city,lat,lon,query")
	u.RawQuery = q.Encode()
	body, _ := json.Marshal(ips)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, u.String(), bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	res, err := geoClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("status %d", res.StatusCode)
	}
	var out []struct {
		Status      string  `json:"status"`
		CountryCode string  `json:"countryCode"`
		City        string  `json:"city"`
		Lat         float64 `json:"lat"`
		Lon         float64 `json:"lon"`
	}
	if err := json.NewDecoder(res.Body).Decode(&out); err != nil {
		return nil, err
	}
	if len(out) != len(ips) {
		return nil, fmt.Errorf("asked for %d locations, got %d", len(ips), len(out))
	}
	results := make([]store.GeoResult, len(ips))
	for i, g := range out {
		results[i] = store.GeoResult{IP: ips[i]}
		if g.Status == "success" {
			results[i] = store.GeoResult{IP: ips[i], OK: true, Country: strings.ToUpper(g.CountryCode),
				City: truncate(g.City, 100), Lat: g.Lat, Lng: g.Lon}
			if !countryRe.MatchString(results[i].Country) {
				results[i].Country = ""
			}
		}
	}
	return results, nil
}
