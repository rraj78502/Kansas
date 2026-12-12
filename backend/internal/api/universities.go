package api

import (
	"math"
	"net/http"
	"net/url"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/rraj78502/Kansas/backend/internal/store"
)

// University requirements for Nepali applicants, kept by counsellors and
// shown in the course finder. Admin-only.

func (s *Server) universityRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/admin/universities", s.need("courses.manage", s.listUniversities))
	mux.HandleFunc("GET /api/admin/universities/{id}", s.need("courses.manage", s.getUniversity))
	mux.HandleFunc("PUT /api/admin/universities/{id}", s.need("courses.manage", s.saveUniversity))
	mux.HandleFunc("DELETE /api/admin/universities/{id}", s.need("courses.manage", s.deleteUniversity))
}

func (s *Server) listUniversities(w http.ResponseWriter, r *http.Request) {
	list, err := s.store.ListUniversities(r.Context())
	if err != nil {
		s.serverError(w, "list universities", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": list})
}

func (s *Server) getUniversity(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if len(id) > 64 {
		http.NotFound(w, r)
		return
	}
	u, err := s.store.GetUniversity(r.Context(), id)
	if s.notFoundOr(w, err, "get university") {
		return
	}
	writeJSON(w, http.StatusOK, u)
}

func (s *Server) saveUniversity(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if len(id) > 64 {
		http.NotFound(w, r)
		return
	}
	u, err := s.store.GetUniversity(r.Context(), id)
	if s.notFoundOr(w, err, "get university") {
		return
	}
	var req store.UniversityRequirement
	if !decodeJSON(w, r, &req) {
		return
	}
	req.ProviderID, req.ProviderName = u.ID, u.Name
	if errs := validateRequirement(&req); len(errs) > 0 {
		fieldErrors(w, errs)
		return
	}
	saved, err := s.store.SaveUniversityRequirement(r.Context(), req, currentUser(r).ID)
	if err != nil {
		s.serverError(w, "save university", err)
		return
	}
	s.log.Info("university requirements saved", "provider", id, "by", currentUser(r).ID)
	writeJSON(w, http.StatusOK, saved)
}

func (s *Server) deleteUniversity(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if s.notFoundOr(w, s.store.DeleteUniversityRequirement(r.Context(), id), "delete university") {
		return
	}
	s.log.Info("university requirements cleared", "provider", id, "by", currentUser(r).ID)
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

// validateRequirement checks ranges and tidies text in place.
func validateRequirement(r *store.UniversityRequirement) map[string]string {
	errs := map[string]string{}
	rng := func(field string, v *float64, lo, hi float64, msg string) {
		if v != nil && (math.IsNaN(*v) || *v < lo || *v > hi) {
			errs[field] = msg
		}
	}
	rng("ugMinPercent", r.UGMinPercent, 0, 100, "Enter a percentage from 0 to 100.")
	rng("pgMinPercent", r.PGMinPercent, 0, 100, "Enter a percentage from 0 to 100.")
	rng("ugMinGpa", r.UGMinGPA, 0, 4, "Enter a GPA from 0 to 4.")
	rng("pgMinGpa", r.PGMinGPA, 0, 4, "Enter a GPA from 0 to 4.")
	for field, v := range map[string]*float64{"ieltsUgOverall": r.IELTSUGOverall, "ieltsUgMin": r.IELTSUGMin,
		"ieltsPgOverall": r.IELTSPGOverall, "ieltsPgMin": r.IELTSPGMin} {
		if v != nil && (*v < 0 || *v > 9 || math.Mod(*v*2, 1) != 0) {
			errs[field] = "IELTS scores go from 0 to 9 in steps of 0.5."
		}
	}
	pair := func(field string, lo, hi *float64) {
		if lo != nil && hi != nil && *lo > *hi {
			errs[field] = "The lowest band can't be above the overall score."
		}
	}
	pair("ieltsUgMin", r.IELTSUGMin, r.IELTSUGOverall)
	pair("ieltsPgMin", r.IELTSPGMin, r.IELTSPGOverall)
	money := func(field string, v *int) {
		if v != nil && (*v < 0 || *v > 200000) {
			errs[field] = "Enter an amount in pounds, up to £200,000."
		}
	}
	money("feeUgMin", r.FeeUGMin)
	money("feeUgMax", r.FeeUGMax)
	money("feePgMin", r.FeePGMin)
	money("feePgMax", r.FeePGMax)
	money("deposit", r.Deposit)
	if r.FeeUGMin != nil && r.FeeUGMax != nil && *r.FeeUGMin > *r.FeeUGMax {
		errs["feeUgMax"] = "The highest fee can't be below the lowest."
	}
	if r.FeePGMin != nil && r.FeePGMax != nil && *r.FeePGMin > *r.FeePGMax {
		errs["feePgMax"] = "The highest fee can't be below the lowest."
	}
	if !oneOf(r.UGFoundation, "", "direct", "below_min", "always") {
		errs["ugFoundation"] = "Choose an option."
	}
	texts := map[string]*string{"englishWaiver": &r.EnglishWaiver, "otherTests": &r.OtherTests, "scholarships": &r.Scholarships,
		"intakes": &r.Intakes, "deadlines": &r.Deadlines, "notes": &r.Notes, "nepalUrl": &r.NepalURL}
	for field, p := range texts {
		*p = strings.TrimSpace(*p)
		if utf8.RuneCountInString(*p) > 2000 {
			errs[field] = "Keep this under 2,000 characters."
		}
	}
	if r.NepalURL != "" {
		u, err := url.Parse(r.NepalURL)
		if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" || len(r.NepalURL) > 500 {
			errs["nepalUrl"] = "Enter a full web address starting with https://"
		}
	}
	if r.VerifiedOn != nil {
		v := strings.TrimSpace(*r.VerifiedOn)
		if v == "" {
			r.VerifiedOn = nil
		} else if d, err := time.Parse("2006-01-02", v); err != nil || d.After(time.Now().Add(24*time.Hour)) || d.Year() < 2000 {
			errs["verifiedOn"] = "Enter the date you checked these details (not in the future)."
		} else {
			r.VerifiedOn = &v
		}
	}
	return errs
}
