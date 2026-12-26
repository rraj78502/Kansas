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

	"github.com/rraj78502/Kansas/backend/internal/notify"
	"github.com/rraj78502/Kansas/backend/internal/store"
)

// Tasks: staff to-dos. See docs/plans/tasks.md.

var timeRe = regexp.MustCompile(`^([01]\d|2[0-3]):[0-5]\d$`)

// canSeeTask: Managers see all; others see their own, ones they created,
// unassigned ones, and ones about a student whose record they can open.
func canSeeTask(u store.User, t store.Task) bool {
	if u.Can("tasks.all") {
		return true
	}
	if t.AssigneeID == nil || *t.AssigneeID == u.ID || (t.CreatedByID != nil && *t.CreatedByID == u.ID) {
		return true
	}
	return (t.PersonKey != "" || t.ApplicationID != nil) && (u.Can("enquiries.manage") || u.Can("applications.manage"))
}

type taskStaff struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
	Role string `json:"role"`
}

func (s *Server) taskStaff(ctx context.Context) ([]taskStaff, error) {
	users, err := s.store.ListUsers(ctx)
	if err != nil {
		return nil, err
	}
	out := []taskStaff{}
	for _, u := range users {
		if u.Can("tasks.use") || u.Can("tasks.all") {
			out = append(out, taskStaff{u.ID, cmpOr(u.Name, u.Email), u.RoleName})
		}
	}
	return out, nil
}

func (s *Server) listTasks(w http.ResponseWriter, r *http.Request) {
	ctx, q, u := r.Context(), r.URL.Query(), currentUser(r)
	pageNum, size, offset := page(r)
	f := store.TaskFilter{Status: q.Get("status"), When: q.Get("when"), Query: q.Get("q"), Limit: size, Offset: offset}
	if !slices.Contains([]string{"", "open", "done", "cancelled", "all"}, f.Status) {
		f.Status = "open"
	}
	record := false
	if id, _ := strconv.ParseInt(q.Get("enquiry"), 10, 64); id > 0 {
		e, err := s.store.GetEnquiry(ctx, id)
		if s.notFoundOr(w, err, "get enquiry") {
			return
		}
		if e.PersonKey == "" {
			writeJSON(w, http.StatusOK, map[string]any{"items": []store.Task{}, "total": 0, "page": 1, "pageSize": size})
			return
		}
		f.PersonKey, record = e.PersonKey, true
	}
	if id, _ := strconv.ParseInt(q.Get("application"), 10, 64); id > 0 {
		f.ApplicationID, record = id, true
	}
	switch a := q.Get("assignee"); a {
	case "", "me":
		if !record {
			f.AssigneeID = u.ID
		}
	case "none":
		f.AssigneeID = -1
	case "all":
	default:
		f.AssigneeID, _ = strconv.ParseInt(a, 10, 64)
	}
	if !u.Can("tasks.all") && !(record && (u.Can("enquiries.manage") || u.Can("applications.manage"))) {
		f.VisibleTo = u.ID
	}
	items, total, err := s.store.ListTasks(ctx, f)
	if err != nil {
		s.serverError(w, "list tasks", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items, "total": total, "page": pageNum, "pageSize": size})
}

func (s *Server) taskSummary(w http.ResponseWriter, r *http.Request) {
	ctx, u := r.Context(), currentUser(r)
	counts, err := s.store.MyTaskCounts(ctx, u.ID)
	if err != nil {
		s.serverError(w, "task counts", err)
		return
	}
	staff, err := s.taskStaff(ctx)
	if err != nil {
		s.serverError(w, "task staff", err)
		return
	}
	out := map[string]any{"counts": counts, "staff": staff, "kinds": store.TaskKinds, "me": u.ID, "all": u.Can("tasks.all")}
	if u.Can("enquiries.manage") {
		if out["followUps"], err = s.store.FollowUpsDue(ctx, u.ID, 0); err != nil {
			s.serverError(w, "follow-ups", err)
			return
		}
	}
	if u.Can("tasks.all") {
		if out["team"], err = s.store.TeamTaskLoad(ctx); err != nil {
			s.serverError(w, "team load", err)
			return
		}
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) loadTask(w http.ResponseWriter, r *http.Request) (store.Task, bool) {
	id, ok := pathID(w, r)
	if !ok {
		return store.Task{}, false
	}
	t, err := s.store.GetTask(r.Context(), id)
	if s.notFoundOr(w, err, "get task") {
		return t, false
	}
	if !canSeeTask(currentUser(r), t) {
		http.NotFound(w, r)
		return t, false
	}
	return t, true
}

func (s *Server) getTask(w http.ResponseWriter, r *http.Request) {
	t, ok := s.loadTask(w, r)
	if !ok {
		return
	}
	events, err := s.store.TaskEvents(r.Context(), t.ID)
	if err != nil {
		s.serverError(w, "task events", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"task": t, "events": events})
}

type taskRequest struct {
	Title         *string `json:"title"`
	Details       *string `json:"details"`
	Kind          *string `json:"kind"`
	Priority      *string `json:"priority"`
	AssigneeID    *int64  `json:"assigneeId"`
	DueOn         *string `json:"dueOn"`
	DueTime       *string `json:"dueTime"`
	Repeat        *string `json:"repeat"`
	EnquiryID     int64   `json:"enquiryId"`
	ApplicationID int64   `json:"applicationId"`
}

func (req *taskRequest) validate(creating bool) map[string]string {
	errs := map[string]string{}
	if req.Title != nil {
		v := trimTo(*req.Title, 200)
		req.Title = &v
		if v == "" {
			errs["title"] = "What needs doing?"
		}
	} else if creating {
		errs["title"] = "What needs doing?"
	}
	if req.Details != nil {
		v := trimTo(*req.Details, 4000)
		req.Details = &v
	}
	if req.Kind != nil && !slices.Contains(store.TaskKinds, *req.Kind) {
		errs["kind"] = "Choose a type."
	}
	if req.Priority != nil && !slices.Contains(store.TaskPriorities, *req.Priority) {
		errs["priority"] = "Choose a priority."
	}
	if req.Repeat != nil && !slices.Contains(store.TaskRepeats, *req.Repeat) {
		errs["repeat"] = "Choose how often it repeats."
	}
	if !validDay(req.DueOn) {
		errs["dueOn"] = "Use a valid date."
	}
	if req.DueTime != nil && *req.DueTime != "" && !timeRe.MatchString(*req.DueTime) {
		errs["dueTime"] = "Use a time like 14:30."
	}
	if creating {
		noDate := req.DueOn == nil || *req.DueOn == ""
		if noDate && req.DueTime != nil && *req.DueTime != "" {
			errs["dueTime"] = "Set a date for the time."
		}
		if noDate && req.Repeat != nil && *req.Repeat != "" {
			errs["repeat"] = "A repeating task needs a first date."
		}
	}
	return errs
}

func strOr(p *string, def string) string {
	if p == nil {
		return def
	}
	return *p
}

func (s *Server) createTask(w http.ResponseWriter, r *http.Request) {
	var req taskRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	if errs := req.validate(true); len(errs) > 0 {
		fieldErrors(w, errs)
		return
	}
	u := currentUser(r)
	t := store.Task{Title: *req.Title, Details: strOr(req.Details, ""), Kind: strOr(req.Kind, "todo"), Priority: strOr(req.Priority, "normal"),
		Repeat: strOr(req.Repeat, ""), DueOn: req.DueOn, DueTime: req.DueTime}
	switch {
	case req.AssigneeID == nil:
		t.AssigneeID = &u.ID
	case *req.AssigneeID > 0:
		t.AssigneeID = req.AssigneeID
	}
	err := s.store.CreateTask(r.Context(), &t, store.TaskLink{EnquiryID: req.EnquiryID, ApplicationID: req.ApplicationID}, u.ID)
	var fe *store.FieldError
	if errors.As(err, &fe) {
		fieldErrors(w, map[string]string{fe.Field: fe.Msg})
		return
	}
	if err != nil {
		s.serverError(w, "create task", err)
		return
	}
	out, err := s.store.GetTask(r.Context(), t.ID)
	if err != nil {
		s.serverError(w, "get task", err)
		return
	}
	s.notifyAssignee(r.Context(), out, u)
	writeJSON(w, http.StatusCreated, out)
}

func (s *Server) updateTask(w http.ResponseWriter, r *http.Request) {
	t, ok := s.loadTask(w, r)
	if !ok {
		return
	}
	var req taskRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	if req.EnquiryID != 0 || req.ApplicationID != 0 {
		fieldErrors(w, map[string]string{"enquiryId": "What a task is about can't be changed. Make a new task instead."})
		return
	}
	if errs := req.validate(false); len(errs) > 0 {
		fieldErrors(w, errs)
		return
	}
	if t.Status != "open" {
		writeJSON(w, http.StatusConflict, map[string]string{"error": "Reopen the task before changing it."})
		return
	}
	u := currentUser(r)
	before, after, err := s.store.UpdateTask(r.Context(), t.ID, store.TaskUpdate{Title: req.Title, Details: req.Details, Kind: req.Kind, Priority: req.Priority,
		Repeat: req.Repeat, AssigneeID: req.AssigneeID, DueOn: req.DueOn, DueTime: req.DueTime}, u.ID)
	var fe *store.FieldError
	if errors.As(err, &fe) {
		fieldErrors(w, map[string]string{fe.Field: fe.Msg})
		return
	}
	if s.notFoundOr(w, err, "update task") {
		return
	}
	if after.AssigneeID != nil && (before.AssigneeID == nil || *before.AssigneeID != *after.AssigneeID) {
		s.notifyAssignee(r.Context(), after, u)
	}
	s.getTask(w, r)
}

func (s *Server) setTaskStatus(w http.ResponseWriter, r *http.Request) {
	t, ok := s.loadTask(w, r)
	if !ok {
		return
	}
	var req struct {
		Status string `json:"status"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	if !slices.Contains([]string{"open", "done", "cancelled"}, req.Status) {
		fieldErrors(w, map[string]string{"status": "Choose open, done or cancelled."})
		return
	}
	next, err := s.store.SetTaskStatus(r.Context(), t.ID, req.Status, currentUser(r).ID, nepalDay(time.Now()))
	if s.notFoundOr(w, err, "task status") {
		return
	}
	out, err := s.store.GetTask(r.Context(), t.ID)
	if err != nil {
		s.serverError(w, "get task", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"task": out, "nextTaskId": next})
}

func (s *Server) addTaskComment(w http.ResponseWriter, r *http.Request) {
	t, ok := s.loadTask(w, r)
	if !ok {
		return
	}
	var req struct {
		Body string `json:"body"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	req.Body = trimTo(req.Body, 4000)
	if req.Body == "" {
		fieldErrors(w, map[string]string{"body": "Write a comment."})
		return
	}
	if s.notFoundOr(w, s.store.AddTaskComment(r.Context(), t.ID, req.Body, currentUser(r).ID), "add comment") {
		return
	}
	s.getTask(w, r)
}

func (s *Server) deleteTaskComment(w http.ResponseWriter, r *http.Request) {
	t, ok := s.loadTask(w, r)
	if !ok {
		return
	}
	cid, err := strconv.ParseInt(r.PathValue("cid"), 10, 64)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	u := currentUser(r)
	if s.notFoundOr(w, s.store.DeleteTaskComment(r.Context(), t.ID, cid, u.ID, u.Can("tasks.all")), "delete comment") {
		return
	}
	s.getTask(w, r)
}

func taskDue(t store.Task) string {
	if t.DueOn == nil {
		return "no date"
	}
	d, err := time.Parse("2006-01-02", *t.DueOn)
	out := *t.DueOn
	if err == nil {
		out = d.Format("Mon 2 Jan")
	}
	if t.DueTime != nil {
		out += " at " + *t.DueTime
	}
	return out
}

func (s *Server) taskLink(id int64) string {
	return fmt.Sprintf("%s/admin/tasks?task=%d", strings.TrimRight(s.cfg.PublicURL, "/"), id)
}

// notifyAssignee emails a staff member when someone else gives them a task.
func (s *Server) notifyAssignee(ctx context.Context, t store.Task, by store.User) {
	if s.mailer == nil || !s.mailer.Configured() || t.AssigneeID == nil || *t.AssigneeID == by.ID {
		return
	}
	email, name, err := s.store.StaffEmail(ctx, *t.AssigneeID)
	if err != nil || !validEmail(email) {
		return
	}
	var b strings.Builder
	fmt.Fprintf(&b, "Hello %s,\n\n%s gave you a task:\n\n%s\n", firstName(cmpOr(name, "there")), cmpOr(by.Name, by.Email), t.Title)
	if t.PersonName != "" {
		fmt.Fprintf(&b, "About: %s\n", t.PersonName)
	}
	fmt.Fprintf(&b, "Due: %s\n", taskDue(t))
	if t.Priority == "high" {
		b.WriteString("Priority: high\n")
	}
	fmt.Fprintf(&b, "\nOpen it: %s\n", s.taskLink(t.ID))
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		if err := s.mailer.Send(ctx, notify.Message{To: []string{email}, Subject: "New task: " + t.Title, Body: b.String()}); err != nil {
			s.log.Error("task assignment email", "err", err)
		}
	}()
}

// taskDigest emails each staff member, once a morning, their overdue tasks and today's.
func (s *Server) taskDigest(ctx context.Context, now time.Time) {
	if s.mailer == nil || !s.mailer.Configured() {
		return
	}
	if h := now.In(nepal).Hour(); h < 8 || h >= 14 {
		return
	}
	today := now.In(nepal).Format("2006-01-02")
	var last string
	if _, err := s.store.GetJSONSetting(ctx, "task_digest_on", &last); err != nil || last == today {
		return
	}
	digests, err := s.store.TaskDigests(ctx)
	if err != nil {
		s.log.Error("task digests", "err", err)
		return
	}
	// Mark first so a slow or failing mail server never causes repeats.
	if err := s.store.SaveJSONSetting(ctx, "task_digest_on", today, 0); err != nil {
		s.log.Error("save task digest date", "err", err)
		return
	}
	for _, d := range digests {
		if !validEmail(d.Email) {
			continue
		}
		var b strings.Builder
		fmt.Fprintf(&b, "Good morning %s,\n\n", firstName(cmpOr(d.Name, "there")))
		for _, overdue := range []bool{true, false} {
			first := true
			for _, t := range d.Tasks {
				if t.Overdue != overdue {
					continue
				}
				if first {
					b.WriteString(map[bool]string{true: "Overdue:\n", false: "Today:\n"}[overdue])
					first = false
				}
				line := "- " + t.Title
				if t.PersonName != "" {
					line += " (" + t.PersonName + ")"
				}
				if overdue {
					line += ", was due " + taskDue(t)
				} else if t.DueTime != nil {
					line += ", at " + *t.DueTime
				}
				b.WriteString(line + "\n")
			}
			if !first {
				b.WriteString("\n")
			}
		}
		fmt.Fprintf(&b, "Your tasks: %s/admin/tasks\n", strings.TrimRight(s.cfg.PublicURL, "/"))
		subject := fmt.Sprintf("Your tasks today (%d)", len(d.Tasks))
		if err := s.mailer.Send(ctx, notify.Message{To: []string{d.Email}, Subject: subject, Body: b.String()}); err != nil {
			s.log.Error("send task digest", "err", err)
		}
	}
}
