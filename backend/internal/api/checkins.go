package api

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/rraj78502/Kansas/backend/internal/store"
)

// Office check-in. See docs/plans/office-checkin.md.

// CheckinSettings: the QR code carries Key, so an old poster stops working
// when the key is replaced.
type CheckinSettings struct {
	Enabled bool   `json:"enabled"`
	Key     string `json:"key"`
	Welcome string `json:"welcome"` // shown above the form
}

func randomKey(n int) (string, error) {
	buf := make([]byte, n)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(buf), nil
}

func (s *Server) checkinSettings(ctx context.Context) CheckinSettings {
	var v CheckinSettings
	if _, err := s.store.GetJSONSetting(ctx, "checkin", &v); err != nil {
		s.log.Error("load checkin settings", "err", err)
	}
	return v
}

// checkinOpen reports whether key opens today's check-in form.
func (s *Server) checkinOpen(ctx context.Context, key string) bool {
	v := s.checkinSettings(ctx)
	return v.Enabled && v.Key != "" && subtle.ConstantTimeCompare([]byte(v.Key), []byte(key)) == 1
}

type checkinRequest struct {
	Name    string `json:"name"`
	Phone   string `json:"phone"`
	Email   string `json:"email"`
	Reason  string `json:"reason"`
	Note    string `json:"note"`
	Consent bool   `json:"consent"`
	Website string `json:"website"` // honeypot
}

func (req *checkinRequest) validate(desk bool) map[string]string {
	req.Name, req.Phone, req.Note = trimTo(req.Name, 120), strings.TrimSpace(req.Phone), trimTo(req.Note, 300)
	req.Email = strings.ToLower(strings.TrimSpace(req.Email))
	errs := map[string]string{}
	if utf8.RuneCountInString(req.Name) < 2 {
		errs["name"] = "Please enter your full name."
	}
	if !phoneRe.MatchString(req.Phone) {
		errs["phone"] = "Please enter your phone number."
	}
	if req.Email != "" && !validEmail(req.Email) {
		errs["email"] = "Please check your email address, or leave it empty."
	}
	if !slices.Contains(store.VisitReasons, req.Reason) {
		errs["reason"] = "Please choose why you are here today."
	}
	if !desk && !req.Consent {
		errs["consent"] = "Please agree so we can look after your visit."
	}
	return errs
}

// ---------- Public: the form behind the QR code ----------

func (s *Server) publicCheckinForm(w http.ResponseWriter, r *http.Request) {
	if !s.checkinOpen(r.Context(), r.PathValue("key")) {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "Check-in isn't open. Please ask at the front desk."})
		return
	}
	settings, _, err := s.store.GetSettings(r.Context())
	if err != nil {
		s.serverError(w, "get settings", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"office": settings.Company.Name, "welcome": s.checkinSettings(r.Context()).Welcome, "reasons": store.VisitReasons})
}

func (s *Server) publicCheckin(w http.ResponseWriter, r *http.Request) {
	if !s.checkinOpen(r.Context(), r.PathValue("key")) {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "Check-in isn't open. Please ask at the front desk."})
		return
	}
	var req checkinRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	if req.Website != "" {
		writeJSON(w, http.StatusCreated, map[string]any{"number": 0, "token": ""})
		return
	}
	if errs := req.validate(false); len(errs) > 0 {
		fieldErrors(w, errs)
		return
	}
	v, ok := s.queueVisitor(w, r, req, "qr", 0)
	if !ok {
		return
	}
	st, err := s.store.VisitByToken(r.Context(), v.Token)
	if err != nil {
		s.serverError(w, "visit status", err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"token": v.Token, "status": st})
}

func (s *Server) queueVisitor(w http.ResponseWriter, r *http.Request, req checkinRequest, via string, by int64) (store.OfficeVisit, bool) {
	token, err := randomKey(18)
	if err != nil {
		s.serverError(w, "visit token", err)
		return store.OfficeVisit{}, false
	}
	v := store.OfficeVisit{Token: token, Name: req.Name, Phone: req.Phone, Email: req.Email, Reason: req.Reason, Note: req.Note, Via: via}
	if err := s.store.CreateVisit(r.Context(), &v, by); err != nil {
		s.serverError(w, "create visit", err)
		return v, false
	}
	if !v.Existing {
		s.log.Info("office check-in", "id", v.ID, "number", v.Number, "via", via)
	}
	return v, true
}

func (s *Server) publicVisitStatus(w http.ResponseWriter, r *http.Request) {
	st, err := s.store.VisitByToken(r.Context(), r.PathValue("token"))
	if errors.Is(err, store.ErrNotFound) {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		s.serverError(w, "visit status", err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, st)
}

// ---------- Staff ----------

func (s *Server) listCheckins(w http.ResponseWriter, r *http.Request) {
	ctx, q := r.Context(), r.URL.Query()
	if id, _ := strconv.ParseInt(q.Get("enquiry"), 10, 64); id > 0 {
		e, err := s.store.GetEnquiry(ctx, id)
		if s.notFoundOr(w, err, "get enquiry") {
			return
		}
		visits := []store.OfficeVisit{}
		if e.PersonKey != "" {
			if visits, err = s.store.ListVisits(ctx, "", e.PersonKey); err != nil {
				s.serverError(w, "person visits", err)
				return
			}
		}
		writeJSON(w, http.StatusOK, map[string]any{"visits": visits})
		return
	}
	day := q.Get("day")
	if day == "" {
		day = nepalDay(time.Now())
	}
	if !dayRe.MatchString(day) {
		fieldErrors(w, map[string]string{"day": "Use a valid date."})
		return
	}
	visits, err := s.store.ListVisits(ctx, day, "")
	if err != nil {
		s.serverError(w, "list visits", err)
		return
	}
	stats, err := s.store.VisitStatsBetween(ctx, day, day)
	if err != nil {
		s.serverError(w, "visit stats", err)
		return
	}
	staff, err := s.taskStaff(ctx)
	if err != nil {
		s.serverError(w, "staff", err)
		return
	}
	cs := s.checkinSettings(ctx)
	writeJSON(w, http.StatusOK, map[string]any{"day": day, "today": nepalDay(time.Now()), "visits": visits, "stats": stats, "staff": staff,
		"reasons": store.VisitReasons, "enabled": cs.Enabled})
}

func (s *Server) deskCheckin(w http.ResponseWriter, r *http.Request) {
	var req checkinRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	if errs := req.validate(true); len(errs) > 0 {
		fieldErrors(w, errs)
		return
	}
	v, ok := s.queueVisitor(w, r, req, "desk", currentUser(r).ID)
	if !ok {
		return
	}
	out, err := s.store.GetVisit(r.Context(), v.ID)
	if err != nil {
		s.serverError(w, "get visit", err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"visit": out, "existing": v.Existing})
}

func (s *Server) updateCheckin(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	var req struct {
		Action   string `json:"action"`
		Assignee *int64 `json:"assignee"`
		Outcome  string `json:"outcome"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	err := s.store.UpdateVisit(r.Context(), id, store.VisitAction{Action: req.Action, Assignee: req.Assignee, Outcome: trimTo(req.Outcome, 1000)}, currentUser(r).ID)
	var fe *store.FieldError
	switch {
	case errors.As(err, &fe):
		fieldErrors(w, map[string]string{fe.Field: fe.Msg})
		return
	case errors.Is(err, store.ErrConflict):
		writeJSON(w, http.StatusConflict, map[string]string{"error": "Someone else has already moved this visit on. The list has been refreshed."})
		return
	case s.notFoundOr(w, err, "update visit"):
		return
	}
	v, err := s.store.GetVisit(r.Context(), id)
	if err != nil {
		s.serverError(w, "get visit", err)
		return
	}
	writeJSON(w, http.StatusOK, v)
}

func (s *Server) checkinStats(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	to := q.Get("to")
	if to == "" {
		to = nepalDay(time.Now())
	}
	from := q.Get("from")
	if from == "" && dayRe.MatchString(to) {
		t, _ := time.Parse("2006-01-02", to)
		from = t.AddDate(0, 0, -29).Format("2006-01-02")
	}
	if !dayRe.MatchString(from) || !dayRe.MatchString(to) || from > to {
		fieldErrors(w, map[string]string{"from": "Choose a valid date range."})
		return
	}
	st, err := s.store.VisitStatsBetween(r.Context(), from, to)
	if err != nil {
		s.serverError(w, "visit stats", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"from": from, "to": to, "stats": st})
}

func (s *Server) getCheckinSetup(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, s.checkinSettings(r.Context()))
}

func (s *Server) saveCheckinSetup(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Enabled bool   `json:"enabled"`
		Welcome string `json:"welcome"`
		NewKey  bool   `json:"newKey"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	ctx := r.Context()
	v := s.checkinSettings(ctx)
	v.Enabled, v.Welcome = req.Enabled, trimTo(req.Welcome, 300)
	if v.Key == "" || req.NewKey {
		k, err := randomKey(12)
		if err != nil {
			s.serverError(w, "checkin key", err)
			return
		}
		v.Key = k
	}
	if err := s.store.SaveJSONSetting(ctx, "checkin", v, currentUser(r).ID); err != nil {
		s.serverError(w, "save checkin settings", err)
		return
	}
	writeJSON(w, http.StatusOK, v)
}

func (s *Server) closeOldVisits(ctx context.Context) {
	if n, err := s.store.CloseOldVisits(ctx); err != nil {
		s.log.Error("close old visits", "err", err)
	} else if n > 0 {
		s.log.Info("closed old office visits", "count", n)
	}
}
