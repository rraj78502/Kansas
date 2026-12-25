package api

import (
	"context"
	"net/http"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/rraj78502/Kansas/backend/internal/store"
)

var (
	emailRe = regexp.MustCompile(`^[^\s@]+@[^\s@]+\.[^\s@]+$`)
	phoneRe = regexp.MustCompile(`^\+?[0-9\s-]{7,16}$`)
)

func validEmail(s string) bool { return len(s) <= 254 && emailRe.MatchString(s) }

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
	Name     string        `json:"name"`
	Email    string        `json:"email"`
	Phone    string        `json:"phone"`
	Message  string        `json:"message"`
	Course   string        `json:"course"`
	Country  string        `json:"country"`
	VisaType string        `json:"visaType"`
	Source   string        `json:"source"`
	Website  string        `json:"website"` // honeypot
	Tracking trackingInput `json:"tracking"`
}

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
	if n := utf8.RuneCountInString(req.Name); (n < 2 && req.Source != "popup") || n > 120 {
		errs["name"] = "Please enter your full name."
	}
	if !validEmail(req.Email) {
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
	if req.Source != "contact" && req.Source != "visa" && req.Source != "popup" {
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
		fieldErrors(w, errs)
		return
	}
	e := &store.Enquiry{
		Name: req.Name, Email: req.Email, Phone: req.Phone, Message: req.Message,
		Course: req.Course, Country: req.Country, VisaType: req.VisaType, Source: req.Source,
		Tracking: req.Tracking.clean("website", s.ownHost()),
	}
	if err := s.store.CreateEnquiry(r.Context(), e); err != nil {
		s.serverError(w, "create enquiry", err)
		return
	}
	if e.Source != "popup" && (e.VisaType != "" || e.Country != "" || e.Course != "") {
		s.addDraftInterest(r.Context(), *e, draftInterest{Service: e.VisaType, Country: e.Country, Course: e.Course})
	}
	s.log.Info("enquiry received", "id", e.ID, "source", e.Source)
	s.notifyEnquiry(*e)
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
	if !validEmail(email) {
		fieldErrors(w, map[string]string{"email": "Please enter a valid email address."})
		return
	}
	created, err := s.store.Subscribe(r.Context(), email)
	if err != nil {
		s.serverError(w, "subscribe", err)
		return
	}
	// Same body whether or not the address was already subscribed, so the
	// endpoint can't be used to check who is on the list.
	status := http.StatusOK
	if created {
		status = http.StatusCreated
	}
	writeJSON(w, status, map[string]any{"ok": true})
}
