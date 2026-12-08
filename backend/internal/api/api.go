// Package api serves the website's JSON endpoints.
package api

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/rraj78502/Kansas/backend/internal/store"
)

// Config controls optional behaviour of the API.
type Config struct {
	// AdminToken guards the /api/admin endpoints. Empty disables them.
	AdminToken string
	// TrustProxy makes the rate limiter key on the last X-Forwarded-For hop
	// (the address the Next.js proxy saw) instead of the TCP peer.
	TrustProxy bool
	// RateLimit is how many form submissions one client may make per RateWindow.
	RateLimit  int
	RateWindow time.Duration
}

type Server struct {
	store   store.Store
	cfg     Config
	log     *slog.Logger
	limiter *limiter
}

func New(s store.Store, cfg Config, log *slog.Logger) *Server {
	if cfg.RateLimit <= 0 {
		cfg.RateLimit = 10
	}
	if cfg.RateWindow <= 0 {
		cfg.RateWindow = 10 * time.Minute
	}
	return &Server{store: s, cfg: cfg, log: log, limiter: newLimiter(cfg.RateLimit, cfg.RateWindow)}
}

// Handler returns the HTTP routes.
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", s.health)
	mux.HandleFunc("POST /api/enquiries", s.rateLimited(s.createEnquiry))
	mux.HandleFunc("POST /api/newsletter", s.rateLimited(s.subscribe))
	mux.HandleFunc("GET /api/admin/enquiries", s.admin(s.listEnquiries))
	mux.HandleFunc("GET /api/admin/subscribers", s.admin(s.listSubscribers))
	return s.recoverer(mux)
}

// ---------- Handlers ----------

func (s *Server) health(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
	defer cancel()
	if err := s.store.Ping(ctx); err != nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"status": "db unavailable"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

type enquiryRequest struct {
	Name     string `json:"name"`
	Email    string `json:"email"`
	Phone    string `json:"phone"`
	Message  string `json:"message"`
	Course   string `json:"course"`
	Country  string `json:"country"`
	VisaType string `json:"visaType"`
	Source   string `json:"source"`
	Website  string `json:"website"` // honeypot
}

var (
	emailRe = regexp.MustCompile(`^[^\s@]+@[^\s@]+\.[^\s@]+$`)
	phoneRe = regexp.MustCompile(`^\+?[0-9\s-]{7,16}$`)
)

func (req *enquiryRequest) normalise() {
	for _, f := range []*string{&req.Name, &req.Email, &req.Phone, &req.Message, &req.Course, &req.Country, &req.VisaType, &req.Source} {
		*f = strings.TrimSpace(*f)
	}
	req.Email = strings.ToLower(req.Email)
	if req.Source == "" {
		req.Source = "contact"
	}
}

func (req *enquiryRequest) validate() map[string]string {
	errs := map[string]string{}
	if n := utf8.RuneCountInString(req.Name); n < 2 || n > 120 {
		errs["name"] = "Please enter your full name."
	}
	if len(req.Email) > 254 || !emailRe.MatchString(req.Email) {
		errs["email"] = "Please enter a valid email address."
	}
	if !phoneRe.MatchString(req.Phone) {
		errs["phone"] = "Please enter a valid phone number."
	}
	if utf8.RuneCountInString(req.Message) > 2000 {
		errs["message"] = "Please keep your message under 2000 characters."
	}
	for field, v := range map[string]string{"course": req.Course, "country": req.Country, "visaType": req.VisaType} {
		if utf8.RuneCountInString(v) > 100 {
			errs[field] = "This value is too long."
		}
	}
	if req.Source != "contact" && req.Source != "visa" {
		errs["source"] = "Unknown form."
	}
	return errs
}

func (s *Server) createEnquiry(w http.ResponseWriter, r *http.Request) {
	var req enquiryRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	if req.Website != "" {
		// Bot filled the honeypot: pretend success, store nothing.
		writeJSON(w, http.StatusCreated, map[string]any{"ok": true})
		return
	}
	req.normalise()
	if errs := req.validate(); len(errs) > 0 {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "Please correct the highlighted fields.", "fields": errs})
		return
	}
	e := &store.Enquiry{
		Name: req.Name, Email: req.Email, Phone: req.Phone, Message: req.Message,
		Course: req.Course, Country: req.Country, VisaType: req.VisaType, Source: req.Source,
	}
	if err := s.store.CreateEnquiry(r.Context(), e); err != nil {
		s.serverError(w, "create enquiry", err)
		return
	}
	s.log.Info("enquiry received", "id", e.ID, "source", e.Source)
	writeJSON(w, http.StatusCreated, map[string]any{"ok": true, "id": e.ID})
}

func (s *Server) subscribe(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Email string `json:"email"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	email := strings.ToLower(strings.TrimSpace(req.Email))
	if len(email) > 254 || !emailRe.MatchString(email) {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "Please enter a valid email address.", "fields": map[string]string{"email": "Please enter a valid email address."}})
		return
	}
	created, err := s.store.Subscribe(r.Context(), email)
	if err != nil {
		s.serverError(w, "subscribe", err)
		return
	}
	// Same response whether or not the address was already subscribed, so the
	// endpoint can't be used to check who is on the list.
	status := http.StatusOK
	if created {
		status = http.StatusCreated
	}
	writeJSON(w, status, map[string]any{"ok": true})
}

func (s *Server) listEnquiries(w http.ResponseWriter, r *http.Request) {
	list, err := s.store.ListEnquiries(r.Context(), limitParam(r))
	if err != nil {
		s.serverError(w, "list enquiries", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"enquiries": list})
}

func (s *Server) listSubscribers(w http.ResponseWriter, r *http.Request) {
	list, err := s.store.ListSubscribers(r.Context(), limitParam(r))
	if err != nil {
		s.serverError(w, "list subscribers", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"subscribers": list})
}

// ---------- Middleware ----------

func (s *Server) admin(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if s.cfg.AdminToken == "" {
			http.NotFound(w, r)
			return
		}
		got := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
		if subtle.ConstantTimeCompare([]byte(got), []byte(s.cfg.AdminToken)) != 1 {
			writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "unauthorized"})
			return
		}
		next(w, r)
	}
}

func (s *Server) rateLimited(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !s.limiter.allow(s.clientIP(r), time.Now()) {
			w.Header().Set("Retry-After", strconv.Itoa(int(s.cfg.RateWindow.Seconds())))
			writeJSON(w, http.StatusTooManyRequests, map[string]string{"error": "Too many submissions. Please try again in a few minutes."})
			return
		}
		next(w, r)
	}
}

func (s *Server) recoverer(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if v := recover(); v != nil {
				s.log.Error("panic", "err", v, "path", r.URL.Path)
				writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "Something went wrong. Please try again."})
			}
		}()
		next.ServeHTTP(w, r)
	})
}

func (s *Server) clientIP(r *http.Request) string {
	if s.cfg.TrustProxy {
		if xff := r.Header.Get("X-Forwarded-For"); xff != "" {
			parts := strings.Split(xff, ",")
			return strings.TrimSpace(parts[len(parts)-1])
		}
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

// ---------- Helpers ----------

func (s *Server) serverError(w http.ResponseWriter, op string, err error) {
	s.log.Error(op, "err", err)
	writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "Something went wrong on our side. Please try again or email us."})
}

func decodeJSON(w http.ResponseWriter, r *http.Request, dst any) bool {
	r.Body = http.MaxBytesReader(w, r.Body, 16<<10)
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		msg := "Invalid request."
		var tooBig *http.MaxBytesError
		if errors.As(err, &tooBig) {
			msg = "Request is too large."
		}
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": msg})
		return false
	}
	return true
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(v) //nolint:errcheck
}

func limitParam(r *http.Request) int {
	n, err := strconv.Atoi(r.URL.Query().Get("limit"))
	if err != nil || n <= 0 {
		return 50
	}
	return min(n, 500)
}

// limiter is a fixed-window, per-key request counter kept in memory.
type limiter struct {
	mu     sync.Mutex
	max    int
	window time.Duration
	hits   map[string]*bucket
}

type bucket struct {
	count int
	reset time.Time
}

func newLimiter(max int, window time.Duration) *limiter {
	return &limiter{max: max, window: window, hits: map[string]*bucket{}}
}

func (l *limiter) allow(key string, now time.Time) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	if len(l.hits) > 10_000 { // drop expired buckets so memory stays bounded
		for k, b := range l.hits {
			if now.After(b.reset) {
				delete(l.hits, k)
			}
		}
	}
	b, ok := l.hits[key]
	if !ok || now.After(b.reset) {
		l.hits[key] = &bucket{count: 1, reset: now.Add(l.window)}
		return true
	}
	if b.count >= l.max {
		return false
	}
	b.count++
	return true
}
