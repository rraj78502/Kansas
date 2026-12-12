package api

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"golang.org/x/crypto/bcrypt"

	"github.com/rraj78502/Kansas/backend/internal/notify"
	"github.com/rraj78502/Kansas/backend/internal/store"
)

const (
	verifyLinkTTL = 48 * time.Hour
	resetLinkTTL  = time.Hour
	phoneError    = "Enter a valid mobile number, e.g. 98XXXXXXXX, or start with + and the country code."
)

var (
	nepalMobileRe = regexp.MustCompile(`^(?:\+?977|00977)?(9[678]\d{8})$`)
	intlMobileRe  = regexp.MustCompile(`^\+[1-9]\d{7,14}$`)
	phoneJunkRe   = regexp.MustCompile(`[\s\-().]`)
	tokenRe       = regexp.MustCompile(`^[A-Za-z0-9_-]{43}$`)
)

// normalizePhone accepts a Nepali mobile number (98/97/96 and 8 more digits,
// with or without +977) or an international number with its country code, and
// returns it in +<country><number> form.
func normalizePhone(in string) (string, bool) {
	p := phoneJunkRe.ReplaceAllString(strings.TrimSpace(in), "")
	if m := nepalMobileRe.FindStringSubmatch(p); m != nil {
		return "+977" + m[1], true
	}
	if strings.HasPrefix(p, "00") {
		p = "+" + p[2:]
	}
	if intlMobileRe.MatchString(p) && !strings.HasPrefix(p, "+977") {
		return p, true
	}
	return "", false
}

// emailSignupEnabled reports whether we can send the confirmation emails that
// email-and-password accounts need.
func (s *Server) emailSignupEnabled() bool { return s.mailer != nil && s.mailer.Configured() }

func newLinkToken() (string, error) {
	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(buf), nil
}

// sendStudentLink emails a one-time link. It runs in the background so the
// response time doesn't reveal whether an account exists.
func (s *Server) sendStudentLink(a store.StudentAccount, purpose string) {
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
		defer cancel()
		token, err := newLinkToken()
		if err != nil {
			s.log.Error("link token", "err", err)
			return
		}
		ttl, path := verifyLinkTTL, "/account/verify"
		if purpose == "reset" {
			ttl, path = resetLinkTTL, "/account/reset"
		}
		if err := s.store.CreateStudentToken(ctx, hashToken(token), a.ID, purpose, time.Now().Add(ttl)); err != nil {
			s.log.Error("save link token", "err", err)
			return
		}
		company := "Kansas Study Consulting"
		if settings, _, err := s.store.GetSettings(ctx); err == nil && settings.Company.ShortName != "" {
			company = settings.Company.ShortName
		}
		link := fmt.Sprintf("%s%s?token=%s", strings.TrimRight(s.cfg.PublicURL, "/"), path, token)
		name := a.Name
		if name == "" {
			name = "there"
		}
		var subject, body string
		if purpose == "verify" {
			subject = "Confirm your email for " + company
			body = fmt.Sprintf("Namaste %s,\n\nThanks for creating a student account with %s. Confirm your email address to start using it:\n\n%s\n\nThis link works for 48 hours. If you didn't sign up, you can ignore this email.\n\n%s\n", name, company, link, company)
		} else {
			subject = "Reset your " + company + " password"
			body = fmt.Sprintf("Namaste %s,\n\nWe received a request to reset the password for your student account. Choose a new password here:\n\n%s\n\nThis link works for 1 hour. If you didn't ask for this, you can ignore this email; your password won't change.\n\n%s\n", name, link, company)
		}
		if err := s.mailer.Send(ctx, notify.Message{To: []string{a.Email}, Subject: subject, Body: body}); err != nil {
			s.log.Error("send student link", "purpose", purpose, "student", a.ID, "err", err)
			return
		}
		s.log.Info("student link sent", "purpose", purpose, "student", a.ID)
	}()
}

func (s *Server) studentSignup(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Name     string `json:"name"`
		Email    string `json:"email"`
		Phone    string `json:"phone"`
		Password string `json:"password"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	if !s.emailSignupEnabled() {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "Email sign-up isn't available yet. Please sign up with Google."})
		return
	}
	name, email := clip(req.Name, 120), strings.ToLower(strings.TrimSpace(req.Email))
	phone, phoneOK := normalizePhone(req.Phone)
	fields := map[string]string{}
	if utf8.RuneCountInString(name) < 2 {
		fields["name"] = "Enter your full name."
	}
	if !validEmail(email) {
		fields["email"] = "Enter a valid email address."
	}
	if !phoneOK {
		fields["phone"] = phoneError
	}
	if msg := ValidatePassword(req.Password); msg != "" {
		fields["password"] = msg
	}
	if len(fields) > 0 {
		fieldErrors(w, fields)
		return
	}
	hash, err := HashPassword(req.Password)
	if err != nil {
		s.serverError(w, "hash password", err)
		return
	}
	a, err := s.store.CreateStudentPassword(r.Context(), email, name, phone, hash)
	switch {
	case errors.Is(err, store.ErrConflict):
		// Already registered: say the same thing, and email a reset link instead,
		// so the form can't be used to find out who has an account.
		if existing, _, err := s.store.StudentByEmail(r.Context(), email); err == nil {
			s.sendStudentLink(existing, "reset")
		}
	case err != nil:
		s.serverError(w, "student signup", err)
		return
	default:
		s.sendStudentLink(a, "verify")
		s.log.Info("student signup", "student", a.ID, "ip", s.clientIP(r))
	}
	writeJSON(w, http.StatusAccepted, map[string]string{"email": email})
}

func (s *Server) studentVerify(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Token string `json:"token"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	if !tokenRe.MatchString(req.Token) {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "This link isn't valid."})
		return
	}
	id, err := s.store.UseStudentToken(r.Context(), hashToken(req.Token), "verify")
	if errors.Is(err, store.ErrNotFound) {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "This link has expired or was already used. Sign in to get a new one."})
		return
	}
	if err != nil {
		s.serverError(w, "verify token", err)
		return
	}
	a, err := s.store.ConfirmStudentEmail(r.Context(), id)
	if err != nil {
		s.serverError(w, "confirm email", err)
		return
	}
	if err := s.startStudentSession(w, a.ID); err != nil {
		s.serverError(w, "student session", err)
		return
	}
	s.log.Info("student email confirmed", "student", a.ID)
	writeJSON(w, http.StatusOK, map[string]any{"student": a})
}

func (s *Server) studentPasswordLogin(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Email    string `json:"email"`
		Password string `json:"password"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	email := strings.ToLower(strings.TrimSpace(req.Email))
	a, hash, err := s.store.StudentByEmail(r.Context(), email)
	if err != nil && !errors.Is(err, store.ErrNotFound) {
		s.serverError(w, "student lookup", err)
		return
	}
	check := dummyHash
	if err == nil && hash != "" {
		check = []byte(hash)
	}
	if bcrypt.CompareHashAndPassword(check, []byte(req.Password)) != nil || err != nil || hash == "" {
		s.log.Warn("student login failed", "ip", s.clientIP(r))
		msg := "Incorrect email or password."
		if err == nil && hash == "" && a.HasGoogle {
			msg = "This account uses Google. Use “Continue with Google” instead."
		}
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": msg})
		return
	}
	if !a.EmailVerified {
		if s.emailSignupEnabled() {
			s.sendStudentLink(a, "verify")
		}
		writeJSON(w, http.StatusForbidden, map[string]any{"error": "Please confirm your email first. We've sent you a new link.", "unverified": true})
		return
	}
	if err := s.startStudentSession(w, a.ID); err != nil {
		s.serverError(w, "student session", err)
		return
	}
	s.log.Info("student login", "student", a.ID, "method", "password", "ip", s.clientIP(r))
	writeJSON(w, http.StatusOK, map[string]any{"student": a})
}

func (s *Server) studentForgot(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Email string `json:"email"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	email := strings.ToLower(strings.TrimSpace(req.Email))
	if !validEmail(email) {
		fieldErrors(w, map[string]string{"email": "Enter a valid email address."})
		return
	}
	if !s.emailSignupEnabled() {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "Password reset isn't available right now. Please contact us."})
		return
	}
	if a, _, err := s.store.StudentByEmail(r.Context(), email); err == nil {
		s.sendStudentLink(a, "reset")
	}
	writeJSON(w, http.StatusAccepted, map[string]string{"email": email})
}

func (s *Server) studentReset(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Token    string `json:"token"`
		Password string `json:"password"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	if msg := ValidatePassword(req.Password); msg != "" {
		fieldErrors(w, map[string]string{"password": msg})
		return
	}
	if !tokenRe.MatchString(req.Token) {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "This link isn't valid."})
		return
	}
	hash, err := HashPassword(req.Password)
	if err != nil {
		s.serverError(w, "hash password", err)
		return
	}
	id, err := s.store.UseStudentToken(r.Context(), hashToken(req.Token), "reset")
	if errors.Is(err, store.ErrNotFound) {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "This link has expired or was already used. Ask for a new one."})
		return
	}
	if err != nil {
		s.serverError(w, "reset token", err)
		return
	}
	a, err := s.store.SetStudentPassword(r.Context(), id, hash)
	if err != nil {
		s.serverError(w, "set password", err)
		return
	}
	if err := s.startStudentSession(w, a.ID); err != nil {
		s.serverError(w, "student session", err)
		return
	}
	s.log.Info("student password reset", "student", a.ID, "ip", s.clientIP(r))
	writeJSON(w, http.StatusOK, map[string]any{"student": a})
}

// setStudentPhone is the "add your mobile number" step after Google sign-up.
func (s *Server) setStudentPhone(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Phone string `json:"phone"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	phone, ok := normalizePhone(req.Phone)
	if !ok {
		fieldErrors(w, map[string]string{"phone": phoneError})
		return
	}
	a, err := s.store.SetStudentPhone(r.Context(), currentStudent(r).ID, phone)
	if err != nil {
		s.serverError(w, "set phone", err)
		return
	}
	a.ImpersonatedBy = currentStudent(r).ImpersonatedBy
	writeJSON(w, http.StatusOK, map[string]any{"student": a})
}
