package api

import (
	"encoding/csv"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/rraj78502/Kansas/backend/internal/store"
)

func (s *Server) stats(w http.ResponseWriter, r *http.Request) {
	st, err := s.store.Stats(r.Context())
	if err != nil {
		s.serverError(w, "stats", err)
		return
	}
	writeJSON(w, http.StatusOK, st)
}

// ---------- Enquiries ----------

func enquiryFilter(r *http.Request) store.EnquiryFilter {
	q := r.URL.Query()
	f := store.EnquiryFilter{Query: strings.TrimSpace(q.Get("q"))}
	if slices.Contains(store.EnquiryStatuses, q.Get("status")) {
		f.Status = q.Get("status")
	}
	if src := q.Get("source"); src == "contact" || src == "visa" || src == "visa-check" || src == "popup" || src == "form" || src == "walk-in" {
		f.Source = src
	}
	if id, err := strconv.ParseInt(q.Get("form"), 10, 64); err == nil && id > 0 {
		f.FormID = id
	}
	if c := q.Get("campaign"); c == "(none)" {
		f.Campaign = c
	} else {
		f.Campaign = cleanTag(c)
	}
	return f
}

func (s *Server) listEnquiries(w http.ResponseWriter, r *http.Request) {
	f := enquiryFilter(r)
	pageNum, size, offset := page(r)
	f.Limit, f.Offset = size, offset
	items, total, err := s.store.ListEnquiries(r.Context(), f)
	if err != nil {
		s.serverError(w, "list enquiries", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items, "total": total, "page": pageNum, "pageSize": size})
}

func (s *Server) getEnquiry(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	e, err := s.store.GetEnquiry(r.Context(), id)
	if s.notFoundOr(w, err, "get enquiry") {
		return
	}
	writeJSON(w, http.StatusOK, e)
}

func (s *Server) updateEnquiry(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	var req struct {
		Status *string `json:"status"`
		Notes  *string `json:"notes"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	errs := map[string]string{}
	if req.Status != nil && !slices.Contains(store.EnquiryStatuses, *req.Status) {
		errs["status"] = "Unknown status."
	}
	if req.Notes != nil && utf8.RuneCountInString(*req.Notes) > 5000 {
		errs["notes"] = "Notes must be under 5000 characters."
	}
	if len(errs) > 0 {
		fieldErrors(w, errs)
		return
	}
	e, err := s.store.UpdateEnquiry(r.Context(), id, store.EnquiryUpdate{Status: req.Status, Notes: req.Notes})
	if s.notFoundOr(w, err, "update enquiry") {
		return
	}
	s.log.Info("enquiry updated", "id", id, "by", currentUser(r).ID)
	writeJSON(w, http.StatusOK, e)
}

func (s *Server) deleteEnquiry(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	if s.notFoundOr(w, s.store.DeleteEnquiry(r.Context(), id), "delete enquiry") {
		return
	}
	s.log.Info("enquiry deleted", "id", id, "by", currentUser(r).ID)
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) exportEnquiries(w http.ResponseWriter, r *http.Request) {
	f := enquiryFilter(r)
	f.Limit = 50_000
	items, _, err := s.store.ListEnquiries(r.Context(), f)
	if err != nil {
		s.serverError(w, "export enquiries", err)
		return
	}
	cw := startCSV(w, "enquiries")
	cw.Write([]string{"ID", "Received (Nepal time)", "Status", "Form", "Name", "Email", "Phone", "Course", "Country", "Visa type", "Message", "Notes", //nolint:errcheck
		"Answers", "Campaign", "UTM source", "UTM medium", "UTM campaign", "Referrer", "Landing page", "Channel"})
	for _, e := range items {
		form := e.Source
		if e.FormName != "" {
			form = e.FormName
		}
		answers := make([]string, 0, len(e.Details))
		for _, d := range e.Details {
			answers = append(answers, d.Label+": "+d.Value)
		}
		cw.Write(safeRow(strconv.FormatInt(e.ID, 10), nepalTime(e.CreatedAt), e.Status, form, e.Name, e.Email, e.Phone, //nolint:errcheck
			e.Course, e.Country, e.VisaType, e.Message, e.Notes, strings.Join(answers, "; "),
			e.Campaign, e.UTMSource, e.UTMMedium, e.UTMCampaign, e.ReferrerHost, e.LandingPath, e.Channel))
	}
	cw.Flush()
}

// ---------- Subscribers ----------

func (s *Server) listSubscribers(w http.ResponseWriter, r *http.Request) {
	pageNum, size, offset := page(r)
	items, total, err := s.store.ListSubscribers(r.Context(), strings.TrimSpace(r.URL.Query().Get("q")), size, offset)
	if err != nil {
		s.serverError(w, "list subscribers", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items, "total": total, "page": pageNum, "pageSize": size})
}

func (s *Server) exportSubscribers(w http.ResponseWriter, r *http.Request) {
	items, _, err := s.store.ListSubscribers(r.Context(), "", 100_000, 0)
	if err != nil {
		s.serverError(w, "export subscribers", err)
		return
	}
	cw := startCSV(w, "subscribers")
	cw.Write([]string{"Email", "Subscribed (Nepal time)"}) //nolint:errcheck
	for _, sub := range items {
		cw.Write(safeRow(sub.Email, nepalTime(sub.CreatedAt))) //nolint:errcheck
	}
	cw.Flush()
}

func (s *Server) deleteSubscriber(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	if s.notFoundOr(w, s.store.DeleteSubscriber(r.Context(), id), "delete subscriber") {
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

// ---------- Admin users ----------

func (s *Server) listUsers(w http.ResponseWriter, r *http.Request) {
	users, err := s.store.ListUsers(r.Context())
	if err != nil {
		s.serverError(w, "list users", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": users})
}

func (s *Server) createUser(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Email    string `json:"email"`
		Name     string `json:"name"`
		Password string `json:"password"`
		RoleID   int64  `json:"roleId"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	email := strings.ToLower(strings.TrimSpace(req.Email))
	name := strings.TrimSpace(req.Name)
	errs := map[string]string{}
	if !validEmail(email) {
		errs["email"] = "Please enter a valid email address."
	}
	if n := utf8.RuneCountInString(name); n < 2 || n > 120 {
		errs["name"] = "Please enter a name."
	}
	if msg := ValidatePassword(req.Password); msg != "" {
		errs["password"] = msg
	}
	if req.RoleID == 0 {
		errs["roleId"] = "Choose a role."
	}
	if len(errs) > 0 {
		fieldErrors(w, errs)
		return
	}
	hash, err := HashPassword(req.Password)
	if err != nil {
		s.serverError(w, "hash password", err)
		return
	}
	// The person chose nothing themselves yet, so they pick their own password at first sign-in.
	u, err := s.store.CreateUser(r.Context(), email, name, hash, req.RoleID, true)
	if errors.Is(err, store.ErrConflict) {
		fieldErrors(w, map[string]string{"email": "An admin with this email already exists."})
		return
	}
	if errors.Is(err, store.ErrNotFound) {
		fieldErrors(w, map[string]string{"roleId": "Choose a role."})
		return
	}
	if err != nil {
		s.serverError(w, "create user", err)
		return
	}
	s.log.Info("admin user created", "id", u.ID, "by", currentUser(r).ID)
	writeJSON(w, http.StatusCreated, u)
}

func (s *Server) deleteUser(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	if id == currentUser(r).ID {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "You can't delete your own account."})
		return
	}
	target, err := s.store.GetUser(r.Context(), id)
	if s.notFoundOr(w, err, "get user") {
		return
	}
	if target.Can("staff.manage") {
		n, err := s.store.CountUsersWith(r.Context(), "staff.manage")
		if err != nil {
			s.serverError(w, "count staff managers", err)
			return
		}
		if n <= 1 {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "This is the last account that can manage staff, so it can't be deleted."})
			return
		}
	}
	if s.notFoundOr(w, s.store.DeleteUser(r.Context(), id), "delete user") {
		return
	}
	s.log.Info("admin user deleted", "id", id, "by", currentUser(r).ID)
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

// setUserPassword gives another admin a new password and signs them out everywhere.
func (s *Server) setUserPassword(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	if id == currentUser(r).ID {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "Change your own password under My account."})
		return
	}
	hash, ok := s.newPasswordHash(w, r)
	if !ok {
		return
	}
	// A password someone else chose is only for the next sign-in.
	if s.notFoundOr(w, s.store.SetPassword(r.Context(), id, hash, true), "set password") {
		return
	}
	if err := s.store.DeleteOtherSessions(r.Context(), id, []byte{}); err != nil {
		s.serverError(w, "revoke sessions", err)
		return
	}
	s.log.Info("admin password set by another admin", "id", id, "by", currentUser(r).ID)
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

// ---------- Helpers ----------

// newPasswordHash reads {"password": "..."}, checks it and returns its hash,
// or writes the error and reports false.
func (s *Server) newPasswordHash(w http.ResponseWriter, r *http.Request) (string, bool) {
	var req struct {
		Password string `json:"password"`
	}
	if !decodeJSON(w, r, &req) {
		return "", false
	}
	if msg := ValidatePassword(req.Password); msg != "" {
		fieldErrors(w, map[string]string{"password": msg})
		return "", false
	}
	hash, err := HashPassword(req.Password)
	if err != nil {
		s.serverError(w, "hash password", err)
		return "", false
	}
	return hash, true
}

// notFoundOr writes a 404 or 500 for err and reports whether it did.
func (s *Server) notFoundOr(w http.ResponseWriter, err error, op string) bool {
	switch {
	case err == nil:
		return false
	case errors.Is(err, store.ErrNotFound):
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "Not found."})
	default:
		s.serverError(w, op, err)
	}
	return true
}

var nepal = func() *time.Location {
	if loc, err := time.LoadLocation("Asia/Kathmandu"); err == nil {
		return loc
	}
	return time.FixedZone("NPT", 5*3600+45*60)
}()

func nepalTime(t time.Time) string { return t.In(nepal).Format("2006-01-02 15:04") }

func startCSV(w http.ResponseWriter, name string) *csv.Writer {
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="kansas-%s-%s.csv"`, name, time.Now().In(nepal).Format("2006-01-02")))
	w.Write([]byte("\xef\xbb\xbf")) //nolint:errcheck // BOM so Excel reads UTF-8
	return csv.NewWriter(w)
}

// safeRow stops spreadsheet apps from treating submitted text as a formula.
// Phone numbers like "+977 98..." are left alone.
func safeRow(cells ...string) []string {
	for i, c := range cells {
		if c == "" {
			continue
		}
		switch c[0] {
		case '=', '@', '\t', '\r':
			cells[i] = "'" + c
		case '+', '-':
			if !phoneRe.MatchString(c) {
				cells[i] = "'" + c
			}
		}
	}
	return cells
}
