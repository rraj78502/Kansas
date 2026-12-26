package api

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/rraj78502/Kansas/backend/internal/notify"
	"github.com/rraj78502/Kansas/backend/internal/store"
)

// Visa stage. See docs/plans/visa-stage.md.

// What to bring, prefilled per appointment kind (staff can change it).
var appointmentBring = map[string]string{
	"biometrics": "Passport, appointment confirmation and the visa application printout.",
	"medical":    "Passport, appointment letter and passport photos if the clinic asks for them.",
	"submission": "Passport and every original document on your checklist, in the order your counsellor gave you.",
	"interview":  "Passport, offer and CAS/CoE, proof of money, and your academic documents.",
	"other":      "",
}

func validDay(s *string) bool { return s == nil || *s == "" || dayRe.MatchString(*s) }

func nepalDay(t time.Time) string { return t.In(nepal).Format("2006-01-02") }

// ---------- Staff ----------

func (s *Server) applicationVisa(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	ctx := r.Context()
	app, err := s.store.GetApplication(ctx, id)
	if s.notFoundOr(w, err, "get application") {
		return
	}
	var visa *store.Visa
	if v, err := s.store.VisaForApplication(ctx, id); err == nil {
		visa = &v
	} else if !errors.Is(err, store.ErrNotFound) {
		s.serverError(w, "get visa", err)
		return
	}
	next, err := s.nextStep(ctx, app, true)
	if err != nil {
		s.serverError(w, "next step", err)
		return
	}
	types, err := s.store.ListDocumentTypes(ctx)
	if err != nil {
		s.serverError(w, "document types", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"visa": visa, "next": next, "tools": s.toolsSettings(ctx), "bring": appointmentBring, "types": types})
}

func (s *Server) startVisa(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	v, err := s.store.EnsureVisa(r.Context(), id)
	if s.notFoundOr(w, err, "start visa") {
		return
	}
	writeJSON(w, http.StatusOK, v)
}

type visaRequest struct {
	LodgedOn       *string           `json:"lodgedOn"`
	PlannedLodgeOn *string           `json:"plannedLodgeOn"`
	Reference      *string           `json:"reference"`
	FundsNote      *string           `json:"fundsNote"`
	Notes          *string           `json:"notes"`
	Funds          *store.FundsInput `json:"funds"`
	FundsChecked   *bool             `json:"fundsChecked"`
}

func trimPtr(p *string, n int) *string {
	if p == nil {
		return nil
	}
	v := trimTo(*p, n)
	return &v
}

func (s *Server) updateVisa(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	var req visaRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	errs := map[string]string{}
	if !validDay(req.LodgedOn) {
		errs["lodgedOn"] = "Use a valid date."
	} else if req.LodgedOn != nil && *req.LodgedOn > nepalDay(time.Now()) {
		errs["lodgedOn"] = "This date is in the future."
	}
	if !validDay(req.PlannedLodgeOn) {
		errs["plannedLodgeOn"] = "Use a valid date."
	}
	if f := req.Funds; f != nil {
		if !slices.Contains([]string{"", "uk", "au"}, f.Scheme) {
			errs["funds"] = "Choose UK, Australia or notes only."
		}
		for _, n := range []float64{f.Fee, f.Paid, f.AuFee, f.Travel} {
			if n < 0 || n > 10_000_000 {
				errs["funds"] = "Amounts must be between 0 and 10,000,000."
			}
		}
		if f.Months < 0 || f.Months > 24 || f.Children < 0 || f.Children > 10 {
			errs["funds"] = "Check the months and children."
		}
	}
	if len(errs) > 0 {
		fieldErrors(w, errs)
		return
	}
	u := store.VisaUpdate{LodgedOn: req.LodgedOn, PlannedLodgeOn: req.PlannedLodgeOn, Reference: trimPtr(req.Reference, 100),
		FundsNote: trimPtr(req.FundsNote, 1000), Notes: trimPtr(req.Notes, 4000), Funds: req.Funds, FundsChecked: req.FundsChecked}
	v, err := s.store.UpdateVisa(r.Context(), id, u, currentUser(r).ID)
	if s.notFoundOr(w, err, "update visa") {
		return
	}
	writeJSON(w, http.StatusOK, v)
}

type appointmentRequest struct {
	Kind        string `json:"kind"`
	StartsAt    string `json:"startsAt"` // "YYYY-MM-DDTHH:MM", Nepal time
	Place       string `json:"place"`
	Bring       string `json:"bring"`
	StudentNote string `json:"studentNote"`
	Status      string `json:"status"`
}

func (req appointmentRequest) toAppointment() (store.VisaAppointment, map[string]string) {
	errs := map[string]string{}
	a := store.VisaAppointment{Kind: req.Kind, Place: trimTo(req.Place, 200), Bring: trimTo(req.Bring, 1000),
		StudentNote: trimTo(req.StudentNote, 1000), Status: req.Status}
	if a.Status == "" {
		a.Status = "booked"
	}
	if !slices.Contains(store.AppointmentKinds, a.Kind) {
		errs["kind"] = "Choose the kind of appointment."
	}
	if !slices.Contains(store.AppointmentState, a.Status) {
		errs["status"] = "Choose a status."
	}
	t, err := time.ParseInLocation("2006-01-02T15:04", strings.TrimSpace(req.StartsAt), nepal)
	if err != nil {
		errs["startsAt"] = "Enter the date and time."
	} else if t.Before(time.Now().AddDate(-1, 0, 0)) || t.After(time.Now().AddDate(2, 0, 0)) {
		errs["startsAt"] = "Check the date."
	}
	a.StartsAt = t
	return a, errs
}

func (s *Server) addVisaAppointment(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	var req appointmentRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	a, errs := req.toAppointment()
	if len(errs) > 0 {
		fieldErrors(w, errs)
		return
	}
	a.VisaID = id
	if s.notFoundOr(w, s.store.SaveVisaAppointment(r.Context(), &a, currentUser(r).ID), "add appointment") {
		return
	}
	writeJSON(w, http.StatusCreated, a)
}

func (s *Server) updateVisaAppointment(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	old, err := s.store.GetVisaAppointment(r.Context(), id)
	if s.notFoundOr(w, err, "get appointment") {
		return
	}
	var req appointmentRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	a, errs := req.toAppointment()
	if len(errs) > 0 {
		fieldErrors(w, errs)
		return
	}
	a.ID, a.VisaID = id, old.VisaID
	if s.notFoundOr(w, s.store.SaveVisaAppointment(r.Context(), &a, currentUser(r).ID), "update appointment") {
		return
	}
	writeJSON(w, http.StatusOK, a)
}

func (s *Server) deleteVisaAppointment(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	if s.notFoundOr(w, s.store.DeleteVisaAppointment(r.Context(), id, currentUser(r).ID), "delete appointment") {
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

type requestRequest struct {
	ReceivedOn  string  `json:"receivedOn"`
	DueOn       string  `json:"dueOn"`
	Summary     string  `json:"summary"`
	StudentText string  `json:"studentText"`
	Status      string  `json:"status"`
	AnsweredOn  *string `json:"answeredOn"`
	TypeIDs     []int64 `json:"typeIds"`
}

func (req requestRequest) toRequest() (store.VisaRequest, map[string]string) {
	errs := map[string]string{}
	v := store.VisaRequest{ReceivedOn: req.ReceivedOn, DueOn: req.DueOn, Summary: trimTo(req.Summary, 500), StudentText: trimTo(req.StudentText, 1000),
		Status: req.Status, AnsweredOn: req.AnsweredOn}
	if v.Status == "" {
		v.Status = "open"
	}
	if !slices.Contains([]string{"open", "answered", "closed"}, v.Status) {
		errs["status"] = "Choose a status."
	}
	if !dayRe.MatchString(v.ReceivedOn) {
		errs["receivedOn"] = "When did the request arrive?"
	} else if v.ReceivedOn > nepalDay(time.Now()) {
		errs["receivedOn"] = "This date is in the future."
	}
	if !dayRe.MatchString(v.DueOn) {
		errs["dueOn"] = "Enter the deadline from the letter."
	} else if v.DueOn < v.ReceivedOn {
		errs["dueOn"] = "The deadline is before the request arrived."
	}
	if len([]rune(v.Summary)) < 3 {
		errs["summary"] = "Say what the visa office asked for."
	}
	if !validDay(v.AnsweredOn) {
		errs["answeredOn"] = "Use a valid date."
	}
	if len(req.TypeIDs) > 10 {
		errs["typeIds"] = "At most 10 documents."
	}
	seen := map[int64]bool{}
	for _, t := range req.TypeIDs {
		if !seen[t] {
			seen[t] = true
			v.TypeIDs = append(v.TypeIDs, t)
		}
	}
	return v, errs
}

func (s *Server) saveVisaRequestErr(w http.ResponseWriter, err error) bool {
	var fe *store.FieldError
	if errors.As(err, &fe) {
		fieldErrors(w, map[string]string{fe.Field: fe.Msg})
		return true
	}
	return s.notFoundOr(w, err, "save visa request")
}

func (s *Server) addVisaRequest(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	var req requestRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	v, errs := req.toRequest()
	if len(errs) > 0 {
		fieldErrors(w, errs)
		return
	}
	v.VisaID, v.Status = id, "open"
	if s.saveVisaRequestErr(w, s.store.SaveVisaRequest(r.Context(), &v, currentUser(r).ID)) {
		return
	}
	writeJSON(w, http.StatusCreated, v)
}

func (s *Server) updateVisaRequest(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	old, err := s.store.GetVisaRequest(r.Context(), id)
	if s.notFoundOr(w, err, "get visa request") {
		return
	}
	var req requestRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	v, errs := req.toRequest()
	if len(errs) > 0 {
		fieldErrors(w, errs)
		return
	}
	v.ID, v.VisaID = id, old.VisaID
	if s.saveVisaRequestErr(w, s.store.SaveVisaRequest(r.Context(), &v, currentUser(r).ID)) {
		return
	}
	writeJSON(w, http.StatusOK, v)
}

func (s *Server) recordVisaDecision(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	var d store.VisaDecision
	if !decodeJSON(w, r, &d) {
		return
	}
	d.Conditions, d.RefusalReason = trimTo(d.Conditions, 2000), trimTo(d.RefusalReason, 2000)
	errs := map[string]string{}
	if _, ok := store.VisaDecisions[d.Decision]; !ok {
		errs["decision"] = "Choose granted, refused or withdrawn."
	}
	if !dayRe.MatchString(d.DecidedOn) {
		errs["decidedOn"] = "Enter the date on the decision letter."
	} else if d.DecidedOn > nepalDay(time.Now()) {
		errs["decidedOn"] = "This date is in the future."
	}
	for k, v := range map[string]*string{"validFrom": d.ValidFrom, "validTo": d.ValidTo, "enterBy": d.EnterBy, "reviewDeadline": d.ReviewDeadline} {
		if !validDay(v) {
			errs[k] = "Use a valid date."
		}
	}
	if d.ValidFrom != nil && d.ValidTo != nil && *d.ValidFrom != "" && *d.ValidTo != "" && *d.ValidTo < *d.ValidFrom {
		errs["validTo"] = "The visa ends before it starts."
	}
	if d.Decision == "refused" && len([]rune(d.RefusalReason)) < 5 {
		errs["refusalReason"] = "Summarise the reason in the letter (staff only)."
	}
	if len(errs) > 0 {
		fieldErrors(w, errs)
		return
	}
	ctx := r.Context()
	v, err := s.store.RecordVisaDecision(ctx, id, d, currentUser(r).ID)
	if s.notFoundOr(w, err, "record visa decision") {
		return
	}
	if d.Decision == "refused" {
		s.alertRefusal(ctx, v)
	}
	writeJSON(w, http.StatusOK, v)
}

// alertRefusal emails Managers and the owner. The dashboard shows refusals too,
// so this is best effort.
func (s *Server) alertRefusal(ctx context.Context, v store.Visa) {
	if s.mailer == nil || !s.mailer.Configured() {
		return
	}
	to, err := s.store.RefusalRecipients(ctx, v.ApplicationID)
	if err != nil || len(to) == 0 {
		if err != nil {
			s.log.Error("refusal recipients", "err", err)
		}
		return
	}
	link := fmt.Sprintf("%s/admin/applications/%d", strings.TrimRight(s.cfg.PublicURL, "/"), v.ApplicationID)
	body := fmt.Sprintf("A visa refusal was recorded for an application to %s (decided %s).\n\nPlease make sure the student is called and the letter is gone through with them.\n\nOpen the application: %s\n",
		v.Country, *v.DecidedOn, link)
	if err := s.mailer.Send(ctx, notify.Message{To: to, Subject: "Visa refused: please follow up", Body: body}); err != nil {
		s.log.Error("send refusal alert", "err", err)
	}
}

func (s *Server) visaWeek(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	u := currentUser(r)
	full := u.Can("visas.manage")
	now := time.Now().In(nepal)
	from := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, nepal)
	days := 7
	if n, err := strconv.Atoi(q.Get("days")); err == nil && n >= 1 && n <= 31 {
		days = n
	}
	if !full {
		days = 1 // front desk: today only
	}
	var owner int64
	if q.Get("owner") == "me" {
		owner = u.ID
	} else if n, err := strconv.ParseInt(q.Get("owner"), 10, 64); err == nil {
		owner = n
	}
	week, err := s.store.VisaWeekView(r.Context(), from, from.AddDate(0, 0, days), owner)
	if err != nil {
		s.serverError(w, "visa week", err)
		return
	}
	if !full {
		for i := range week.Appointments {
			week.Appointments[i].OwnerName = ""
		}
		week.Missed, week.Requests, week.Delayed, week.Refused = []store.WeekAppointment{}, []store.WeekRequest{}, []store.WeekWaiting{}, []store.WeekDecision{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"week": week, "days": days, "full": full})
}

func (s *Server) listVisaWaits(w http.ResponseWriter, r *http.Request) {
	list, err := s.store.ListVisaWaits(r.Context())
	if err != nil {
		s.serverError(w, "visa waits", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": list})
}

func (s *Server) saveVisaWaits(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Items []store.VisaWait `json:"items"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	seen := map[string]bool{}
	clean := []store.VisaWait{}
	for i, it := range req.Items {
		it.Country = trimTo(it.Country, 60)
		if it.Country == "" {
			continue
		}
		key := store.NormaliseCountry(it.Country)
		if seen[key] {
			fieldErrors(w, map[string]string{fmt.Sprintf("items.%d", i): it.Country + " is listed twice."})
			return
		}
		seen[key] = true
		if it.UsualDays < 1 || it.UsualDays > 365 {
			fieldErrors(w, map[string]string{fmt.Sprintf("items.%d", i): "Days must be between 1 and 365."})
			return
		}
		clean = append(clean, it)
	}
	if err := s.store.SaveVisaWaits(r.Context(), clean); err != nil {
		if errors.Is(err, store.ErrConflict) {
			fieldErrors(w, map[string]string{"items": "A country is listed twice."})
			return
		}
		s.serverError(w, "save visa waits", err)
		return
	}
	s.listVisaWaits(w, r)
}

// ---------- Next step ----------

// NextStep is the one thing to do next on an application. Href is a site path.
type NextStep struct {
	Kind string  `json:"kind"`
	Text string  `json:"text"`
	Href string  `json:"href"`
	Due  *string `json:"due,omitempty"`
	Late bool    `json:"late,omitempty"`
}

var finishedStages = []string{"visa_refused", "withdrawn", "enrolled", "departed"}

func shortDate(day string) string {
	t, err := time.Parse("2006-01-02", day)
	if err != nil {
		return day
	}
	return t.Format("Mon 2 Jan")
}

func listWords(names []string) string {
	switch len(names) {
	case 0:
		return ""
	case 1:
		return names[0]
	case 2:
		return names[0] + " and " + names[1]
	}
	return fmt.Sprintf("%s, %s and %d more", names[0], names[1], len(names)-2)
}

// practiceKind returns the interview practice that fits a country, if any.
func practiceKind(country string) string {
	switch store.NormaliseCountry(country) {
	case "united kingdom":
		return "uk_visa"
	case "australia":
		return "au_gs"
	case "usa":
		return "us_f1"
	}
	return ""
}

// nextStep works out the next action for one application, worded for the
// student or for staff. nil when there is nothing to do.
func (s *Server) nextStep(ctx context.Context, app store.Application, staff bool) (*NextStep, error) {
	if slices.Contains(finishedStages, app.Stage) {
		return nil, nil
	}
	today := nepalDay(time.Now())
	docsHref, visaHref := "/account/documents", "/account/visa"
	if staff {
		docsHref = fmt.Sprintf("/admin/applications/%d#documents", app.ID)
		visaHref = fmt.Sprintf("/admin/applications/%d#visa", app.ID)
	}
	var visa *store.Visa
	if v, err := s.store.VisaForApplication(ctx, app.ID); err == nil {
		visa = &v
	} else if !errors.Is(err, store.ErrNotFound) {
		return nil, err
	}
	// 1. Requests from the visa office
	if visa != nil {
		for _, rq := range visa.Requests {
			if rq.Status != "open" {
				continue
			}
			due := rq.DueOn
			late := rq.DueOn < today
			text := "The visa office asked for more information by " + shortDate(rq.DueOn) + "."
			if late {
				text = "The deadline for the visa office's request was " + shortDate(rq.DueOn) + "."
			}
			if staff {
				text = "Visa office request due " + shortDate(rq.DueOn) + ": " + rq.Summary
			}
			return &NextStep{Kind: "request", Text: text, Href: docsHref, Due: &due, Late: late}, nil
		}
	}
	docs, err := s.store.ApplicationDocuments(ctx, app.ID)
	if err != nil {
		return nil, err
	}
	var rejected, missing, review []string
	at := slices.Index(store.StagePath, app.Stage)
	for _, d := range docs.Items {
		switch {
		case d.Status == "rejected":
			rejected = append(rejected, d.Name)
		case d.Status == "uploaded":
			review = append(review, d.Name)
		case d.Status == "missing" && d.Required && d.Stage != "" && slices.Index(store.StagePath, d.Stage) <= at:
			missing = append(missing, d.Name)
		}
	}
	// 2. Documents to send again
	if len(rejected) > 0 {
		text := "Send a new copy of your " + listWords(rejected) + "."
		if staff {
			text = "Waiting for a new copy of " + listWords(rejected) + "."
		}
		return &NextStep{Kind: "resend", Text: text, Href: docsHref}, nil
	}
	if staff && len(review) > 0 {
		return &NextStep{Kind: "review", Text: "Review " + listWords(review) + ".", Href: docsHref}, nil
	}
	// 3. An appointment within 7 days
	if visa != nil {
		soon := time.Now().AddDate(0, 0, 7)
		for _, ap := range visa.Appointments {
			if ap.Status == "booked" && ap.StartsAt.After(time.Now().Add(-2*time.Hour)) && ap.StartsAt.Before(soon) {
				due := nepalDay(ap.StartsAt)
				text := store.AppointmentWord(ap.Kind) + " on " + ap.StartsAt.In(nepal).Format("Mon 2 Jan at 15:04")
				if ap.Place != "" {
					text += ", " + ap.Place
				}
				return &NextStep{Kind: "appointment", Text: text + ".", Href: visaHref, Due: &due}, nil
			}
		}
	}
	// 4. Documents still needed for this stage
	if len(missing) > 0 {
		text := "Upload your " + listWords(missing) + "."
		if staff {
			text = "Waiting for " + listWords(missing) + "."
		}
		return &NextStep{Kind: "documents", Text: text, Href: docsHref}, nil
	}
	if visa != nil && visa.Decision == "" {
		// 5. Funds (staff)
		if staff && visa.FundsCheckedAt == nil && visa.LodgedOn == nil {
			return &NextStep{Kind: "funds", Text: "Check the student's funds before the visa is lodged.", Href: visaHref}, nil
		}
		// 6. Interview practice
		if kind := practiceKind(app.Country); kind != "" && !staff && s.practiceOn(ctx) {
			return &NextStep{Kind: "practice", Text: "Practise your visa interview, so the real one feels familiar.", Href: "/account/practice"}, nil
		}
		// 7. Waiting
		if app.Stage == "visa_lodged" {
			text := "Your visa application is with the visa office. We'll tell you as soon as there's news."
			if staff {
				text = "Waiting for the visa decision."
			}
			return &NextStep{Kind: "waiting", Text: text, Href: visaHref}, nil
		}
	}
	return nil, nil
}

func (s *Server) practiceOn(ctx context.Context) bool {
	return s.aiSettings(ctx).PracticeEnabled && s.cfg.AI.Configured()
}

// ---------- Student ----------

type studentAppointment struct {
	ID          int64     `json:"id"`
	Kind        string    `json:"kind"`
	Label       string    `json:"label"`
	StartsAt    time.Time `json:"startsAt"`
	Place       string    `json:"place"`
	Bring       string    `json:"bring"`
	StudentNote string    `json:"studentNote"`
	Status      string    `json:"status"`
}

type studentVisaRequest struct {
	ID        int64    `json:"id"`
	DueOn     string   `json:"dueOn"`
	Text      string   `json:"text"`
	Documents []string `json:"documents"`
	TypeIDs   []int64  `json:"typeIds"`
}

type studentFunds struct {
	store.FundsInput
	Checked bool `json:"checked"`
}

type studentVisa struct {
	ApplicationID  int64                `json:"applicationId"`
	Country        string               `json:"country"`
	University     string               `json:"university"`
	Stage          string               `json:"stage"`
	StageKey       string               `json:"stageKey"`
	LodgedOn       *string              `json:"lodgedOn"`
	PlannedLodgeOn *string              `json:"plannedLodgeOn"`
	Appointments   []studentAppointment `json:"appointments"`
	Requests       []studentVisaRequest `json:"requests"`
	Funds          *studentFunds        `json:"funds"`
	Decision       string               `json:"decision"`
	DecidedOn      *string              `json:"decidedOn,omitempty"`
	ValidFrom      *string              `json:"validFrom,omitempty"`
	ValidTo        *string              `json:"validTo,omitempty"`
	EnterBy        *string              `json:"enterBy,omitempty"`
	Conditions     string               `json:"conditions,omitempty"`
	Practice       string               `json:"practice"`
	Waiting        bool                 `json:"waiting"`
}

func toStudentVisa(v store.Visa, app store.Application, practice bool) studentVisa {
	out := studentVisa{ApplicationID: app.ID, Country: app.Country, University: app.University, Stage: planStage[app.Stage], StageKey: app.Stage,
		LodgedOn: v.LodgedOn, PlannedLodgeOn: v.PlannedLodgeOn, Appointments: []studentAppointment{}, Requests: []studentVisaRequest{},
		Decision: v.Decision, DecidedOn: v.DecidedOn}
	for _, a := range v.Appointments {
		if a.Status == "cancelled" || a.Status == "rescheduled" {
			continue
		}
		out.Appointments = append(out.Appointments, studentAppointment{a.ID, a.Kind, store.AppointmentWord(a.Kind), a.StartsAt, a.Place, a.Bring, a.StudentNote, a.Status})
	}
	for _, rq := range v.Requests {
		if rq.Status == "open" {
			out.Requests = append(out.Requests, studentVisaRequest{rq.ID, rq.DueOn, rq.StudentText, rq.TypeNames, rq.TypeIDs})
		}
	}
	if v.Funds.Scheme != "" {
		out.Funds = &studentFunds{FundsInput: v.Funds, Checked: v.FundsCheckedAt != nil}
	}
	switch v.Decision {
	case "granted":
		out.ValidFrom, out.ValidTo, out.EnterBy, out.Conditions = v.ValidFrom, v.ValidTo, v.EnterBy, v.Conditions
	case "refused":
		// The reason stays with staff: the counsellor goes through the letter with the student.
	}
	if practice && v.Decision == "" {
		out.Practice = practiceKind(app.Country)
	}
	out.Waiting = app.Stage == "visa_lodged" && v.Decision == ""
	return out
}

func (s *Server) studentVisa(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	key, err := s.studentPersonKey(r)
	if err != nil {
		s.serverError(w, "student person key", err)
		return
	}
	out := map[string]any{"applications": []studentVisa{}, "next": nil, "tools": s.toolsSettings(ctx)}
	if key == "" {
		writeJSON(w, http.StatusOK, out)
		return
	}
	apps, err := s.store.ApplicationsByPerson(ctx, key)
	if err != nil {
		s.serverError(w, "student applications", err)
		return
	}
	practice := s.practiceOn(ctx)
	list := []studentVisa{}
	var next *NextStep
	for _, a := range apps {
		if n, err := s.nextStep(ctx, a, false); err != nil {
			s.serverError(w, "next step", err)
			return
		} else if n != nil && (next == nil || nextRank(n) < nextRank(next)) {
			next = n
		}
		if a.Stage == "withdrawn" {
			continue
		}
		v, err := s.store.VisaForApplication(ctx, a.ID)
		if errors.Is(err, store.ErrNotFound) {
			continue
		}
		if err != nil {
			s.serverError(w, "student visa", err)
			return
		}
		list = append(list, toStudentVisa(v, a, practice))
	}
	// After the visa: point to pre-departure if nothing else is due.
	if next == nil {
		for _, a := range apps {
			if a.Stage == "visa_granted" || a.Stage == "ready_to_fly" {
				next = &NextStep{Kind: "departure", Text: "Your visa is granted. Next: get ready to fly.", Href: "/account/departure"}
				break
			}
		}
	}
	out["applications"], out["next"] = list, next
	writeJSON(w, http.StatusOK, out)
}

var nextOrder = []string{"request", "resend", "appointment", "documents", "review", "funds", "practice", "waiting", "departure"}

func nextRank(n *NextStep) int {
	i := slices.Index(nextOrder, n.Kind)
	if n.Kind == "request" && n.Late {
		return -1
	}
	return i
}

// studentAppointmentICS returns one appointment as a calendar file.
func (s *Server) studentAppointmentICS(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	ctx := r.Context()
	key, err := s.studentPersonKey(r)
	if err != nil {
		s.serverError(w, "student person key", err)
		return
	}
	a, err := s.store.GetVisaAppointment(ctx, id)
	if s.notFoundOr(w, err, "get appointment") {
		return
	}
	v, err := s.store.GetVisa(ctx, a.VisaID)
	if s.notFoundOr(w, err, "get visa") {
		return
	}
	if key == "" || v.PersonKey != key {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "Not found."})
		return
	}
	esc := strings.NewReplacer(`\`, `\\`, ";", `\;`, ",", `\,`, "\r\n", `\n`, "\n", `\n`)
	stamp := func(t time.Time) string { return t.UTC().Format("20060102T150405Z") }
	desc := a.Bring
	if a.StudentNote != "" {
		desc = a.StudentNote + "\n\nBring: " + a.Bring
	} else if desc != "" {
		desc = "Bring: " + desc
	}
	host := strings.TrimPrefix(strings.TrimPrefix(strings.TrimRight(s.cfg.PublicURL, "/"), "https://"), "http://")
	lines := []string{"BEGIN:VCALENDAR", "VERSION:2.0", "PRODID:-//Kansas Study Consulting//Visa//EN", "BEGIN:VEVENT",
		fmt.Sprintf("UID:visa-appointment-%d@%s", a.ID, host), "DTSTAMP:" + stamp(time.Now()), "DTSTART:" + stamp(a.StartsAt),
		"DTEND:" + stamp(a.StartsAt.Add(time.Hour)), "SUMMARY:" + esc.Replace(store.AppointmentWord(a.Kind)),
		"LOCATION:" + esc.Replace(a.Place), "DESCRIPTION:" + esc.Replace(desc), "END:VEVENT", "END:VCALENDAR"}
	w.Header().Set("Content-Type", "text/calendar; charset=utf-8")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="visa-%s-%s.ics"`, a.Kind, nepalDay(a.StartsAt)))
	w.Header().Set("Cache-Control", "private, no-store")
	_, _ = w.Write([]byte(strings.Join(lines, "\r\n") + "\r\n"))
}

// ---------- Reminders ----------

func greetName(name string) string {
	if f := firstName(name); f != "" {
		return f
	}
	return "there"
}

// visaReminders runs with the other reminder jobs.
func (s *Server) visaReminders(ctx context.Context, now time.Time) {
	if s.mailer == nil || !s.mailer.Configured() {
		return
	}
	base := strings.TrimRight(s.cfg.PublicURL, "/")
	due, err := s.store.DueVisaReminders(ctx, now)
	if err != nil {
		s.log.Error("visa reminders", "err", err)
		return
	}
	for _, d := range due {
		var subject string
		var b strings.Builder
		fmt.Fprintf(&b, "Hi %s,\n\n", greetName(d.Name))
		if d.Kind == "request" {
			subject = "Reminder: the visa office needs your reply by " + shortDate(d.DueOn)
			fmt.Fprintf(&b, "The visa office asked for more information, and the deadline is %s.\n\n", shortDate(d.DueOn))
			if d.Text != "" {
				fmt.Fprintf(&b, "%s\n\n", d.Text)
			}
			if len(d.Docs) > 0 {
				fmt.Fprintf(&b, "Please upload: %s\n\n", strings.Join(d.Docs, ", "))
			}
			fmt.Fprintf(&b, "Upload here: %s/account/documents\n\n", base)
		} else {
			when := d.StartsAt.In(nepal).Format("Monday 2 January at 15:04")
			subject = "Reminder: " + store.AppointmentWord(d.Kind) + " on " + d.StartsAt.In(nepal).Format("Mon 2 Jan")
			fmt.Fprintf(&b, "Your %s is on %s", strings.ToLower(store.AppointmentWord(d.Kind)), when)
			if d.Place != "" {
				fmt.Fprintf(&b, " at %s", d.Place)
			}
			b.WriteString(".\n\n")
			if d.Bring != "" {
				fmt.Fprintf(&b, "Bring: %s\n\n", d.Bring)
			}
			if d.Text != "" {
				fmt.Fprintf(&b, "%s\n\n", d.Text)
			}
			fmt.Fprintf(&b, "Details: %s/account/visa\n\n", base)
		}
		b.WriteString("If anything has changed, please call your counsellor.\n\nKansas Study Consulting\n")
		if err := s.mailer.Send(ctx, notify.Message{To: []string{d.Email}, Subject: subject, Body: b.String()}); err != nil {
			s.log.Error("send visa reminder", "err", err)
			continue
		}
		if err := s.store.MarkVisaReminded(ctx, d); err != nil {
			s.log.Error("mark visa reminded", "err", err)
		}
	}
	if h := now.In(nepal).Hour(); h < 8 || h >= 14 {
		return
	}
	digests, err := s.store.VisaDigests(ctx)
	if err != nil {
		s.log.Error("visa digests", "err", err)
		return
	}
	for _, d := range digests {
		body := fmt.Sprintf("Hi %s,\n\nVisa items for your students:\n\n- %s\n\nSee the week: %s/admin/visa\n", greetName(d.Name), strings.Join(d.Items, "\n- "), base)
		if err := s.mailer.Send(ctx, notify.Message{To: []string{d.Email}, Subject: "Visa appointments and deadlines", Body: body}); err != nil {
			s.log.Error("send visa digest", "err", err)
		}
	}
}
