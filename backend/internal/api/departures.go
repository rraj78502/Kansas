package api

import (
	"errors"
	"net/http"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/rraj78502/Kansas/backend/internal/store"
)

// Pre-departure: getting students with a visa ready to fly.
// See docs/plans/pre-departure.md.

var taskKeyRe = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{1,60}$`)

// ---------- Departures (staff) ----------

func departureFilter(r *http.Request) store.DepartureFilter {
	q := r.URL.Query()
	f := store.DepartureFilter{Country: strings.TrimSpace(q.Get("country")), Briefing: q.Get("briefing"), Low: q.Get("low") == "1",
		NoDate: q.Get("nodate") == "1", Query: strings.TrimSpace(q.Get("q")), Days: 60}
	switch d := q.Get("days"); d {
	case "all":
		f.Days = 0
	case "":
	default:
		if n, err := strconv.Atoi(d); err == nil && n > 0 && n <= 365 {
			f.Days = n
		}
	}
	if f.NoDate {
		f.Days = 0
	}
	switch o := q.Get("owner"); o {
	case "me":
		f.OwnerID = currentUser(r).ID
	case "none":
		f.OwnerID = -1
	default:
		f.OwnerID, _ = strconv.ParseInt(o, 10, 64)
	}
	return f
}

func (s *Server) listDepartures(w http.ResponseWriter, r *http.Request) {
	f := departureFilter(r)
	pageNum, size, offset := page(r)
	f.Limit, f.Offset = size, offset
	items, total, err := s.store.ListDepartures(r.Context(), f)
	if err != nil {
		s.serverError(w, "list departures", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items, "total": total, "page": pageNum, "pageSize": size})
}

func (s *Server) exportDepartures(w http.ResponseWriter, r *http.Request) {
	f := departureFilter(r)
	f.Limit = 5000
	items, _, err := s.store.ListDepartures(r.Context(), f)
	if err != nil {
		s.serverError(w, "export departures", err)
		return
	}
	cw := startCSV(w, "departures")
	cw.Write([]string{"Name", "Phone", "Email", "Country", "City", "University", "Flight date", "Flight", "Arrival", "Accommodation", //nolint:errcheck
		"Airport pickup", "Ready", "Overdue", "Next task", "Briefing", "Attended", "Owner"})
	for _, d := range items {
		var name, phone, email string
		if d.Person != nil {
			name, phone, email = d.Person.Name, d.Person.Phone, d.Person.Email
		}
		ready := ""
		if d.RequiredTotal > 0 {
			ready = strconv.Itoa(d.RequiredDone*100/d.RequiredTotal) + "%"
		}
		attended := ""
		if d.BriefingID != nil {
			attended = map[bool]string{true: "yes", false: "no"}[d.BriefingAttended]
		}
		cw.Write(safeRow(name, phone, email, d.Country, d.City, d.University, deref(d.FlightDate), d.FlightDetails, deref(d.ArrivalDate), //nolint:errcheck
			d.Accommodation, d.AirportPickup, ready, strconv.Itoa(d.Overdue), d.NextTask, d.BriefingTitle, attended, d.OwnerName))
	}
	cw.Flush()
}

func (s *Server) getDeparture(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	d, err := s.store.GetDeparture(r.Context(), id)
	if s.notFoundOr(w, err, "get departure") {
		return
	}
	s.writeDeparture(w, r, d)
}

func (s *Server) writeDeparture(w http.ResponseWriter, r *http.Request, d store.Departure) {
	ctx := r.Context()
	tasks, err := s.store.DepartureTaskStates(ctx, d.ID)
	if err != nil {
		s.serverError(w, "departure tasks", err)
		return
	}
	events, err := s.store.DepartureEvents(ctx, d.ID)
	if err != nil {
		s.serverError(w, "departure events", err)
		return
	}
	guide, err := s.store.CountryGuide(ctx, d.Country)
	if err != nil {
		s.serverError(w, "country guide", err)
		return
	}
	briefings, err := s.store.ListBriefings(ctx)
	if err != nil {
		s.serverError(w, "list briefings", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"departure": d, "tasks": tasks, "events": events, "guide": guide, "briefings": briefings})
}

type departureRequest struct {
	Country          *string `json:"country"`
	City             *string `json:"city"`
	FlightDate       *string `json:"flightDate"`
	FlightDetails    *string `json:"flightDetails"`
	ArrivalDate      *string `json:"arrivalDate"`
	Accommodation    *string `json:"accommodation"`
	AirportPickup    *string `json:"airportPickup"`
	EnrolmentDate    *string `json:"enrolmentDate"`
	EmergencyContact *string `json:"emergencyContact"`
	Notes            *string `json:"notes"`
	OwnerID          *int64  `json:"ownerId"`
	BriefingID       *int64  `json:"briefingId"`
	BriefingAttended *bool   `json:"briefingAttended"`
}

// checkDates makes sure arrival is not before the flight, using the saved
// date for whichever one the request leaves out.
func checkDates(u store.DepartureUpdate, d store.Departure, errs map[string]string) {
	flight, arrival := deref(d.FlightDate), deref(d.ArrivalDate)
	if u.FlightDate != nil {
		flight = *u.FlightDate
	}
	if u.ArrivalDate != nil {
		arrival = *u.ArrivalDate
	}
	if flight != "" && arrival != "" && arrival < flight {
		errs["arrivalDate"] = "Arrival can't be before the flight."
	}
}

// update checks the request and turns it into a store update. Students may
// change their travel details only.
func (req departureRequest) update(student bool) (store.DepartureUpdate, map[string]string) {
	errs := map[string]string{}
	trim := func(p *string, key string, max int) *string {
		if p == nil {
			return nil
		}
		v := strings.TrimSpace(*p)
		if len([]rune(v)) > max {
			errs[key] = "Please keep this shorter."
		}
		return &v
	}
	date := func(p *string, key string) *string {
		if p == nil {
			return nil
		}
		v := strings.TrimSpace(*p)
		if v != "" && !dayRe.MatchString(v) {
			errs[key] = "Choose a date."
		}
		return &v
	}
	u := store.DepartureUpdate{
		City:          trim(req.City, "city", 80),
		FlightDetails: trim(req.FlightDetails, "flightDetails", 300),
		Accommodation: trim(req.Accommodation, "accommodation", 300),
		FlightDate:    date(req.FlightDate, "flightDate"),
		ArrivalDate:   date(req.ArrivalDate, "arrivalDate"),
		EnrolmentDate: date(req.EnrolmentDate, "enrolmentDate"),
		AirportPickup: req.AirportPickup,
	}
	if u.AirportPickup != nil && !slices.Contains(store.AirportPickups, *u.AirportPickup) {
		errs["airportPickup"] = "Choose an option."
	}
	if student {
		return u, errs
	}
	u.Country = trim(req.Country, "country", 60)
	u.EmergencyContact = trim(req.EmergencyContact, "emergencyContact", 200)
	u.Notes = trim(req.Notes, "notes", 4000)
	u.OwnerID, u.BriefingID, u.BriefingAttended = req.OwnerID, req.BriefingID, req.BriefingAttended
	return u, errs
}

func (s *Server) updateDeparture(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	var req departureRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	u, errs := req.update(false)
	old, err := s.store.GetDeparture(r.Context(), id)
	if s.notFoundOr(w, err, "get departure") {
		return
	}
	checkDates(u, old, errs)
	if okOwner, err := s.ownerOK(r.Context(), u.OwnerID); err != nil {
		s.serverError(w, "check owner", err)
		return
	} else if !okOwner {
		errs["ownerId"] = "Choose a staff member from the list."
	}
	if len(errs) > 0 {
		fieldErrors(w, errs)
		return
	}
	d, err := s.store.UpdateDeparture(r.Context(), id, u, currentUser(r).ID)
	if isFKViolation(err) {
		fieldErrors(w, map[string]string{"briefingId": "Choose a briefing from the list."})
		return
	}
	if s.notFoundOr(w, err, "update departure") {
		return
	}
	s.writeDeparture(w, r, d)
}

func (s *Server) tickDepartureTask(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	var req struct {
		Done bool `json:"done"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	if s.notFoundOr(w, s.store.SetDepartureTask(r.Context(), id, r.PathValue("key"), req.Done, currentUser(r).ID), "tick departure task") {
		return
	}
	d, err := s.store.GetDeparture(r.Context(), id)
	if s.notFoundOr(w, err, "get departure") {
		return
	}
	s.writeDeparture(w, r, d)
}

func (s *Server) departureEvents(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	items, err := s.store.DepartureEvents(r.Context(), id)
	if err != nil {
		s.serverError(w, "departure events", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

// applicationDeparture finds the departure of an application; POST opens one early.
func (s *Server) applicationDeparture(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	if r.Method == http.MethodPost {
		d, err := s.store.EnsureDeparture(r.Context(), id)
		if s.notFoundOr(w, err, "open departure") {
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"id": d.ID})
		return
	}
	did, err := s.store.DepartureIDForApplication(r.Context(), id)
	if errors.Is(err, store.ErrNotFound) {
		writeJSON(w, http.StatusOK, map[string]any{"id": nil})
		return
	}
	if err != nil {
		s.serverError(w, "application departure", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"id": did})
}

// ---------- Task lists ----------

func (s *Server) listDepartureTasks(w http.ResponseWriter, r *http.Request) {
	items, err := s.store.ListDepartureTasks(r.Context())
	if err != nil {
		s.serverError(w, "list departure tasks", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items, "sections": store.DepartureSections})
}

func (s *Server) saveDepartureTask(w http.ResponseWriter, r *http.Request) {
	var t store.DepartureTask
	if !decodeJSON(w, r, &t) {
		return
	}
	t.ID = 0
	if r.Method == http.MethodPut {
		id, ok := pathID(w, r)
		if !ok {
			return
		}
		t.ID = id
	}
	errs := map[string]string{}
	t.Label, t.Help, t.Country = trimTo(t.Label, 160), trimTo(t.Help, 500), trimTo(t.Country, 60)
	t.Key = strings.ToLower(strings.TrimSpace(t.Key))
	if t.ID == 0 && !taskKeyRe.MatchString(t.Key) {
		errs["key"] = "Use 2–60 lowercase letters, numbers and hyphens. It can't be changed later."
	}
	if len([]rune(t.Label)) < 3 {
		errs["label"] = "Describe the task."
	}
	if !slices.Contains(store.DepartureSections, t.Section) {
		errs["section"] = "Choose a section."
	}
	if t.DueDays != nil && (*t.DueDays < -365 || *t.DueDays > 365) {
		errs["dueDays"] = "Use a number of days between −365 and 365."
	}
	if len(errs) > 0 {
		fieldErrors(w, errs)
		return
	}
	err := s.store.SaveDepartureTask(r.Context(), &t)
	if errors.Is(err, store.ErrConflict) {
		fieldErrors(w, map[string]string{"key": "A task with this key already exists."})
		return
	}
	if s.notFoundOr(w, err, "save departure task") {
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"task": t})
}

// ---------- Country guides ----------

func (s *Server) listGuideCountries(w http.ResponseWriter, r *http.Request) {
	items, err := s.store.GuideCountries(r.Context())
	if err != nil {
		s.serverError(w, "guide countries", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items, "sections": store.GuideSections})
}

func (s *Server) getCountryGuide(w http.ResponseWriter, r *http.Request) {
	country := strings.TrimSpace(r.PathValue("country"))
	items, err := s.store.CountryGuide(r.Context(), country)
	if err != nil {
		s.serverError(w, "country guide", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"country": store.NormaliseCountry(country), "items": items, "sections": store.GuideSections})
}

func (s *Server) saveGuideSection(w http.ResponseWriter, r *http.Request) {
	var g store.GuideSection
	if !decodeJSONMax(w, r, &g, 64<<10) {
		return
	}
	g.Country, g.Section = strings.TrimSpace(r.PathValue("country")), r.PathValue("section")
	g.Body, g.Sources = strings.TrimSpace(g.Body), trimTo(g.Sources, 2000)
	errs := map[string]string{}
	if g.Country == "" || len([]rune(g.Country)) > 60 {
		errs["country"] = "Choose a country."
	}
	if !slices.Contains(store.GuideSections, g.Section) {
		errs["section"] = "Unknown section."
	}
	if len([]rune(g.Body)) > 20000 {
		errs["body"] = "Please keep this section shorter."
	}
	if g.CheckedOn != nil && *g.CheckedOn != "" && !dayRe.MatchString(*g.CheckedOn) {
		errs["checkedOn"] = "Choose a date."
	}
	if g.Body != "" && strings.TrimSpace(g.Sources) == "" {
		errs["sources"] = "Say where this comes from (official websites), so others can check it."
	}
	if len(errs) > 0 {
		fieldErrors(w, errs)
		return
	}
	if err := s.store.SaveGuideSection(r.Context(), g, currentUser(r).ID); err != nil {
		s.serverError(w, "save guide section", err)
		return
	}
	s.getCountryGuide(w, r)
}

// ---------- Briefings ----------

func (s *Server) listBriefings(w http.ResponseWriter, r *http.Request) {
	items, err := s.store.ListBriefings(r.Context())
	if err != nil {
		s.serverError(w, "list briefings", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (s *Server) getBriefing(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	b, err := s.store.GetBriefing(r.Context(), id)
	if s.notFoundOr(w, err, "get briefing") {
		return
	}
	people, _, err := s.store.ListDepartures(r.Context(), store.DepartureFilter{Briefing: strconv.FormatInt(id, 10), Limit: 500})
	if err != nil {
		s.serverError(w, "briefing departures", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"briefing": b, "departures": people})
}

func (s *Server) saveBriefing(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Title    string `json:"title"`
		StartsAt string `json:"startsAt"` // "YYYY-MM-DDTHH:MM", Nepal time
		Place    string `json:"place"`
		Notes    string `json:"notes"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	b := store.Briefing{Title: trimTo(req.Title, 120), Place: trimTo(req.Place, 300), Notes: trimTo(req.Notes, 2000)}
	if r.Method == http.MethodPut {
		id, ok := pathID(w, r)
		if !ok {
			return
		}
		b.ID = id
	}
	errs := map[string]string{}
	if len([]rune(b.Title)) < 3 {
		errs["title"] = "Give the briefing a title."
	}
	t, err := time.ParseInLocation("2006-01-02T15:04", req.StartsAt, nepal)
	if err != nil {
		errs["startsAt"] = "Choose a date and time."
	}
	b.StartsAt = t
	if len(errs) > 0 {
		fieldErrors(w, errs)
		return
	}
	if s.notFoundOr(w, s.store.SaveBriefing(r.Context(), &b, currentUser(r).ID), "save briefing") {
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"briefing": b})
}

func (s *Server) deleteBriefing(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	if s.notFoundOr(w, s.store.DeleteBriefing(r.Context(), id), "delete briefing") {
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) inviteToBriefing(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	var req struct {
		DepartureIDs []int64 `json:"departureIds"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	if len(req.DepartureIDs) == 0 || len(req.DepartureIDs) > 200 {
		fieldErrors(w, map[string]string{"departureIds": "Choose 1 to 200 students."})
		return
	}
	n, err := s.store.InviteToBriefing(r.Context(), id, req.DepartureIDs, currentUser(r).ID)
	if s.notFoundOr(w, err, "invite to briefing") {
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"invited": n})
}

// ---------- The student's own view ----------

type studentDeparture struct {
	ID            int64                `json:"id"`
	Country       string               `json:"country"`
	City          string               `json:"city"`
	FlightDate    *string              `json:"flightDate"`
	FlightDetails string               `json:"flightDetails"`
	ArrivalDate   *string              `json:"arrivalDate"`
	Accommodation string               `json:"accommodation"`
	AirportPickup string               `json:"airportPickup"`
	EnrolmentDate *string              `json:"enrolmentDate"`
	University    string               `json:"university"`
	Course        string               `json:"course"`
	Intake        *string              `json:"intake"`
	Stage         string               `json:"stage"`
	Briefing      *studentBriefing     `json:"briefing"`
	RequiredTotal int                  `json:"requiredTotal"`
	RequiredDone  int                  `json:"requiredDone"`
	Tasks         []studentTask        `json:"tasks"`
	Guide         []store.GuideSection `json:"guide"`
}

type studentBriefing struct {
	Title    string    `json:"title"`
	StartsAt time.Time `json:"startsAt"`
	Place    string    `json:"place"`
	Attended bool      `json:"attended"`
}

type studentTask struct {
	Key      string  `json:"key"`
	Section  string  `json:"section"`
	Label    string  `json:"label"`
	Help     string  `json:"help"`
	DueDays  *int    `json:"dueDays"`
	DueDate  *string `json:"dueDate"`
	Required bool    `json:"required"`
	Done     bool    `json:"done"`
	ByStaff  bool    `json:"byStaff"`
}

// studentPersonKey is the person key of the signed-in student (by email).
func (s *Server) studentPersonKey(r *http.Request) (string, error) {
	return s.store.PersonKeyFor(r.Context(), currentStudent(r).Email, "")
}

func (s *Server) toStudentDeparture(r *http.Request, d store.Departure) (studentDeparture, error) {
	out := studentDeparture{ID: d.ID, Country: d.Country, City: d.City, FlightDate: d.FlightDate, FlightDetails: d.FlightDetails,
		ArrivalDate: d.ArrivalDate, Accommodation: d.Accommodation, AirportPickup: d.AirportPickup, EnrolmentDate: d.EnrolmentDate,
		University: d.University, Course: d.Course, Intake: d.Intake, Stage: planStage[d.Stage],
		RequiredTotal: d.RequiredTotal, RequiredDone: d.RequiredDone, Tasks: []studentTask{}, Guide: []store.GuideSection{}}
	if d.BriefingID != nil && d.BriefingAt != nil {
		out.Briefing = &studentBriefing{Title: d.BriefingTitle, StartsAt: *d.BriefingAt, Place: d.BriefingPlace, Attended: d.BriefingAttended}
	}
	tasks, err := s.store.DepartureTaskStates(r.Context(), d.ID)
	if err != nil {
		return out, err
	}
	for _, t := range tasks {
		out.Tasks = append(out.Tasks, studentTask{t.Key, t.Section, t.Label, t.Help, t.DueDays, t.DueDate, t.Required, t.Done, t.Done && t.DoneBy != ""})
	}
	guide, err := s.store.CountryGuide(r.Context(), d.Country)
	if err != nil {
		return out, err
	}
	for _, g := range guide {
		if g.Body != "" {
			g.UpdatedByName = "" // staff names stay in the admin
			out.Guide = append(out.Guide, g)
		}
	}
	return out, nil
}

func (s *Server) studentDepartures(w http.ResponseWriter, r *http.Request) {
	key, err := s.studentPersonKey(r)
	if err != nil {
		s.serverError(w, "student person key", err)
		return
	}
	out := []studentDeparture{}
	if key != "" {
		list, err := s.store.DeparturesByPerson(r.Context(), key)
		if err != nil {
			s.serverError(w, "student departures", err)
			return
		}
		for _, d := range list {
			sd, err := s.toStudentDeparture(r, d)
			if err != nil {
				s.serverError(w, "student departure", err)
				return
			}
			out = append(out, sd)
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": out})
}

// ownDeparture loads a departure and checks it belongs to the signed-in student.
func (s *Server) ownDeparture(w http.ResponseWriter, r *http.Request) (store.Departure, bool) {
	id, ok := pathID(w, r)
	if !ok {
		return store.Departure{}, false
	}
	key, err := s.studentPersonKey(r)
	if err != nil {
		s.serverError(w, "student person key", err)
		return store.Departure{}, false
	}
	d, err := s.store.GetDeparture(r.Context(), id)
	if errors.Is(err, store.ErrNotFound) || (err == nil && (key == "" || d.PersonKey != key)) {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "Not found."})
		return d, false
	}
	if err != nil {
		s.serverError(w, "get departure", err)
		return d, false
	}
	return d, true
}

func (s *Server) studentUpdateDeparture(w http.ResponseWriter, r *http.Request) {
	d, ok := s.ownDeparture(w, r)
	if !ok {
		return
	}
	var req departureRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	u, errs := req.update(true)
	checkDates(u, d, errs)
	if len(errs) > 0 {
		fieldErrors(w, errs)
		return
	}
	d, err := s.store.UpdateDeparture(r.Context(), d.ID, u, 0)
	if s.notFoundOr(w, err, "student update departure") {
		return
	}
	sd, err := s.toStudentDeparture(r, d)
	if err != nil {
		s.serverError(w, "student departure", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"departure": sd})
}

func (s *Server) studentTickTask(w http.ResponseWriter, r *http.Request) {
	d, ok := s.ownDeparture(w, r)
	if !ok {
		return
	}
	var req struct {
		Done bool `json:"done"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	if s.notFoundOr(w, s.store.SetDepartureTask(r.Context(), d.ID, r.PathValue("key"), req.Done, 0), "student tick task") {
		return
	}
	d, err := s.store.GetDeparture(r.Context(), d.ID)
	if s.notFoundOr(w, err, "get departure") {
		return
	}
	sd, err := s.toStudentDeparture(r, d)
	if err != nil {
		s.serverError(w, "student departure", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"departure": sd})
}
