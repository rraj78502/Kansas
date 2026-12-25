package api

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"net/http"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/rraj78502/Kansas/backend/internal/content"
	"github.com/rraj78502/Kansas/backend/internal/store"
)

const (
	studentCookie     = "kansas_student"
	studentSessionTTL = 30 * 24 * time.Hour
)

type studentKey struct{}

func currentStudent(r *http.Request) store.StudentAccount {
	s, _ := r.Context().Value(studentKey{}).(store.StudentAccount)
	return s
}

// studentFromCookie returns the signed-in student, if any.
func (s *Server) studentFromCookie(r *http.Request) (store.StudentAccount, bool) {
	c, err := r.Cookie(studentCookie)
	if err != nil || c.Value == "" {
		return store.StudentAccount{}, false
	}
	a, err := s.store.StudentSessionAccount(r.Context(), hashToken(c.Value))
	return a, err == nil
}

// requireStudent lets signed-in students with a mobile number through.
func (s *Server) requireStudent(next http.HandlerFunc) http.HandlerFunc {
	return s.studentOnly(true, next)
}

// requireStudentAny also lets in students who haven't added a mobile number yet,
// for the endpoints they need to add one.
func (s *Server) requireStudentAny(next http.HandlerFunc) http.HandlerFunc {
	return s.studentOnly(false, next)
}

func (s *Server) studentOnly(needPhone bool, next http.HandlerFunc) http.HandlerFunc {
	return s.sameOrigin(func(w http.ResponseWriter, r *http.Request) {
		a, ok := s.studentFromCookie(r)
		if !ok {
			writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "Please sign in."})
			return
		}
		if needPhone && a.Phone == "" && a.ImpersonatedBy == "" {
			writeJSON(w, http.StatusForbidden, map[string]any{"error": "Add your mobile number to continue.", "needsPhone": true})
			return
		}
		next(w, r.WithContext(context.WithValue(r.Context(), studentKey{}, a)))
	})
}

// startStudentSession signs the student in on this browser.
func (s *Server) startStudentSession(w http.ResponseWriter, studentID int64) error {
	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		return err
	}
	token := base64.RawURLEncoding.EncodeToString(buf)
	if err := s.store.CreateStudentSession(context.Background(), hashToken(token), studentID, time.Now().Add(studentSessionTTL)); err != nil {
		return err
	}
	s.setStudentCookie(w, token, int(studentSessionTTL.Seconds()))
	return nil
}

func (s *Server) setStudentCookie(w http.ResponseWriter, value string, maxAge int) {
	http.SetCookie(w, &http.Cookie{
		Name: studentCookie, Value: value, Path: "/api", MaxAge: maxAge,
		HttpOnly: true, Secure: s.cfg.CookieSecure, SameSite: http.SameSiteLaxMode,
	})
}

// studentSession is called by the website after a verified Google sign-in.
func (s *Server) studentSession(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Email         string `json:"email"`
		EmailVerified bool   `json:"emailVerified"`
		Sub           string `json:"sub"`
		Name          string `json:"name"`
		Picture       string `json:"picture"`
		IP            string `json:"ip"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	email := strings.ToLower(strings.TrimSpace(req.Email))
	if !req.EmailVerified || !validEmail(email) || req.Sub == "" || len(req.Sub) > 255 {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "unverified", "reason": "unverified"})
		return
	}
	if !strings.HasPrefix(req.Picture, "https://") || len(req.Picture) > 500 {
		req.Picture = ""
	}
	a, err := s.store.UpsertStudentGoogle(r.Context(), email, req.Sub, clip(req.Name, 120), req.Picture)
	if errors.Is(err, store.ErrGoogleMismatch) {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "email in use", "reason": "mismatch"})
		return
	}
	if err != nil {
		s.serverError(w, "student upsert", err)
		return
	}
	if err := s.startStudentSession(w, a.ID); err != nil {
		s.serverError(w, "student session", err)
		return
	}
	s.log.Info("student login", "student", a.ID, "method", "google", "ip", req.IP)
	writeJSON(w, http.StatusOK, map[string]any{"student": a})
}

func clip(s string, n int) string {
	s = strings.TrimSpace(s)
	if utf8.RuneCountInString(s) <= n {
		return s
	}
	return string([]rune(s)[:n])
}

func (s *Server) studentMe(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"student": currentStudent(r)})
}

func (s *Server) studentLogout(w http.ResponseWriter, r *http.Request) {
	if c, err := r.Cookie(studentCookie); err == nil && c.Value != "" {
		_ = s.store.DeleteStudentSession(r.Context(), hashToken(c.Value))
	}
	s.setStudentCookie(w, "", -1)
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) updateStudentProfile(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Name        string `json:"name"`
		Phone       string `json:"phone"`
		Destination string `json:"destination"`
		StudyLevel  string `json:"studyLevel"`
		Course      string `json:"course"`
		University  string `json:"university"`
		Intake      string `json:"intake"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	fields := map[string]string{}
	a := currentStudent(r)
	a.Name, a.Course, a.University, a.Intake = clip(req.Name, 120), clip(req.Course, 150), clip(req.University, 150), clip(req.Intake, 40)
	if phone, ok := normalizePhone(req.Phone); ok {
		a.Phone = phone
	} else {
		fields["phone"] = phoneError
	}
	a.Destination, a.StudyLevel = strings.TrimSpace(req.Destination), strings.TrimSpace(req.StudyLevel)
	if utf8.RuneCountInString(a.Name) < 2 {
		fields["name"] = "Enter your name."
	}
	if a.Destination != "" && content.Countries[a.Destination] == "" {
		fields["destination"] = "Choose a country from the list."
	}
	if a.StudyLevel != "" && !studyLevels[a.StudyLevel] {
		fields["studyLevel"] = "Choose a level from the list."
	}
	if len(fields) > 0 {
		fieldErrors(w, fields)
		return
	}
	updated, err := s.store.UpdateStudentProfile(r.Context(), a)
	if err != nil {
		s.serverError(w, "update profile", err)
		return
	}
	updated.ImpersonatedBy = a.ImpersonatedBy
	s.syncStudentInterest(r.Context(), updated)
	writeJSON(w, http.StatusOK, map[string]any{"student": updated})
}

var studyLevels = map[string]bool{"foundation": true, "diploma": true, "bachelor": true, "master": true, "phd": true}

func (s *Server) deleteStudentSelf(w http.ResponseWriter, r *http.Request) {
	a := currentStudent(r)
	if a.ImpersonatedBy != "" {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "You're signed in as this student. Delete the account from the admin panel instead."})
		return
	}
	if err := s.store.DeleteStudentAccount(r.Context(), a.ID); err != nil {
		s.serverError(w, "delete student", err)
		return
	}
	s.setStudentCookie(w, "", -1)
	s.log.Info("student deleted own account", "student", a.ID)
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

// studentEnquiries lists the enquiries sent from the website with the
// student's Google email address.
func (s *Server) studentEnquiries(w http.ResponseWriter, r *http.Request) {
	items, err := s.store.EnquiriesByEmail(r.Context(), currentStudent(r).Email)
	if err != nil {
		s.serverError(w, "student enquiries", err)
		return
	}
	type pub struct {
		ID        int64     `json:"id"`
		Source    string    `json:"source"`
		Country   string    `json:"country"`
		Course    string    `json:"course"`
		VisaType  string    `json:"visaType"`
		Message   string    `json:"message"`
		Status    string    `json:"status"`
		CreatedAt time.Time `json:"createdAt"`
	}
	out := make([]pub, 0, len(items))
	for _, e := range items { // staff notes stay private
		out = append(out, pub{e.ID, e.Source, e.Country, e.Course, e.VisaType, e.Message, e.Status, e.CreatedAt})
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": out})
}

var (
	checklistLists = map[string]bool{"uk": true, "au": true}
	checklistItem  = regexp.MustCompile(`^[a-z0-9-]{1,40}$`)
)

func (s *Server) studentChecklist(w http.ResponseWriter, r *http.Request) {
	done, err := s.store.ListChecklist(r.Context(), currentStudent(r).ID)
	if err != nil {
		s.serverError(w, "checklist", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"done": done})
}

func (s *Server) setStudentChecklist(w http.ResponseWriter, r *http.Request) {
	var req struct {
		List  string   `json:"list"`
		Item  string   `json:"item"`
		Done  bool     `json:"done"`
		Items []string `json:"items"` // optional: merge items ticked before signing in
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	if !checklistLists[req.List] {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "Unknown checklist."})
		return
	}
	items := req.Items
	if req.Item != "" {
		items = append(items, req.Item)
	}
	if len(items) == 0 || len(items) > 100 {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "Invalid item."})
		return
	}
	for _, it := range items {
		if !checklistItem.MatchString(it) {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "Invalid item."})
			return
		}
		done := req.Done || req.Item == ""
		if err := s.store.SetChecklistItem(r.Context(), currentStudent(r).ID, req.List, it, done); err != nil {
			s.serverError(w, "set checklist", err)
			return
		}
	}
	s.studentChecklist(w, r)
}
