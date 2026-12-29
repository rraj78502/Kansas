package api

import (
	"errors"
	"net/http"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/rraj78502/Kansas/backend/internal/store"
)

// Permission is one thing a staff role can be allowed to do. Each admin route
// names the permission it needs (see need); "*" in a role grants all of them.
type Permission struct {
	Key         string `json:"key"`
	Label       string `json:"label"`
	Description string `json:"description"`
	Group       string `json:"group"`
}

var Permissions = []Permission{
	{"dashboard.view", "Analytics", "Visitor analytics and charts.", "Overview"},
	{"reports.view", "Business reports", "Lead, application, visa and team reports, and the weekly summary email. Money figures also need Invoices.", "Overview"},
	{"enquiries.manage", "Enquiries", "Read, update, export and delete enquiries.", "Enquiries"},
	{"applications.manage", "Applications", "Turn interests into applications and move them through their stages.", "Enquiries"},
	{"documents.view", "Student documents: open", "Open and download students' documents (passports, statements). Every opening is logged.", "Enquiries"},
	{"documents.manage", "Student documents: review", "Upload for students, approve documents or ask for a new copy.", "Enquiries"},
	{"documents.override", "Student documents: override", "Move an application on even though required documents aren't approved, with a reason.", "Enquiries"},
	{"visas.view", "Visa appointments: today", "See today's visa appointments (times and names only), for the front desk.", "Enquiries"},
	{"visas.manage", "Visa stage", "Record visa appointments, visa office requests, decisions and the funds check.", "Enquiries"},
	{"partners.view", "Partners: view", "See partner universities and colleges and link applications to them (no commission rates).", "Enquiries"},
	{"partners.manage", "Partners: manage", "Add and edit partners, their contacts and commission rates.", "Enquiries"},
	{"invoices.manage", "Invoices", "Create, issue and void invoices, and record payments.", "Enquiries"},
	{"tasks.use", "Tasks", "Keep a task list, give tasks to colleagues and see tasks about students.", "Enquiries"},
	{"tasks.all", "Tasks: whole team", "See and reassign everyone's tasks, and the team overview.", "Enquiries"},
	{"checkins.manage", "Office check-in", "See the reception queue, add walk-ins, call visitors in and close visits.", "Enquiries"},
	{"checkins.setup", "Office check-in: set up", "Turn QR check-in on or off, print the poster and replace its code.", "Enquiries"},
	{"messages.send", "Email and SMS", "Email or text a student from their record, using templates.", "Enquiries"},
	{"messages.templates", "Message templates", "Write and change the shared email and SMS templates.", "Enquiries"},
	{"campaigns.manage", "Campaigns", "Send an email or SMS to many students at once, and keep the do-not-contact list.", "Enquiries"},
	{"automations.manage", "Automations", "Set up rules that give new enquiries to staff, add tasks and send templates on their own.", "Enquiries"},
	{"departures.manage", "Pre-departure", "Departures board, travel details, briefings and ticking tasks for students.", "Enquiries"},
	{"quotations.manage", "Quotations", "Build cost estimates for leads and share them by link.", "Enquiries"},
	{"subscribers.manage", "Subscribers", "Newsletter subscribers: list, export and delete.", "Enquiries"},
	{"students.view", "View student accounts", "See student accounts, their profiles and practice history.", "Students"},
	{"students.manage", "Manage student accounts", "Set a student's password or delete their account.", "Students"},
	{"students.impersonate", "Sign in as a student", "Open the portal as a student to help them. Every sign-in is logged.", "Students"},
	{"questions.manage", "Interview questions", "Edit the visa interview practice questions.", "Students"},
	{"ielts.manage", "IELTS tests", "Create, edit, publish and delete IELTS books, tests and sections.", "Students"},
	{"chats.view", "AI chat transcripts", "Read visitors' and students' conversations with the AI assistant.", "Students"},
	{"courses.manage", "Course finder and universities", "Search courses and edit university requirements.", "Courses"},
	{"content.manage", "Website content", "Pages, blog, guides, success stories, tool figures and images.", "Website"},
	{"files.manage", "Files", "Upload, download and delete files in the file store.", "Website"},
	{"notifications.send", "Push notifications", "Send push notifications to subscribers.", "Website"},
	{"settings.manage", "Company and AI settings", "Contact details, email settings and AI configuration.", "System"},
	{"staff.manage", "Staff and roles", "Create staff accounts, set their passwords and roles, and edit roles.", "System"},
}

func validPermission(key string) bool {
	return slices.ContainsFunc(Permissions, func(p Permission) bool { return p.Key == key })
}

// need wraps a handler so that it runs only for signed-in staff whose role
// grants perm. perm may list alternatives separated by "|"; "" means any
// signed-in staff member.
func (s *Server) need(perm string, next http.HandlerFunc) http.HandlerFunc {
	return s.requireAdmin(func(w http.ResponseWriter, r *http.Request) {
		if perm != "" {
			u := currentUser(r)
			ok := false
			for _, p := range strings.Split(perm, "|") {
				if u.Can(p) {
					ok = true
					break
				}
			}
			if !ok {
				writeJSON(w, http.StatusForbidden, map[string]string{"error": "Your role doesn't allow this. Ask an admin if you need access."})
				return
			}
		}
		next(w, r)
	})
}

// ---------- Roles ----------

func (s *Server) listRoles(w http.ResponseWriter, r *http.Request) {
	roles, err := s.store.ListRoles(r.Context())
	if err != nil {
		s.serverError(w, "list roles", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": roles, "permissions": Permissions})
}

func (s *Server) saveRole(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Name        string   `json:"name"`
		Description string   `json:"description"`
		Permissions []string `json:"permissions"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	role := store.Role{Name: strings.TrimSpace(req.Name), Description: strings.TrimSpace(req.Description)}
	if id := r.PathValue("id"); id != "" {
		n, ok := pathID(w, r)
		if !ok {
			return
		}
		role.ID = n
	}
	errs := map[string]string{}
	if n := utf8.RuneCountInString(role.Name); n < 2 || n > 40 {
		errs["name"] = "Give the role a name of 2–40 characters."
	}
	if utf8.RuneCountInString(role.Description) > 300 {
		errs["description"] = "Keep the description under 300 characters."
	}
	seen := map[string]bool{}
	role.Permissions = []string{}
	for _, p := range req.Permissions {
		if !validPermission(p) {
			errs["permissions"] = "Unknown permission " + p + "."
			continue
		}
		if !seen[p] {
			seen[p] = true
			role.Permissions = append(role.Permissions, p)
		}
	}
	if len(errs) > 0 {
		fieldErrors(w, errs)
		return
	}
	if role.ID != 0 {
		old, err := s.store.GetRole(r.Context(), role.ID)
		if s.notFoundOr(w, err, "get role") {
			return
		}
		if old.BuiltIn {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "The Admin role always has full access and can't be changed."})
			return
		}
		// Don't let staff lock themselves out of this page by editing their own role.
		if currentUser(r).RoleID == role.ID && !seen["staff.manage"] {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "You can't remove “Staff and roles” from your own role."})
			return
		}
	}
	saved, err := s.store.SaveRole(r.Context(), role)
	if errors.Is(err, store.ErrConflict) {
		fieldErrors(w, map[string]string{"name": "A role with this name already exists."})
		return
	}
	if s.notFoundOr(w, err, "save role") {
		return
	}
	s.log.Info("admin role saved", "role", saved.ID, "name", saved.Name, "by", currentUser(r).ID)
	writeJSON(w, http.StatusOK, saved)
}

func (s *Server) deleteRole(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	err := s.store.DeleteRole(r.Context(), id)
	if errors.Is(err, store.ErrConflict) {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "Some staff still have this role. Give them another role first."})
		return
	}
	if errors.Is(err, store.ErrNotFound) {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "Role not found, or it's the built-in Admin role."})
		return
	}
	if err != nil {
		s.serverError(w, "delete role", err)
		return
	}
	s.log.Info("admin role deleted", "role", id, "by", currentUser(r).ID)
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) setUserRole(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	var req struct {
		RoleID int64 `json:"roleId"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	if id == currentUser(r).ID {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "You can't change your own role. Ask another admin."})
		return
	}
	user, err := s.store.GetUser(r.Context(), id)
	if s.notFoundOr(w, err, "get user") {
		return
	}
	role, err := s.store.GetRole(r.Context(), req.RoleID)
	if errors.Is(err, store.ErrNotFound) {
		fieldErrors(w, map[string]string{"roleId": "Choose a role."})
		return
	}
	if err != nil {
		s.serverError(w, "get role", err)
		return
	}
	if err := s.store.SetUserRole(r.Context(), id, role.ID); s.notFoundOr(w, err, "set role") {
		return
	}
	s.log.Info("admin role changed", "user", id, "from", user.RoleName, "to", role.Name, "by", currentUser(r).ID)
	updated, err := s.store.GetUser(r.Context(), id)
	if err != nil {
		s.serverError(w, "get user", err)
		return
	}
	writeJSON(w, http.StatusOK, updated)
}

// allowedWhileChangingPassword lists the routes a user who must choose a new
// password can still use.
var allowedWhileChangingPassword = map[string]bool{
	"/api/admin/auth/me":       true,
	"/api/admin/auth/password": true,
	"/api/admin/auth/logout":   true,
}
