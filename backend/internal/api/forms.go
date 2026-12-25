package api

import (
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/rraj78502/Kansas/backend/internal/store"
)

// ---------- Tracking ----------

// trackingInput is where a visitor came from, as the browser saw it on their
// first page (see frontend lib/tracking.ts). Every value is cleaned before use.
type trackingInput struct {
	Campaign    string `json:"campaign"`
	UTMSource   string `json:"utmSource"`
	UTMMedium   string `json:"utmMedium"`
	UTMCampaign string `json:"utmCampaign"`
	Referrer    string `json:"referrer"`
	Landing     string `json:"landing"`
	Channel     string `json:"channel"`
}

var tagJunk = regexp.MustCompile(`[^a-z0-9._-]+`)

// cleanTag lower-cases a campaign tag and keeps letters, digits, dot, dash and underscore.
func cleanTag(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	s = strings.ReplaceAll(s, " ", "-")
	s = strings.Trim(tagJunk.ReplaceAllString(s, ""), "-.")
	if len(s) > 80 {
		s = s[:80]
	}
	return s
}

// clean turns browser-supplied tracking into stored values. fallbackChannel is
// used when the browser didn't say (or said something unknown).
func (t trackingInput) clean(fallbackChannel string, ownHost string) store.Tracking {
	out := store.Tracking{
		Campaign:    cleanTag(t.Campaign),
		UTMSource:   cleanTag(t.UTMSource),
		UTMMedium:   cleanTag(t.UTMMedium),
		UTMCampaign: cleanTag(t.UTMCampaign),
		Channel:     fallbackChannel,
	}
	if ch := cleanTag(t.Channel); ch == "link" || ch == "qr" || ch == "embed" || ch == "website" {
		out.Channel = ch
	}
	if t.Referrer != "" {
		ref := t.Referrer
		if !strings.Contains(ref, "://") {
			ref = "https://" + ref
		}
		if u, err := url.Parse(ref); err == nil {
			host := strings.TrimPrefix(strings.ToLower(u.Hostname()), "www.")
			if len(host) <= 120 && host != ownHost && !strings.ContainsAny(host, " /\\") {
				out.ReferrerHost = host
			}
		}
	}
	if p := strings.TrimSpace(t.Landing); strings.HasPrefix(p, "/") && !strings.HasPrefix(p, "//") {
		if i := strings.IndexAny(p, "?#"); i >= 0 {
			p = p[:i]
		}
		if len(p) <= 200 && utf8.ValidString(p) {
			out.LandingPath = p
		}
	}
	return out
}

// ownHost is the site's own host name, so internal links aren't counted as referrers.
func (s *Server) ownHost() string {
	if u, err := url.Parse(s.cfg.PublicURL); err == nil {
		return strings.TrimPrefix(strings.ToLower(u.Hostname()), "www.")
	}
	return ""
}

// ---------- Field presets ----------

// fieldPreset is a ready-made question with fixed choices, offered in the form builder.
type fieldPreset struct {
	Key     string   `json:"key"`
	Type    string   `json:"type"`
	Label   string   `json:"label"`
	Options []string `json:"options,omitempty"`
}

var englishOptions = []string{"Not taken yet", "IELTS below 5.5", "IELTS 5.5", "IELTS 6.0", "IELTS 6.5", "IELTS 7.0 or more",
	"PTE below 50", "PTE 50–57", "PTE 58–64", "PTE 65 or more", "Other test"}

// intakeOptions lists the next intakes (the usual Jan, Feb, May, Jul and Sep
// starts) for 18 months from now, then "Not sure yet".
func intakeOptions(now time.Time) []string {
	var out []string
	t := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, time.UTC).AddDate(0, 1, 0)
	for i := 0; i < 18; i++ {
		if m := t.AddDate(0, i, 0); slices.Contains([]time.Month{1, 2, 5, 7, 9}, m.Month()) {
			out = append(out, m.Format("Jan 2006"))
		}
	}
	return append(out, "Not sure yet")
}

var (
	intakeRe = regexp.MustCompile(`^(Jan|Feb|May|Jul|Sep) 20\d\d$`)
	numberRe = regexp.MustCompile(`^-?\d{1,12}(\.\d{1,4})?$`)
)

// presets are the ready-made questions. services are the names of the public
// services, the choices of the "service" preset.
func presets(now time.Time, services []string) []fieldPreset {
	return []fieldPreset{
		{Key: "service", Type: "select", Label: "What can we help you with?", Options: services},
		{Key: "country", Type: "select", Label: "Country you want to study in", Options: []string{"United Kingdom", "USA", "Australia", "Canada", "India", "Not sure yet"}},
		{Key: "course", Type: "text", Label: "Course or subject"},
		{Key: "level", Type: "select", Label: "Study level", Options: []string{"Diploma", "Bachelor's", "Master's", "PhD", "Foundation / pathway"}},
		{Key: "intake", Type: "select", Label: "When do you want to start?", Options: intakeOptions(now)},
		{Key: "english", Type: "select", Label: "IELTS / PTE score", Options: englishOptions},
		{Key: "qualification", Type: "select", Label: "Highest qualification", Options: []string{"SEE / SLC", "+2 / A-Level", "Diploma", "Bachelor's degree", "Master's degree", "Other"}},
	}
}

func presetByKey(key string, now time.Time, services []string) (fieldPreset, bool) {
	for _, p := range presets(now, services) {
		if p.Key == key {
			return p, true
		}
	}
	return fieldPreset{}, false
}

// resolve fills a field's options from its preset, so the stored form never
// holds stale intake dates.
func resolveFields(fields []store.FormField, now time.Time, services []string) []store.FormField {
	out := make([]store.FormField, len(fields))
	for i, f := range fields {
		if p, ok := presetByKey(f.Preset, now, services); ok && (len(p.Options) > 0 || p.Key == "service") {
			f.Options = p.Options
		}
		out[i] = f
	}
	return out
}

// ---------- Form definitions ----------

var (
	fieldTypes  = []string{"text", "textarea", "email", "phone", "number", "date", "select", "radio", "checkboxes", "consent"}
	choiceTypes = []string{"select", "radio", "checkboxes"}
	fieldKeyRe  = regexp.MustCompile(`^[a-z][a-z0-9_]{0,39}$`)
	slugRe      = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{1,60}$`)
	// Answers to these keys go into the enquiry's own columns.
	columnKeys = map[string]string{"name": "text", "email": "email", "phone": "phone", "message": "textarea", "country": "", "course": ""}
)

const (
	maxFields  = 30
	maxOptions = 50
)

type formRequest struct {
	Slug           string            `json:"slug"`
	Name           string            `json:"name"`
	Title          string            `json:"title"`
	Intro          string            `json:"intro"`
	Fields         []store.FormField `json:"fields"`
	SubmitLabel    string            `json:"submitLabel"`
	SuccessMessage string            `json:"successMessage"`
	DefaultSource  string            `json:"defaultSource"`
	Active         bool              `json:"active"`
}

func trimTo(s string, n int) string {
	s = strings.TrimSpace(s)
	if utf8.RuneCountInString(s) > n {
		s = string([]rune(s)[:n])
	}
	return s
}

// normalise cleans a form from the builder and returns field errors.
// Name and phone are always on the form and always required.
func (req *formRequest) normalise() (store.LeadForm, map[string]string) {
	errs := map[string]string{}
	f := store.LeadForm{
		Slug:           strings.ToLower(strings.TrimSpace(req.Slug)),
		Name:           trimTo(req.Name, 120),
		Title:          trimTo(req.Title, 160),
		Intro:          trimTo(req.Intro, 1000),
		SubmitLabel:    trimTo(req.SubmitLabel, 40),
		SuccessMessage: trimTo(req.SuccessMessage, 500),
		DefaultSource:  cleanTag(req.DefaultSource),
		Active:         req.Active,
	}
	if f.Name == "" {
		errs["name"] = "Give the form a name."
	}
	if f.Title == "" {
		f.Title = f.Name
	}
	if !slugRe.MatchString(f.Slug) {
		errs["slug"] = "Use 2–61 lower-case letters, numbers and dashes."
	}
	if f.SubmitLabel == "" {
		f.SubmitLabel = "Submit"
	}
	if f.SuccessMessage == "" {
		f.SuccessMessage = "Thank you! A counsellor will contact you soon."
	}
	if len(req.Fields) > maxFields {
		errs["fields"] = fmt.Sprintf("A form can have up to %d questions.", maxFields)
		return f, errs
	}
	seen := map[string]bool{}
	for i, in := range req.Fields {
		fl := store.FormField{
			Key:         strings.TrimSpace(in.Key),
			Type:        in.Type,
			Label:       trimTo(in.Label, 120),
			Required:    in.Required,
			Placeholder: trimTo(in.Placeholder, 120),
			Help:        trimTo(in.Help, 300),
			Preset:      in.Preset,
		}
		at := fmt.Sprintf("fields.%d", i)
		if !fieldKeyRe.MatchString(fl.Key) || seen[fl.Key] {
			errs[at] = "Each question needs its own key (lower-case letters, numbers and _)."
			continue
		}
		seen[fl.Key] = true
		if !slices.Contains(fieldTypes, fl.Type) {
			errs[at] = "Unknown question type."
			continue
		}
		if want, ok := columnKeys[fl.Key]; ok && want != "" && fl.Type != want {
			errs[at] = fmt.Sprintf("The %s question must be of type %s.", fl.Key, want)
			continue
		}
		if fl.Label == "" {
			errs[at] = "Every question needs a label."
			continue
		}
		if fl.Preset != "" {
			if p, ok := presetByKey(fl.Preset, time.Now(), nil); !ok || p.Type != fl.Type {
				fl.Preset = ""
			}
		}
		if slices.Contains(choiceTypes, fl.Type) && fl.Preset == "" {
			for _, o := range in.Options {
				if o = trimTo(o, 120); o != "" && !slices.Contains(fl.Options, o) {
					fl.Options = append(fl.Options, o)
				}
			}
			if len(fl.Options) == 0 {
				errs[at] = "Add at least one choice."
				continue
			}
			if len(fl.Options) > maxOptions {
				errs[at] = fmt.Sprintf("Up to %d choices.", maxOptions)
				continue
			}
		}
		if fl.Key == "name" || fl.Key == "phone" {
			fl.Required = true
		}
		f.Fields = append(f.Fields, fl)
	}
	// Name and phone are always asked: counsellors follow up by phone.
	if !seen["phone"] {
		f.Fields = append([]store.FormField{{Key: "phone", Type: "phone", Label: "Phone number", Required: true}}, f.Fields...)
	}
	if !seen["name"] {
		f.Fields = append([]store.FormField{{Key: "name", Type: "text", Label: "Full name", Required: true}}, f.Fields...)
	}
	return f, errs
}

// ---------- Admin handlers ----------

func (s *Server) listForms(w http.ResponseWriter, r *http.Request) {
	items, err := s.store.ListForms(r.Context())
	if err != nil {
		s.serverError(w, "list forms", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items, "presets": presets(time.Now(), s.publicServiceNames(r.Context()))})
}

func (s *Server) getForm(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	f, err := s.store.GetForm(r.Context(), id)
	if s.notFoundOr(w, err, "get form") {
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"form": f, "presets": presets(time.Now(), s.publicServiceNames(r.Context()))})
}

func (s *Server) saveForm(w http.ResponseWriter, r *http.Request) {
	var id int64
	if r.PathValue("id") != "" {
		var ok bool
		if id, ok = pathID(w, r); !ok {
			return
		}
	}
	var req formRequest
	if !decodeJSONMax(w, r, &req, 256<<10) {
		return
	}
	f, errs := req.normalise()
	if len(errs) > 0 {
		fieldErrors(w, errs)
		return
	}
	f.ID = id
	err := s.store.SaveForm(r.Context(), &f, currentUser(r).ID)
	if errors.Is(err, store.ErrConflict) {
		fieldErrors(w, map[string]string{"slug": "Another form already uses this link."})
		return
	}
	if s.notFoundOr(w, err, "save form") {
		return
	}
	status := http.StatusOK
	if id == 0 {
		status = http.StatusCreated
	}
	writeJSON(w, status, map[string]any{"form": f})
}

func (s *Server) duplicateForm(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	src, err := s.store.GetForm(r.Context(), id)
	if s.notFoundOr(w, err, "get form") {
		return
	}
	cp := src
	cp.ID, cp.Active = 0, false
	cp.Name = trimTo("Copy of "+src.Name, 120)
	for n := 2; n < 100; n++ {
		cp.Slug = fmt.Sprintf("%s-%d", strings.TrimRight(src.Slug[:min(len(src.Slug), 56)], "-"), n)
		err = s.store.SaveForm(r.Context(), &cp, currentUser(r).ID)
		if !errors.Is(err, store.ErrConflict) {
			break
		}
	}
	if err != nil {
		s.serverError(w, "duplicate form", err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"form": cp})
}

func (s *Server) deleteForm(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	err := s.store.DeleteForm(r.Context(), id)
	if errors.Is(err, store.ErrConflict) {
		writeJSON(w, http.StatusConflict, map[string]string{"error": "This form has leads, so it can't be deleted. Switch it off instead."})
		return
	}
	if s.notFoundOr(w, err, "delete form") {
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// ---------- Public handlers ----------

// publicForm is what visitors see: no internal name or counts.
type publicForm struct {
	Slug           string            `json:"slug"`
	Title          string            `json:"title"`
	Intro          string            `json:"intro"`
	Fields         []store.FormField `json:"fields"`
	SubmitLabel    string            `json:"submitLabel"`
	SuccessMessage string            `json:"successMessage"`
}

func (s *Server) activeForm(w http.ResponseWriter, r *http.Request) (store.LeadForm, bool) {
	f, err := s.store.GetFormBySlug(r.Context(), r.PathValue("slug"))
	if err == nil && !f.Active {
		err = store.ErrNotFound
	}
	if s.notFoundOr(w, err, "get form") {
		return f, false
	}
	f.Fields = resolveFields(f.Fields, time.Now(), s.publicServiceNames(r.Context()))
	return f, true
}

func (s *Server) publicGetForm(w http.ResponseWriter, r *http.Request) {
	f, ok := s.activeForm(w, r)
	if !ok {
		return
	}
	writeJSON(w, http.StatusOK, publicForm{Slug: f.Slug, Title: f.Title, Intro: f.Intro, Fields: f.Fields, SubmitLabel: f.SubmitLabel, SuccessMessage: f.SuccessMessage})
}

type submitRequest struct {
	Answers  map[string]any `json:"answers"`
	Tracking trackingInput  `json:"tracking"`
	Website  string         `json:"website"` // honeypot
}

// answerText turns one submitted answer into text and checks it against the field.
func answerText(fl store.FormField, raw any) (string, string) {
	var v string
	var list []string
	switch x := raw.(type) {
	case nil:
	case string:
		v = strings.TrimSpace(x)
	case bool:
		if x {
			v = "yes"
		}
	case float64:
		v = strings.TrimSuffix(strings.TrimRight(fmt.Sprintf("%f", x), "0"), ".")
	case []any:
		for _, it := range x {
			if str, ok := it.(string); ok && strings.TrimSpace(str) != "" {
				list = append(list, strings.TrimSpace(str))
			}
		}
	default:
		return "", "Invalid answer."
	}
	if fl.Type == "checkboxes" {
		for _, it := range list {
			if !slices.Contains(fl.Options, it) {
				return "", "Choose from the list."
			}
		}
		v = strings.Join(list, ", ")
	}
	if v == "" {
		if fl.Required {
			if fl.Type == "consent" {
				return "", "Please tick this box to continue."
			}
			return "", "This is required."
		}
		return "", ""
	}
	max := 200
	if fl.Type == "textarea" {
		max = 2000
	}
	if utf8.RuneCountInString(v) > max {
		return "", fmt.Sprintf("Please keep this under %d characters.", max)
	}
	switch fl.Type {
	case "email":
		v = strings.ToLower(v)
		if !validEmail(v) {
			return "", "Please enter a valid email address."
		}
	case "phone":
		if !phoneRe.MatchString(v) {
			return "", "Please enter a valid phone number."
		}
	case "number":
		if !numberRe.MatchString(v) {
			return "", "Please enter a number."
		}
	case "date":
		if _, err := time.Parse("2006-01-02", v); err != nil {
			return "", "Please enter a date."
		}
	case "select", "radio":
		ok := slices.Contains(fl.Options, v) || (fl.Preset == "intake" && intakeRe.MatchString(v))
		if !ok {
			return "", "Choose from the list."
		}
	case "consent":
		if v != "yes" {
			return "", "Invalid answer."
		}
		v = "Agreed: " + fl.Label
	}
	return v, ""
}

func (s *Server) submitForm(w http.ResponseWriter, r *http.Request) {
	var req submitRequest
	if !decodeJSONMax(w, r, &req, 64<<10) {
		return
	}
	if req.Website != "" {
		writeJSON(w, http.StatusCreated, map[string]any{"ok": true})
		return
	}
	f, ok := s.activeForm(w, r)
	if !ok {
		return
	}
	e := &store.Enquiry{Source: "form", FormID: &f.ID}
	errs := map[string]string{}
	draft := draftInterest{}
	for _, fl := range f.Fields {
		v, msg := answerText(fl, req.Answers[fl.Key])
		if msg != "" {
			errs[fl.Key] = msg
			continue
		}
		switch fl.Key {
		case "name":
			if n := utf8.RuneCountInString(v); n < 2 || n > 120 {
				errs[fl.Key] = "Please enter your full name."
			}
			e.Name = v
		case "email":
			e.Email = v
		case "phone":
			e.Phone = v
		case "message":
			e.Message = v
		case "country":
			e.Country = trimTo(v, 100)
		case "course":
			e.Course = trimTo(v, 100)
		default:
			if v != "" {
				e.Details = append(e.Details, store.Detail{Label: fl.Label, Value: v})
			}
			switch fl.Preset {
			case "service":
				draft.Service = v
			case "level":
				draft.Level = v
			case "intake":
				draft.Intake = intakeMonth(v)
			}
		}
	}
	if len(errs) > 0 {
		fieldErrors(w, errs)
		return
	}
	e.Tracking = req.Tracking.clean("link", s.ownHost())
	if e.Campaign == "" {
		e.Campaign = f.DefaultSource
	}
	if err := s.store.CreateEnquiry(r.Context(), e); err != nil {
		s.serverError(w, "create form enquiry", err)
		return
	}
	e.FormName = f.Name
	draft.Country, draft.Course = e.Country, e.Course
	if draft.Service != "" || draft.Country != "" || draft.Course != "" || draft.Level != "" || draft.Intake != "" {
		s.addDraftInterest(r.Context(), *e, draft)
	}
	s.log.Info("form enquiry received", "id", e.ID, "form", f.Slug, "campaign", e.Campaign)
	s.notifyEnquiry(*e)
	writeJSON(w, http.StatusCreated, map[string]any{"ok": true, "message": f.SuccessMessage})
}
