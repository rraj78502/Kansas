package api

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"net/http"
	"net/url"
	"strings"
	"time"
	"unicode/utf8"

	"golang.org/x/crypto/bcrypt"

	"github.com/rraj78502/Kansas/backend/internal/store"
)

const (
	sessionCookie  = "kansas_admin"
	minPasswordLen = 10
	maxPasswordLen = 72 // bcrypt only uses the first 72 bytes
)

type ctxKey struct{}

func currentUser(r *http.Request) store.User {
	return r.Context().Value(ctxKey{}).(store.User)
}

// HashPassword returns a bcrypt hash of an admin password.
func HashPassword(pw string) (string, error) {
	h, err := bcrypt.GenerateFromPassword([]byte(pw), 12)
	return string(h), err
}

// ValidatePassword returns a message describing why pw is unacceptable, or "".
func ValidatePassword(pw string) string {
	switch {
	case utf8.RuneCountInString(pw) < minPasswordLen:
		return "Password must be at least 10 characters."
	case len(pw) > maxPasswordLen:
		return "Password must be at most 72 bytes."
	}
	return ""
}

// dummyHash is compared against when the email is unknown, so a login attempt
// takes the same time whether or not the account exists.
var dummyHash, _ = bcrypt.GenerateFromPassword([]byte("kansas-dummy-password"), 12)

func hashToken(token string) []byte {
	sum := sha256.Sum256([]byte(token))
	return sum[:]
}

// sameOrigin rejects state-changing requests that a browser sent from another
// site. Together with SameSite=Strict cookies and JSON-only bodies this
// protects the admin API from CSRF.
func (s *Server) sameOrigin(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			if origin := r.Header.Get("Origin"); origin != "" {
				u, err := url.Parse(origin)
				if err != nil || (u.Host != r.Host && u.Host != r.Header.Get("X-Forwarded-Host")) {
					writeJSON(w, http.StatusForbidden, map[string]string{"error": "Cross-site request blocked."})
					return
				}
			}
			ct := r.Header.Get("Content-Type")
			// Uploads are multipart or raw bytes (file chunks); they must also
			// carry a custom header, which a cross-site form can't send
			// without a CORS preflight.
			upload := (strings.HasPrefix(ct, "multipart/form-data") || ct == "application/octet-stream") &&
				(r.Header.Get("X-Requested-With") == "kansas-admin" || r.Header.Get("X-Requested-With") == "kansas-student")
			if r.Method != http.MethodDelete && !upload && !strings.HasPrefix(ct, "application/json") {
				writeJSON(w, http.StatusUnsupportedMediaType, map[string]string{"error": "Expected JSON."})
				return
			}
		}
		next(w, r)
	}
}

func (s *Server) requireAdmin(next http.HandlerFunc) http.HandlerFunc {
	return s.sameOrigin(func(w http.ResponseWriter, r *http.Request) {
		c, err := r.Cookie(sessionCookie)
		if err != nil || c.Value == "" {
			writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "Please log in."})
			return
		}
		user, err := s.store.SessionUser(r.Context(), hashToken(c.Value))
		if errors.Is(err, store.ErrNotFound) {
			s.clearCookie(w)
			writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "Your session has expired. Please log in again."})
			return
		}
		if err != nil {
			s.serverError(w, "session lookup", err)
			return
		}
		if user.MustChangePassword && !allowedWhileChangingPassword[r.URL.Path] {
			writeJSON(w, http.StatusForbidden, map[string]any{"error": "Please choose a new password first.", "mustChangePassword": true})
			return
		}
		next(w, r.WithContext(context.WithValue(r.Context(), ctxKey{}, user)))
	})
}

func (s *Server) setCookie(w http.ResponseWriter, token string, expires time.Time) {
	http.SetCookie(w, &http.Cookie{
		Name:     sessionCookie,
		Value:    token,
		Path:     "/api/admin",
		Expires:  expires,
		HttpOnly: true,
		Secure:   s.cfg.CookieSecure,
		SameSite: http.SameSiteStrictMode,
	})
}

func (s *Server) clearCookie(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{
		Name: sessionCookie, Value: "", Path: "/api/admin", MaxAge: -1,
		HttpOnly: true, Secure: s.cfg.CookieSecure, SameSite: http.SameSiteStrictMode,
	})
}

func (s *Server) newSession(w http.ResponseWriter, r *http.Request, userID int64) ([]byte, error) {
	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		return nil, err
	}
	token := base64.RawURLEncoding.EncodeToString(buf)
	expires := time.Now().Add(s.cfg.SessionTTL)
	if err := s.store.CreateSession(r.Context(), hashToken(token), userID, expires); err != nil {
		return nil, err
	}
	s.setCookie(w, token, expires)
	return hashToken(token), nil
}

func (s *Server) login(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Email    string `json:"email"`
		Password string `json:"password"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	email := strings.ToLower(strings.TrimSpace(req.Email))
	user, err := s.store.GetUserByEmail(r.Context(), email)
	if err != nil && !errors.Is(err, store.ErrNotFound) {
		s.serverError(w, "login lookup", err)
		return
	}
	hash := dummyHash
	if err == nil {
		hash = []byte(user.PasswordHash)
	}
	if bcrypt.CompareHashAndPassword(hash, []byte(req.Password)) != nil || err != nil {
		s.log.Warn("admin login failed", "email", email, "ip", s.clientIP(r))
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "Incorrect email or password."})
		return
	}
	if _, err := s.newSession(w, r, user.ID); err != nil {
		s.serverError(w, "create session", err)
		return
	}
	s.log.Info("admin login", "user", user.ID, "ip", s.clientIP(r))
	writeJSON(w, http.StatusOK, map[string]any{"user": user})
}

func (s *Server) logout(w http.ResponseWriter, r *http.Request) {
	if c, err := r.Cookie(sessionCookie); err == nil && c.Value != "" {
		if err := s.store.DeleteSession(r.Context(), hashToken(c.Value)); err != nil {
			s.serverError(w, "logout", err)
			return
		}
	}
	s.clearCookie(w)
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) me(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"user": currentUser(r)})
}

func (s *Server) changePassword(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Current string `json:"currentPassword"`
		New     string `json:"newPassword"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	user := currentUser(r)
	if bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte(req.Current)) != nil {
		fieldErrors(w, map[string]string{"currentPassword": "Current password is incorrect."})
		return
	}
	if msg := ValidatePassword(req.New); msg != "" {
		fieldErrors(w, map[string]string{"newPassword": msg})
		return
	}
	if req.New == req.Current {
		fieldErrors(w, map[string]string{"newPassword": "Choose a password that's different from your current one."})
		return
	}
	hash, err := HashPassword(req.New)
	if err != nil {
		s.serverError(w, "hash password", err)
		return
	}
	if err := s.store.SetPassword(r.Context(), user.ID, hash, false); err != nil {
		s.serverError(w, "set password", err)
		return
	}
	// Log out every other device, keep this one.
	c, _ := r.Cookie(sessionCookie)
	if err := s.store.DeleteOtherSessions(r.Context(), user.ID, hashToken(c.Value)); err != nil {
		s.serverError(w, "revoke sessions", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}
