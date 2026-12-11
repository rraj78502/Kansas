package api

import (
	"fmt"
	"math"
	"net/http"
	"strings"
	"time"

	"github.com/rraj78502/Kansas/backend/internal/store"
)

// Exam boards and universities a student can pick, per level.
var academicBoards = map[string]map[string]bool{
	"see":      set("neb", "slc", "cbse", "igcse", "other"),
	"plus2":    set("neb", "hseb", "alevel", "ctevt", "cbse", "ib", "other"),
	"bachelor": set(nepalUniversities...),
	"master":   set(nepalUniversities...),
}

var nepalUniversities = []string{"tu", "ku", "pokhara", "purbanchal", "mwu", "fwu", "afu", "nou", "lbu", "rju", "nsu", "bpkihs", "pahs", "foreign", "other"}

var (
	qualificationStatus = set("completed", "studying", "awaiting")
	englishTestStatus   = set("taken", "booked")
)

func set(keys ...string) map[string]bool {
	m := make(map[string]bool, len(keys))
	for _, k := range keys {
		m[k] = true
	}
	return m
}

// englishScale says what scores a test allows.
type englishScale struct {
	min, max       float64 // overall
	secMin, secMax float64 // each skill
	step           float64 // 0 means any number
}

var englishScales = map[string]englishScale{
	"ielts":      {0, 9, 0, 9, 0.5},
	"ielts_ukvi": {0, 9, 0, 9, 0.5},
	"pte":        {10, 90, 10, 90, 1},
	"toefl":      {0, 120, 0, 30, 1},
	"duolingo":   {10, 160, 10, 160, 5},
	"other":      {0, 1000, 0, 1000, 0},
}

func (s *Server) academicRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/student/academics", s.requireStudent(s.studentAcademics))
	mux.HandleFunc("PUT /api/student/academics", s.requireStudent(s.saveStudentAcademics))
}

func (s *Server) studentAcademics(w http.ResponseWriter, r *http.Request) {
	a, err := s.store.GetAcademics(r.Context(), currentStudent(r).ID)
	if err != nil {
		s.serverError(w, "get academics", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"academics": a})
}

func (s *Server) saveStudentAcademics(w http.ResponseWriter, r *http.Request) {
	var a store.Academics
	if !decodeJSONMax(w, r, &a, 64<<10) {
		return
	}
	if fields := validateAcademics(&a, time.Now()); len(fields) > 0 {
		fieldErrors(w, fields)
		return
	}
	saved, err := s.store.SaveAcademics(r.Context(), currentStudent(r).ID, a)
	if err != nil {
		s.serverError(w, "save academics", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"academics": saved})
}

// validateAcademics tidies the record in place and returns field errors keyed
// like "plus2.gpa" or "englishTests.0.overall".
func validateAcademics(a *store.Academics, now time.Time) map[string]string {
	fields := map[string]string{}
	levels := []struct {
		key string
		q   **store.Qualification
	}{{"see", &a.SEE}, {"plus2", &a.Plus2}, {"bachelor", &a.Bachelor}, {"master", &a.Master}}
	for _, l := range levels {
		q := *l.q
		if q == nil || q.Status == "" {
			*l.q = nil // not filled in
			continue
		}
		validateQualification(l.key, q, now, fields)
	}

	if len(a.EnglishTests) > 6 {
		fields["englishTests"] = "Add at most 6 tests."
	} else {
		for i := range a.EnglishTests {
			validateEnglishTest(fmt.Sprintf("englishTests.%d", i), &a.EnglishTests[i], now, fields)
		}
	}
	a.Gaps = strings.TrimSpace(a.Gaps)
	if len([]rune(a.Gaps)) > 3000 {
		fields["gaps"] = "Keep this under 3000 characters."
	}
	a.UpdatedAt = nil
	return fields
}

func validateQualification(key string, q *store.Qualification, now time.Time, fields map[string]string) {
	f := func(name, msg string) { fields[key+"."+name] = msg }
	if !qualificationStatus[q.Status] {
		f("status", "Choose a status from the list.")
	}
	if q.Board = strings.TrimSpace(q.Board); q.Board != "" && !academicBoards[key][q.Board] {
		f("board", "Choose from the list.")
	}
	q.Institution, q.Programme = clip(q.Institution, 150), clip(q.Programme, 150)
	q.Result, q.EnglishGrade = clip(q.Result, 60), clip(q.EnglishGrade, 20)
	if q.Notes = strings.TrimSpace(q.Notes); len([]rune(q.Notes)) > 1000 {
		f("notes", "Keep notes under 1000 characters.")
	}
	thisYear := now.Year()
	for _, y := range []struct {
		name string
		v    *int
	}{{"startYear", q.StartYear}, {"endYear", q.EndYear}} {
		switch {
		case y.v == nil:
		case *y.v > 2050:
			f(y.name, fmt.Sprintf("Use the year in AD: subtract 57 from the BS year (%d BS is about %d).", *y.v, *y.v-57))
		case *y.v < 1980 || *y.v > thisYear+7:
			f(y.name, "Enter a year between 1980 and "+fmt.Sprint(thisYear+7)+".")
		}
	}
	if q.StartYear != nil && q.EndYear != nil && *q.StartYear > *q.EndYear && fields[key+".startYear"] == "" && fields[key+".endYear"] == "" {
		f("endYear", "The end year is before the start year.")
	}
	if q.Status == "completed" && q.EndYear != nil && *q.EndYear > thisYear {
		f("endYear", "A completed course can't end after this year. Choose \"Studying now\" instead.")
	}
	if q.GPA != nil && (*q.GPA < 0 || *q.GPA > 4) {
		f("gpa", "GPA is out of 4.0. If yours is out of 10, put it under Notes.")
	}
	if q.Percent != nil && (*q.Percent < 0 || *q.Percent > 100) {
		f("percent", "Enter a percentage from 0 to 100.")
	}
	if key == "bachelor" || key == "master" {
		if q.Years != nil && (*q.Years < 1 || *q.Years > 6) {
			f("years", "Enter 1 to 6 years.")
		}
		if q.Backlogs != nil && (*q.Backlogs < 0 || *q.Backlogs > 60) {
			f("backlogs", "Enter 0 to 60.")
		}
	} else {
		q.Years, q.Backlogs = nil, nil
	}
	if key == "see" {
		q.Programme = ""
	}
}

func validateEnglishTest(key string, t *store.EnglishTest, now time.Time, fields map[string]string) {
	f := func(name, msg string) { fields[key+"."+name] = msg }
	scale, ok := englishScales[t.Test]
	if !ok {
		f("test", "Choose a test from the list.")
		return
	}
	if !englishTestStatus[t.Status] {
		f("status", "Choose taken or booked.")
	}
	t.Name = clip(t.Name, 60)
	if t.Test == "other" && t.Name == "" {
		f("name", "Name the test.")
	}
	if t.Test != "other" {
		t.Name = ""
	}
	if t.Date = strings.TrimSpace(t.Date); t.Date != "" {
		d, err := time.Parse("2006-01-02", t.Date)
		switch {
		case err != nil:
			f("date", "Enter a date.")
		case d.Year() < 2000:
			f("date", "Enter a date after 2000.")
		case t.Status == "taken" && d.After(now):
			f("date", "A test you've taken can't be in the future. Choose \"Booked\" instead.")
		case d.After(now.AddDate(2, 0, 0)):
			f("date", "Enter a date within the next two years.")
		}
	}
	if t.Status == "booked" {
		t.Overall, t.Listening, t.Reading, t.Writing, t.Speaking = nil, nil, nil, nil, nil
		return
	}
	if t.Overall == nil {
		f("overall", "Enter the overall score.")
	}
	check := func(name string, v *float64, lo, hi float64) {
		if v == nil {
			return
		}
		switch {
		case *v < lo || *v > hi:
			f(name, fmt.Sprintf("Enter %g to %g.", lo, hi))
		case scale.step > 0 && math.Abs(math.Round(*v/scale.step)*scale.step-*v) > 1e-9:
			f(name, fmt.Sprintf("Scores go up in steps of %g.", scale.step))
		}
	}
	check("overall", t.Overall, scale.min, scale.max)
	check("listening", t.Listening, scale.secMin, scale.secMax)
	check("reading", t.Reading, scale.secMin, scale.secMax)
	check("writing", t.Writing, scale.secMin, scale.secMax)
	check("speaking", t.Speaking, scale.secMin, scale.secMax)
}
