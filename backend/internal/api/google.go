package api

import (
	"crypto/subtle"
	"errors"
	"net/http"
	"strings"

	"github.com/rraj78502/Kansas/backend/internal/store"
)

// internalOnly allows a request only if it carries the shared server-to-server
// secret. These routes are also blocked at the public proxy.
func (s *Server) internalOnly(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		got := r.Header.Get("X-Internal-Secret")
		if s.cfg.InternalSecret == "" || subtle.ConstantTimeCompare([]byte(got), []byte(s.cfg.InternalSecret)) != 1 {
			http.NotFound(w, r)
			return
		}
		next(w, r)
	}
}

// googleSession is called by the website after NextAuth has verified a Google
// sign-in. If the verified email belongs to an admin, it starts a normal admin
// session and returns its cookie, which the website passes to the browser.
func (s *Server) googleSession(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Email         string `json:"email"`
		EmailVerified bool   `json:"emailVerified"`
		Sub           string `json:"sub"`
		IP            string `json:"ip"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	email := strings.ToLower(strings.TrimSpace(req.Email))
	if !req.EmailVerified || email == "" || req.Sub == "" {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "unverified", "reason": "unverified"})
		return
	}
	user, err := s.store.GetUserByEmail(r.Context(), email)
	if errors.Is(err, store.ErrNotFound) {
		s.log.Warn("google login refused: not an admin", "email", email, "ip", req.IP)
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "not an admin", "reason": "not-admin"})
		return
	}
	if err != nil {
		s.serverError(w, "google login lookup", err)
		return
	}
	if err := s.store.LinkGoogle(r.Context(), user.ID, req.Sub); err != nil {
		if errors.Is(err, store.ErrGoogleMismatch) {
			s.log.Warn("google login refused: different google account", "user", user.ID, "ip", req.IP)
			writeJSON(w, http.StatusForbidden, map[string]string{"error": "different google account", "reason": "mismatch"})
			return
		}
		s.serverError(w, "link google", err)
		return
	}
	if _, err := s.newSession(w, r, user.ID); err != nil {
		s.serverError(w, "create session", err)
		return
	}
	s.log.Info("admin login", "user", user.ID, "method", "google", "ip", req.IP)
	writeJSON(w, http.StatusOK, map[string]any{"user": user})
}
