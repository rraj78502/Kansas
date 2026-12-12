package api

import (
	"net/http"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/rraj78502/Kansas/backend/internal/store"
)

// Course finder: UK courses from the UCAS data in ucas_courses, for
// counsellors only. Every route is behind requireAdmin.

const coursePageSize = 25

func (s *Server) courseRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/admin/courses", s.need("courses.manage", s.searchCourses))
	mux.HandleFunc("GET /api/admin/courses/filters", s.need("courses.manage", s.courseFilters))
	mux.HandleFunc("GET /api/admin/courses/{id}", s.need("courses.manage", s.getCourse))
}

func (s *Server) searchCourses(w http.ResponseWriter, r *http.Request) {
	v := r.URL.Query()
	num := func(key string, lo, hi int) (int, bool) {
		raw := strings.TrimSpace(v.Get(key))
		if raw == "" {
			return 0, true
		}
		n, err := strconv.Atoi(raw)
		return n, err == nil && n >= lo && n <= hi
	}
	q := store.CourseQuery{
		Text:          strings.TrimSpace(v.Get("q")),
		Level:         v.Get("level"),
		Mode:          v.Get("mode"),
		Country:       v.Get("country"),
		Provider:      v.Get("provider"),
		International: v.Get("intl") == "1",
		Partner:       v.Get("partner") == "1",
		Saved:         v.Get("saved") == "1",
		Sort:          v.Get("sort"),
		Limit:         coursePageSize,
	}
	year, okYear := num("year", 2000, 2100)
	points, okPoints := num("points", 0, 999)
	page, okPage := num("page", 1, 10000)
	if !okYear || !okPoints || !okPage || utf8.RuneCountInString(q.Text) > 200 ||
		!oneOf(q.Level, "", "Undergraduate", "Postgraduate") || !oneOf(q.Sort, "", "relevance", "title", "university", "points") ||
		len(q.Mode) > 50 || len(q.Country) > 50 || len(q.Provider) > 200 {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "Check the search filters."})
		return
	}
	q.Year, q.MaxPoints = year, points
	if page > 1 {
		q.Offset = (page - 1) * coursePageSize
	}
	list, total, err := s.store.SearchCourses(r.Context(), q)
	if err != nil {
		s.serverError(w, "search courses", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": list, "total": total, "page": max(page, 1), "pageSize": coursePageSize})
}

func oneOf(v string, allowed ...string) bool {
	for _, a := range allowed {
		if v == a {
			return true
		}
	}
	return false
}

func (s *Server) courseFilters(w http.ResponseWriter, r *http.Request) {
	f, err := s.store.CourseFilters(r.Context())
	if err != nil {
		s.serverError(w, "course filters", err)
		return
	}
	writeJSON(w, http.StatusOK, f)
}

func (s *Server) getCourse(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if len(id) > 64 {
		http.NotFound(w, r)
		return
	}
	d, err := s.store.GetCourse(r.Context(), id)
	if s.notFoundOr(w, err, "get course") {
		return
	}
	writeJSON(w, http.StatusOK, d)
}
