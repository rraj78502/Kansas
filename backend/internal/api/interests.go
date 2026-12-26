package api

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5/pgconn"

	"github.com/rraj78502/Kansas/backend/internal/content"
	"github.com/rraj78502/Kansas/backend/internal/store"
)

// Interested services: what each lead wants, follow-ups and applications.
// See docs/plans/interested-services.md.

var (
	monthRe = regexp.MustCompile(`^20\d\d-(0[1-9]|1[0-2])$`)
	dayRe   = regexp.MustCompile(`^20\d\d-(0[1-9]|1[0-2])-(0[1-9]|[12]\d|3[01])$`)
)

// intakeMonth turns a form answer like "Feb 2027" into "2027-02"; anything else is "".
func intakeMonth(v string) string {
	t, err := time.Parse("Jan 2006", v)
	if err != nil {
		return ""
	}
	return t.Format("2006-01")
}

// ---------- Services ----------

func (s *Server) publicServiceNames(ctx context.Context) []string {
	items, err := s.store.ListServices(ctx, true)
	if err != nil {
		s.log.Error("list services", "err", err)
		return []string{}
	}
	names := []string{}
	for _, sv := range items {
		if sv.Public {
			names = append(names, sv.Name)
		}
	}
	return names
}

func (s *Server) listServices(w http.ResponseWriter, r *http.Request) {
	items, err := s.store.ListServices(r.Context(), false)
	if err != nil {
		s.serverError(w, "list services", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items, "categories": store.ServiceCategories})
}

func (s *Server) saveService(w http.ResponseWriter, r *http.Request) {
	var sv store.Service
	if !decodeJSON(w, r, &sv) {
		return
	}
	sv.ID = 0
	if r.Method == http.MethodPut {
		id, ok := pathID(w, r)
		if !ok {
			return
		}
		sv.ID = id
	}
	sv.Name, sv.Description = strings.TrimSpace(sv.Name), strings.TrimSpace(sv.Description)
	errs := map[string]string{}
	if n := utf8.RuneCountInString(sv.Name); n < 2 || n > 80 {
		errs["name"] = "Give the service a name (2–80 characters)."
	}
	if utf8.RuneCountInString(sv.Description) > 300 {
		errs["description"] = "Keep the description under 300 characters."
	}
	if !slices.Contains(store.ServiceCategories, sv.Category) {
		errs["category"] = "Choose a category."
	}
	if sv.FeeNPR != nil && (*sv.FeeNPR < 0 || *sv.FeeNPR > 100_000_000) {
		errs["feeNpr"] = "Enter the fee in rupees, or leave it blank."
	}
	if len(errs) > 0 {
		fieldErrors(w, errs)
		return
	}
	err := s.store.SaveService(r.Context(), &sv)
	if errors.Is(err, store.ErrConflict) {
		fieldErrors(w, map[string]string{"name": "A service with this name already exists."})
		return
	}
	if s.notFoundOr(w, err, "save service") {
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"service": sv})
}

// ---------- Drafts from website forms ----------

type draftInterest struct {
	Service, Country, Course, Level, Intake, University, Notes string
}

// addDraftInterest records what a new enquiry asked about as an unchecked
// interest. Failures are logged only: the enquiry itself is already saved.
func (s *Server) addDraftInterest(ctx context.Context, e store.Enquiry, d draftInterest) {
	if e.PersonKey == "" {
		return
	}
	services, err := s.store.ListServices(ctx, true)
	if err != nil {
		s.log.Error("draft interest: list services", "err", err)
		return
	}
	name := d.Service
	if name == "" {
		name = "Student Visa"
	}
	i := slices.IndexFunc(services, func(sv store.Service) bool { return strings.EqualFold(sv.Name, name) })
	if i < 0 {
		return
	}
	in := &store.Interest{
		PersonKey: e.PersonKey, ServiceID: services[i].ID, Country: trimTo(d.Country, 100),
		StudyLevel: trimTo(d.Level, 60), Course: trimTo(d.Course, 150), University: trimTo(d.University, 150),
		Priority: "normal", Notes: d.Notes, AutoCreated: true,
	}
	if e.ID > 0 {
		in.EnquiryID = &e.ID
	}
	if monthRe.MatchString(d.Intake) {
		in.Intake = &d.Intake
	}
	if strings.EqualFold(in.Country, "Not sure yet") {
		in.Country = ""
	}
	if _, err := s.store.CreateInterest(ctx, in, 0); err != nil {
		s.log.Error("draft interest", "enquiry", e.ID, "err", err)
	}
}

// syncStudentInterest keeps a draft interest in step with a student's own
// portal profile (destination, level, course, university, intake).
func (s *Server) syncStudentInterest(ctx context.Context, a store.StudentAccount) {
	if a.Destination == "" && a.Course == "" {
		return
	}
	key, err := s.store.PersonKeyFor(ctx, a.Email, a.Phone)
	if err != nil || key == "" {
		return
	}
	level := map[string]string{"foundation": "Foundation / pathway", "diploma": "Diploma", "bachelor": "Bachelor's", "master": "Master's", "phd": "PhD"}[a.StudyLevel]
	s.addDraftInterest(ctx, store.Enquiry{PersonKey: key}, draftInterest{
		Country: content.Countries[a.Destination], Course: a.Course, Level: level, University: a.University,
		Intake: cmpOr(intakeMonth(a.Intake), monthIfValid(a.Intake)), Notes: "From the student's portal profile.",
	})
}

func monthIfValid(v string) string {
	if monthRe.MatchString(v) {
		return v
	}
	return ""
}

func cmpOr(a, b string) string {
	if a != "" {
		return a
	}
	return b
}

// ---------- Interests ----------

type interestRequest struct {
	EnquiryID    *int64  `json:"enquiryId"`
	ServiceID    *int64  `json:"serviceId"`
	Country      *string `json:"country"`
	StudyLevel   *string `json:"studyLevel"`
	Course       *string `json:"course"`
	University   *string `json:"university"`
	Intake       *string `json:"intake"`    // "YYYY-MM" or "" to clear
	BudgetNPR    *int64  `json:"budgetNpr"` // -1 clears
	Priority     *string `json:"priority"`
	Status       *string `json:"status"`
	DropReason   *string `json:"dropReason"`
	OwnerID      *int64  `json:"ownerId"`      // 0 clears
	NextFollowUp *string `json:"nextFollowUp"` // "YYYY-MM-DD" or "" to clear
	Notes        *string `json:"notes"`
	Confirm      bool    `json:"confirm"`
}

var dropReasons = []string{"Budget", "Chose another agent", "Visa refused", "Not eligible", "No response", "Changed plans", "Other"}

func (q *interestRequest) validate(creating bool) map[string]string {
	errs := map[string]string{}
	trim := func(p *string, field string, max int) {
		if p == nil {
			return
		}
		*p = strings.TrimSpace(*p)
		if utf8.RuneCountInString(*p) > max {
			errs[field] = fmt.Sprintf("Keep this under %d characters.", max)
		}
	}
	trim(q.Country, "country", 100)
	trim(q.StudyLevel, "studyLevel", 60)
	trim(q.Course, "course", 150)
	trim(q.University, "university", 150)
	trim(q.DropReason, "dropReason", 200)
	trim(q.Notes, "notes", 4000)
	if creating && (q.ServiceID == nil || *q.ServiceID <= 0) {
		errs["serviceId"] = "Choose a service."
	}
	if q.Intake != nil && *q.Intake != "" && !monthRe.MatchString(*q.Intake) {
		errs["intake"] = "Choose an intake month."
	}
	if q.NextFollowUp != nil && *q.NextFollowUp != "" {
		if _, err := time.Parse("2006-01-02", *q.NextFollowUp); err != nil || !dayRe.MatchString(*q.NextFollowUp) {
			errs["nextFollowUp"] = "Choose a date."
		}
	}
	if q.BudgetNPR != nil && (*q.BudgetNPR < -1 || *q.BudgetNPR > 10_000_000_000) {
		errs["budgetNpr"] = "Enter the budget in rupees."
	}
	if q.Priority != nil && !slices.Contains(store.Priorities, *q.Priority) {
		errs["priority"] = "Choose a priority."
	}
	if q.Status != nil {
		switch {
		case *q.Status == "converted":
			errs["status"] = "Use “Convert to application” to convert an interest."
		case !slices.Contains(store.InterestStatuses, *q.Status):
			errs["status"] = "Choose a status."
		case *q.Status == "dropped" && (q.DropReason == nil || *q.DropReason == ""):
			errs["dropReason"] = "Say why it was dropped."
		}
	}
	return errs
}

// ownerOK checks that an owner id names a staff account.
func (s *Server) ownerOK(ctx context.Context, id *int64) (bool, error) {
	if id == nil || *id == 0 {
		return true, nil
	}
	_, err := s.store.GetUser(ctx, *id)
	if errors.Is(err, store.ErrNotFound) {
		return false, nil
	}
	return err == nil, err
}

func (s *Server) createInterest(w http.ResponseWriter, r *http.Request) {
	var q interestRequest
	if !decodeJSON(w, r, &q) {
		return
	}
	errs := q.validate(true)
	if q.EnquiryID == nil {
		errs["enquiryId"] = "Missing enquiry."
	}
	if q.Status != nil && *q.Status != "interested" {
		errs["status"] = "A new interest starts as “interested”."
	}
	if len(errs) > 0 {
		fieldErrors(w, errs)
		return
	}
	e, err := s.store.GetEnquiry(r.Context(), *q.EnquiryID)
	if s.notFoundOr(w, err, "get enquiry") {
		return
	}
	if e.PersonKey == "" {
		fieldErrors(w, map[string]string{"enquiryId": "This enquiry has no email or phone, so the interest can't be linked to a person."})
		return
	}
	if ok, err := s.ownerOK(r.Context(), q.OwnerID); err != nil {
		s.serverError(w, "check owner", err)
		return
	} else if !ok {
		fieldErrors(w, map[string]string{"ownerId": "Choose a staff member."})
		return
	}
	in := &store.Interest{PersonKey: e.PersonKey, EnquiryID: &e.ID, ServiceID: *q.ServiceID, Priority: "normal",
		Intake: emptyNil(q.Intake), BudgetNPR: q.BudgetNPR, NextFollowUp: emptyNil(q.NextFollowUp)}
	for dst, src := range map[*string]*string{&in.Country: q.Country, &in.StudyLevel: q.StudyLevel, &in.Course: q.Course,
		&in.University: q.University, &in.Notes: q.Notes, &in.Priority: q.Priority} {
		if src != nil {
			*dst = *src
		}
	}
	if in.BudgetNPR != nil && *in.BudgetNPR < 0 {
		in.BudgetNPR = nil
	}
	if q.OwnerID != nil && *q.OwnerID > 0 {
		in.OwnerID = q.OwnerID
	}
	if _, err := s.store.CreateInterest(r.Context(), in, currentUser(r).ID); err != nil {
		if isFKViolation(err) {
			fieldErrors(w, map[string]string{"serviceId": "Choose a service."})
			return
		}
		s.serverError(w, "create interest", err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"interest": in})
}

// isFKViolation reports a reference to a row that does not exist (e.g. an unknown service).
func isFKViolation(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23503"
}

func emptyNil(p *string) *string {
	if p == nil || *p == "" {
		return nil
	}
	return p
}

func (s *Server) updateInterest(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	var q interestRequest
	if !decodeJSON(w, r, &q) {
		return
	}
	if errs := q.validate(false); len(errs) > 0 {
		fieldErrors(w, errs)
		return
	}
	if ok, err := s.ownerOK(r.Context(), q.OwnerID); err != nil {
		s.serverError(w, "check owner", err)
		return
	} else if !ok {
		fieldErrors(w, map[string]string{"ownerId": "Choose a staff member."})
		return
	}
	in, err := s.store.UpdateInterest(r.Context(), id, store.InterestUpdate{
		ServiceID: q.ServiceID, Country: q.Country, StudyLevel: q.StudyLevel, Course: q.Course, University: q.University,
		Intake: q.Intake, BudgetNPR: q.BudgetNPR, Priority: q.Priority, Status: q.Status, DropReason: q.DropReason,
		OwnerID: q.OwnerID, NextFollowUp: q.NextFollowUp, Notes: q.Notes, Confirm: q.Confirm,
	}, currentUser(r).ID)
	if isFKViolation(err) {
		fieldErrors(w, map[string]string{"serviceId": "Choose a service."})
		return
	}
	if s.notFoundOr(w, err, "update interest") {
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"interest": in})
}

func (s *Server) deleteInterest(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	err := s.store.DeleteInterest(r.Context(), id)
	if errors.Is(err, store.ErrConflict) {
		writeJSON(w, http.StatusConflict, map[string]string{"error": "This interest became an application, so it is kept. Withdraw the application instead."})
		return
	}
	if s.notFoundOr(w, err, "delete interest") {
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) interestEvents(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	if _, err := s.store.GetInterest(r.Context(), id); s.notFoundOr(w, err, "get interest") {
		return
	}
	items, err := s.store.InterestEvents(r.Context(), id)
	if err != nil {
		s.serverError(w, "interest events", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (s *Server) convertInterest(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	in, err := s.store.GetInterest(r.Context(), id)
	if s.notFoundOr(w, err, "get interest") {
		return
	}
	if in.Status == "dropped" {
		writeJSON(w, http.StatusConflict, map[string]string{"error": "This interest was dropped. Reopen it first."})
		return
	}
	app, err := s.store.ConvertInterest(r.Context(), id, currentUser(r).ID)
	if errors.Is(err, store.ErrConflict) {
		writeJSON(w, http.StatusConflict, map[string]string{"error": "This interest is already an application."})
		return
	}
	if s.notFoundOr(w, err, "convert interest") {
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"application": app})
}

func interestFilter(r *http.Request) store.InterestFilter {
	q := r.URL.Query()
	f := store.InterestFilter{Query: strings.TrimSpace(q.Get("q")), Country: q.Get("country"), Due: q.Get("due"), Drafts: q.Get("drafts") == "1"}
	if st := q.Get("status"); st == "open" || slices.Contains(store.InterestStatuses, st) {
		f.Status = st
	}
	f.ServiceID, _ = strconv.ParseInt(q.Get("service"), 10, 64)
	if monthRe.MatchString(q.Get("intake")) {
		f.Intake = q.Get("intake")
	}
	switch o := q.Get("owner"); o {
	case "none":
		f.OwnerID = -1
	case "me":
		f.OwnerID = currentUser(r).ID
	default:
		f.OwnerID, _ = strconv.ParseInt(o, 10, 64)
	}
	return f
}

func (s *Server) listInterests(w http.ResponseWriter, r *http.Request) {
	f := interestFilter(r)
	pageNum, size, offset := page(r)
	f.Limit, f.Offset = size, offset
	items, total, err := s.store.ListInterests(r.Context(), f)
	if err != nil {
		s.serverError(w, "list interests", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items, "total": total, "page": pageNum, "pageSize": size})
}

func (s *Server) exportInterests(w http.ResponseWriter, r *http.Request) {
	f := interestFilter(r)
	f.Limit = 10000
	items, _, err := s.store.ListInterests(r.Context(), f)
	if err != nil {
		s.serverError(w, "export interests", err)
		return
	}
	cw := startCSV(w, "interests")
	cw.Write(safeRow("ID", "Name", "Phone", "Email", "Service", "Country", "Level", "Course", "University", "Intake", //nolint:errcheck
		"Budget (NPR)", "Priority", "Status", "Drop reason", "Owner", "Next follow-up", "Notes", "Enquiry ID", "Created"))
	for _, i := range items {
		p := store.PersonRef{}
		if i.Person != nil {
			p = *i.Person
		}
		budget := ""
		if i.BudgetNPR != nil {
			budget = strconv.FormatInt(*i.BudgetNPR, 10)
		}
		enq := ""
		if i.EnquiryID != nil {
			enq = strconv.FormatInt(*i.EnquiryID, 10)
		}
		cw.Write(safeRow(strconv.FormatInt(i.ID, 10), p.Name, p.Phone, p.Email, i.ServiceName, //nolint:errcheck
			i.Country, i.StudyLevel, i.Course, i.University, strDeref(i.Intake), budget,
			i.Priority, i.Status, i.DropReason, i.OwnerName, strDeref(i.NextFollowUp), i.Notes, enq, nepalTime(i.CreatedAt)))
	}
	cw.Flush()
}

func strDeref(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}

// bulkInterests sets the owner and/or the follow-up date of several interests.
func (s *Server) bulkInterests(w http.ResponseWriter, r *http.Request) {
	var q struct {
		IDs          []int64 `json:"ids"`
		OwnerID      *int64  `json:"ownerId"`
		NextFollowUp *string `json:"nextFollowUp"`
	}
	if !decodeJSON(w, r, &q) {
		return
	}
	if len(q.IDs) == 0 || len(q.IDs) > 200 {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "Choose between 1 and 200 interests."})
		return
	}
	if q.OwnerID == nil && q.NextFollowUp == nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "Nothing to change."})
		return
	}
	req := interestRequest{OwnerID: q.OwnerID, NextFollowUp: q.NextFollowUp}
	if errs := req.validate(false); len(errs) > 0 {
		fieldErrors(w, errs)
		return
	}
	if ok, err := s.ownerOK(r.Context(), q.OwnerID); err != nil {
		s.serverError(w, "check owner", err)
		return
	} else if !ok {
		fieldErrors(w, map[string]string{"ownerId": "Choose a staff member."})
		return
	}
	updated := 0
	for _, id := range q.IDs {
		_, err := s.store.UpdateInterest(r.Context(), id, store.InterestUpdate{OwnerID: q.OwnerID, NextFollowUp: q.NextFollowUp}, currentUser(r).ID)
		if errors.Is(err, store.ErrNotFound) {
			continue
		}
		if err != nil {
			s.serverError(w, "bulk update interests", err)
			return
		}
		updated++
	}
	writeJSON(w, http.StatusOK, map[string]any{"updated": updated})
}

func (s *Server) interestStats(w http.ResponseWriter, r *http.Request) {
	st, err := s.store.InterestStats(r.Context(), currentUser(r).ID)
	if err != nil {
		s.serverError(w, "interest stats", err)
		return
	}
	writeJSON(w, http.StatusOK, st)
}

// owners lists staff who can own interests and applications.
func (s *Server) listOwners(w http.ResponseWriter, r *http.Request) {
	users, err := s.store.ListUsers(r.Context())
	if err != nil {
		s.serverError(w, "list owners", err)
		return
	}
	type owner struct {
		ID   int64  `json:"id"`
		Name string `json:"name"`
		Role string `json:"role"`
	}
	out := []owner{}
	for _, u := range users {
		if u.Can("enquiries.manage") {
			out = append(out, owner{u.ID, cmpOr(u.Name, u.Email), u.RoleName})
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": out, "dropReasons": dropReasons})
}

// ---------- The person behind an enquiry ----------

func (s *Server) enquiryPerson(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	e, err := s.store.GetEnquiry(r.Context(), id)
	if s.notFoundOr(w, err, "get enquiry") {
		return
	}
	out := map[string]any{"interests": []store.Interest{}, "applications": []store.Application{}, "enquiries": []store.Enquiry{},
		"quotations": []store.Quotation{}}
	if e.PersonKey == "" {
		writeJSON(w, http.StatusOK, out)
		return
	}
	interests, err := s.store.InterestsByPerson(r.Context(), e.PersonKey)
	if err != nil {
		s.serverError(w, "person interests", err)
		return
	}
	enquiries, err := s.store.PersonEnquiries(r.Context(), e.PersonKey)
	if err != nil {
		s.serverError(w, "person enquiries", err)
		return
	}
	others := []store.Enquiry{}
	for _, x := range enquiries {
		if x.ID != e.ID {
			x.Notes = "" // listed only; open the enquiry to read notes
			others = append(others, x)
		}
	}
	out["interests"], out["enquiries"] = interests, others
	if currentUser(r).Can("applications.manage") {
		apps, err := s.store.ApplicationsByPerson(r.Context(), e.PersonKey)
		if err != nil {
			s.serverError(w, "person applications", err)
			return
		}
		out["applications"] = apps
	}
	if currentUser(r).Can("quotations.manage") {
		quotes, err := s.store.QuotationsByPerson(r.Context(), e.PersonKey)
		if err != nil {
			s.serverError(w, "person quotations", err)
			return
		}
		out["quotations"] = quotes
	}
	writeJSON(w, http.StatusOK, out)
}

// deletePerson removes every enquiry, interest and application of the person
// behind an enquiry ("please delete my data").
func (s *Server) deletePerson(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	e, err := s.store.GetEnquiry(r.Context(), id)
	if s.notFoundOr(w, err, "get enquiry") {
		return
	}
	if e.PersonKey == "" {
		if s.notFoundOr(w, s.store.DeleteEnquiry(r.Context(), id), "delete enquiry") {
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"enquiries": 1})
		return
	}
	files, err := s.store.PersonDocumentNames(r.Context(), e.PersonKey)
	if err != nil {
		s.serverError(w, "person documents", err)
		return
	}
	n, err := s.store.DeletePerson(r.Context(), e.PersonKey)
	if err != nil {
		s.serverError(w, "delete person", err)
		return
	}
	for _, f := range files {
		s.removeDocumentFile(f)
	}
	s.log.Info("person deleted", "enquiry", id, "enquiries", n, "by", currentUser(r).ID)
	writeJSON(w, http.StatusOK, map[string]any{"enquiries": n})
}

// ---------- Applications ----------

type applicationRequest struct {
	Stage      *string `json:"stage"`
	OwnerID    *int64  `json:"ownerId"`
	University *string `json:"university"`
	Course     *string `json:"course"`
	Intake     *string `json:"intake"`
	Notes      *string `json:"notes"`
	// Move on even though required documents are not approved (needs documents.override).
	Override       bool   `json:"override"`
	OverrideReason string `json:"overrideReason"`
}

func (s *Server) listApplications(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	f := store.ApplicationFilter{Query: strings.TrimSpace(q.Get("q")), Country: q.Get("country")}
	if st := q.Get("stage"); st == "open" || slices.Contains(store.ApplicationStages, st) {
		f.Stage = st
	}
	if q.Get("owner") == "me" {
		f.OwnerID = currentUser(r).ID
	} else {
		f.OwnerID, _ = strconv.ParseInt(q.Get("owner"), 10, 64)
	}
	if d := q.Get("docs"); d == "waiting" || d == "review" {
		f.Docs = d
	}
	pageNum, size, offset := page(r)
	if q.Get("board") == "1" {
		size, offset = 500, 0
	}
	f.Limit, f.Offset = size, offset
	items, total, err := s.store.ListApplications(r.Context(), f)
	if err != nil {
		s.serverError(w, "list applications", err)
		return
	}
	ids := make([]int64, len(items))
	for i, a := range items {
		ids[i] = a.ID
	}
	docs, err := s.store.DocCounts(r.Context(), ids)
	if err != nil {
		s.serverError(w, "document counts", err)
		return
	}
	visa, err := s.store.VisaFlags(r.Context(), ids)
	if err != nil {
		s.serverError(w, "visa flags", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items, "total": total, "page": pageNum, "pageSize": size, "stages": store.ApplicationStages, "docs": docs, "visa": visa})
}

func (s *Server) getApplication(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	a, err := s.store.GetApplication(r.Context(), id)
	if s.notFoundOr(w, err, "get application") {
		return
	}
	events, err := s.store.ApplicationEvents(r.Context(), id)
	if err != nil {
		s.serverError(w, "application events", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"application": a, "events": events, "stages": store.ApplicationStages})
}

func (s *Server) updateApplication(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	var q applicationRequest
	if !decodeJSON(w, r, &q) {
		return
	}
	errs := map[string]string{}
	if q.Stage != nil && !slices.Contains(store.ApplicationStages, *q.Stage) {
		errs["stage"] = "Choose a stage."
	}
	if q.Intake != nil && *q.Intake != "" && !monthRe.MatchString(*q.Intake) {
		errs["intake"] = "Choose an intake month."
	}
	for field, p := range map[string]*string{"university": q.University, "course": q.Course} {
		if p != nil {
			*p = strings.TrimSpace(*p)
			if utf8.RuneCountInString(*p) > 150 {
				errs[field] = "Keep this under 150 characters."
			}
		}
	}
	if q.Notes != nil && utf8.RuneCountInString(*q.Notes) > 4000 {
		errs["notes"] = "Keep notes under 4000 characters."
	}
	if len(errs) > 0 {
		fieldErrors(w, errs)
		return
	}
	if ok, err := s.ownerOK(r.Context(), q.OwnerID); err != nil {
		s.serverError(w, "check owner", err)
		return
	} else if !ok {
		fieldErrors(w, map[string]string{"ownerId": "Choose a staff member."})
		return
	}
	q.OverrideReason = trimTo(q.OverrideReason, 300)
	if q.Override {
		if !currentUser(r).Can("documents.override") {
			writeJSON(w, http.StatusForbidden, map[string]string{"error": "Only a manager can move an application on without its documents."})
			return
		}
		if len([]rune(q.OverrideReason)) < 5 {
			fieldErrors(w, map[string]string{"overrideReason": "Say why it can move on without these documents."})
			return
		}
	}
	a, err := s.store.UpdateApplication(r.Context(), id, store.ApplicationUpdate{
		Stage: q.Stage, OwnerID: q.OwnerID, University: q.University, Course: q.Course, Intake: q.Intake, Notes: q.Notes,
		Override: q.Override, OverrideReason: q.OverrideReason,
	}, currentUser(r).ID)
	var missing *store.DocumentsMissingError
	if errors.As(err, &missing) {
		writeJSON(w, http.StatusConflict, map[string]any{
			"error":       "Some required documents aren't approved yet.",
			"missing":     missing.Missing,
			"canOverride": currentUser(r).Can("documents.override"),
		})
		return
	}
	if s.notFoundOr(w, err, "update application") {
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"application": a})
}

// ---------- Student portal: "My plans" (read-only, no staff fields) ----------

var (
	planStatus = map[string]string{"interested": "We're looking into it", "discussed": "Discussed with your counsellor",
		"quoted": "Quote sent", "converted": "Application started", "on_hold": "On hold", "dropped": "Closed"}
	planStage = map[string]string{"documents": "Collecting documents", "applied": "Applied", "offer": "Offer received",
		"deposit": "Deposit paid", "cas_coe": "CAS / CoE received", "visa_lodged": "Visa applied", "visa_granted": "Visa granted",
		"ready_to_fly": "Ready to fly", "departed": "On your way",
		"visa_refused": "Visa refused", "enrolled": "Enrolled", "withdrawn": "Withdrawn"}
)

func (s *Server) studentPlans(w http.ResponseWriter, r *http.Request) {
	a := currentStudent(r)
	key, err := s.store.PersonKeyFor(r.Context(), a.Email, "")
	if err != nil {
		s.serverError(w, "student person key", err)
		return
	}
	type plan struct {
		Service    string  `json:"service"`
		Country    string  `json:"country"`
		StudyLevel string  `json:"studyLevel"`
		Course     string  `json:"course"`
		University string  `json:"university"`
		Intake     *string `json:"intake"`
		Status     string  `json:"status"`
	}
	type app struct {
		Service    string    `json:"service"`
		Country    string    `json:"country"`
		University string    `json:"university"`
		Course     string    `json:"course"`
		Intake     *string   `json:"intake"`
		Stage      string    `json:"stage"`
		UpdatedAt  time.Time `json:"updatedAt"`
	}
	plans, apps := []plan{}, []app{}
	if key != "" {
		interests, err := s.store.InterestsByPerson(r.Context(), key)
		if err != nil {
			s.serverError(w, "student interests", err)
			return
		}
		for _, i := range interests {
			if i.Status == "converted" || i.Status == "dropped" {
				continue // shown as an application, or closed
			}
			plans = append(plans, plan{i.ServiceName, i.Country, i.StudyLevel, i.Course, i.University, i.Intake, planStatus[i.Status]})
		}
		applications, err := s.store.ApplicationsByPerson(r.Context(), key)
		if err != nil {
			s.serverError(w, "student applications", err)
			return
		}
		for _, x := range applications {
			apps = append(apps, app{x.ServiceName, x.Country, x.University, x.Course, x.Intake, planStage[x.Stage], x.UpdatedAt})
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"plans": plans, "applications": apps})
}
