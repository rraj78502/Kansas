package api

import (
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/rraj78502/Kansas/backend/internal/store"
)

// Choices on the free visa eligibility check. The website shows the same
// options; keys are stored, labels are what counsellors read.
var (
	vcQualifications = map[string]string{"see": "SEE / SLC", "plus2": "+2 / A-Level", "diploma": "Diploma", "bachelor": "Bachelor's degree", "master": "Master's degree", "other": "Other"}
	vcTests          = map[string]string{"none": "Not taken yet", "ielts": "IELTS", "pte": "PTE Academic", "toefl": "TOEFL iBT", "duolingo": "Duolingo English Test"}
	vcCountries      = map[string]string{"uk": "United Kingdom", "au": "Australia", "ca": "Canada", "us": "USA", "in": "India"}
	vcLevels         = map[string]string{"diploma": "Diploma", "bachelor": "Bachelor's", "master": "Master's"}
	vcBudgets        = map[string]string{"lt20": "Under NPR 20 lakh", "20-35": "NPR 20–35 lakh", "35-50": "NPR 35–50 lakh", "gt50": "Over NPR 50 lakh", "unsure": "Not sure yet"}
	vcIntakes        = map[string]string{"3m": "Within 3 months", "6m": "In 3–6 months", "12m": "In 6–12 months", "later": "More than a year from now", "unsure": "Not sure yet"}
	vcSources        = map[string]string{"facebook": "Facebook", "instagram": "Instagram", "tiktok": "TikTok", "youtube": "YouTube", "google": "Google search", "friend": "Friend or family", "walkin": "Walked past the office", "other": "Other"}
)

type visaCheckRequest struct {
	Name          string        `json:"name"`
	Email         string        `json:"email"`
	Phone         string        `json:"phone"`
	DateOfBirth   string        `json:"dateOfBirth"`
	Qualification string        `json:"qualification"`
	Grade         string        `json:"grade"`
	EnglishTest   string        `json:"englishTest"`
	EnglishScore  string        `json:"englishScore"`
	Country       string        `json:"country"`
	Level         string        `json:"level"`
	Budget        string        `json:"budget"`
	Refused       string        `json:"refused"` // yes | no
	RefusalNote   string        `json:"refusalNote"`
	Intake        string        `json:"intake"`
	HeardFrom     string        `json:"heardFrom"`
	Website       string        `json:"website"` // honeypot
	Tracking      trackingInput `json:"tracking"`
}

func (req *visaCheckRequest) validate(now time.Time) map[string]string {
	for _, f := range []*string{&req.Name, &req.Email, &req.Phone, &req.DateOfBirth, &req.Grade, &req.EnglishScore, &req.RefusalNote} {
		*f = strings.TrimSpace(*f)
	}
	req.Email = strings.ToLower(req.Email)
	e := map[string]string{}
	if n := utf8.RuneCountInString(req.Name); n < 2 || n > 120 {
		e["name"] = "Please enter your full name."
	}
	if !validEmail(req.Email) {
		e["email"] = "Please enter a valid email address."
	}
	if p, ok := normalizePhone(req.Phone); ok {
		req.Phone = p
	} else {
		e["phone"] = phoneError
	}
	if dob, err := time.Parse("2006-01-02", req.DateOfBirth); err != nil {
		e["dateOfBirth"] = "Enter your date of birth."
	} else if age := now.Sub(dob).Hours() / 24 / 365.25; age < 14 || age > 70 {
		e["dateOfBirth"] = "Check your date of birth."
	}
	choice := func(field, v string, opts map[string]string, msg string) {
		if opts[v] == "" {
			e[field] = msg
		}
	}
	choice("qualification", req.Qualification, vcQualifications, "Choose your highest qualification.")
	if req.Grade == "" || utf8.RuneCountInString(req.Grade) > 30 {
		e["grade"] = "Enter your GPA or percentage, e.g. 3.2 or 72%."
	}
	choice("englishTest", req.EnglishTest, vcTests, "Choose an option.")
	if req.EnglishTest != "none" && req.EnglishTest != "" && (req.EnglishScore == "" || utf8.RuneCountInString(req.EnglishScore) > 20) {
		e["englishScore"] = "Enter your overall score."
	}
	choice("country", req.Country, vcCountries, "Choose a country.")
	choice("level", req.Level, vcLevels, "Choose a course level.")
	choice("budget", req.Budget, vcBudgets, "Choose a budget range.")
	if req.Refused != "yes" && req.Refused != "no" {
		e["refused"] = "Please answer yes or no."
	}
	if utf8.RuneCountInString(req.RefusalNote) > 500 {
		e["refusalNote"] = "Keep this under 500 characters."
	}
	choice("intake", req.Intake, vcIntakes, "Choose when you plan to go.")
	choice("heardFrom", req.HeardFrom, vcSources, "Choose an option.")
	return e
}

func (s *Server) visaCheck(w http.ResponseWriter, r *http.Request) {
	var req visaCheckRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	if req.Website != "" {
		writeJSON(w, http.StatusCreated, map[string]any{"ok": true})
		return
	}
	if errs := req.validate(time.Now()); len(errs) > 0 {
		fieldErrors(w, errs)
		return
	}
	english := vcTests[req.EnglishTest]
	if req.EnglishTest != "none" {
		english += " " + req.EnglishScore
	}
	refused := "No"
	if req.Refused == "yes" {
		refused = "Yes"
		if req.RefusalNote != "" {
			refused += ": " + req.RefusalNote
		}
	}
	e := &store.Enquiry{
		Name: req.Name, Email: req.Email, Phone: req.Phone,
		Country: vcCountries[req.Country], Course: vcLevels[req.Level], VisaType: "Student Visa", Source: "visa-check",
		Tracking: req.Tracking.clean("website", s.ownHost()),
		Details: []store.Detail{
			{Label: "Date of birth", Value: req.DateOfBirth},
			{Label: "Highest qualification", Value: vcQualifications[req.Qualification]},
			{Label: "GPA / percentage", Value: req.Grade},
			{Label: "English test", Value: english},
			{Label: "Preferred country", Value: vcCountries[req.Country]},
			{Label: "Course level", Value: vcLevels[req.Level]},
			{Label: "Budget", Value: vcBudgets[req.Budget]},
			{Label: "Previous visa refusal", Value: refused},
			{Label: "Plans to go", Value: vcIntakes[req.Intake]},
			{Label: "Heard about us", Value: vcSources[req.HeardFrom]},
		},
	}
	if err := s.store.CreateEnquiry(r.Context(), e); err != nil {
		s.serverError(w, "create visa check", err)
		return
	}
	s.addDraftInterest(r.Context(), *e, draftInterest{
		Service: "Student Visa", Country: e.Country, Level: vcLevels[req.Level],
		Notes: "From the Free Visa Check. Plans to go: " + vcIntakes[req.Intake] + ". Budget: " + vcBudgets[req.Budget] + ".",
	})
	s.log.Info("visa check received", "id", e.ID)
	s.notifyEnquiry(*e)
	writeJSON(w, http.StatusCreated, map[string]any{"ok": true, "id": e.ID})
}
