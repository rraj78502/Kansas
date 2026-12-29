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
	"unicode/utf8"

	"github.com/rraj78502/Kansas/backend/internal/store"
)

// Automations: "when this happens, do that". See docs/plans/automations.md.

const (
	maxAutomationSteps = 5
	maxAssignStaff     = 10
	maxTaskDueDays     = 60
	automationBatch    = 25
	duplicateWindow    = 24 * time.Hour
)

// ---------- validation ----------

type automationRequest struct {
	Name       string                     `json:"name"`
	Trigger    string                     `json:"trigger"`
	Conditions store.AutomationConditions `json:"conditions"`
	Steps      []store.AutomationStep     `json:"steps"`
}

// validate cleans the request and returns field errors keyed like
// "conditions.stages" or "steps.1.title".
func (s *Server) validateAutomation(ctx context.Context, q *automationRequest) (map[string]string, error) {
	errs := map[string]string{}
	q.Name = strings.TrimSpace(q.Name)
	if l := utf8.RuneCountInString(q.Name); l < 2 || l > 80 {
		errs["name"] = "Give the automation a name (2–80 characters)."
	}
	c := &q.Conditions
	c.Countries = cleanList(c.Countries)
	if len(c.Countries) > 10 {
		errs["conditions.countries"] = "Choose at most 10 countries."
	}
	for _, x := range c.Countries {
		if utf8.RuneCountInString(x) > 60 {
			errs["conditions.countries"] = "A country name is too long."
		}
	}
	switch q.Trigger {
	case "new_enquiry":
		c.Stages = nil
		c.Sources = cleanList(c.Sources)
		for _, src := range c.Sources {
			if !slices.Contains(campaignSources, src) {
				errs["conditions.sources"] = "Choose sources from the list."
			}
		}
		if c.FormID > 0 {
			forms, err := s.store.ListForms(ctx)
			if err != nil {
				return nil, err
			}
			if !slices.ContainsFunc(forms, func(f store.LeadForm) bool { return f.ID == c.FormID }) {
				errs["conditions.formId"] = "That lead form doesn't exist."
			}
		} else {
			c.FormID = 0
		}
	case "stage":
		c.Sources, c.FormID = nil, 0
		c.Stages = cleanList(c.Stages)
		if len(c.Stages) == 0 {
			errs["conditions.stages"] = "Choose at least one stage."
		}
		for _, st := range c.Stages {
			if !slices.Contains(store.ApplicationStages, st) {
				errs["conditions.stages"] = "Choose stages from the list."
			}
		}
	default:
		errs["trigger"] = "Choose what starts the automation."
	}
	if len(q.Steps) == 0 {
		errs["steps"] = "Add at least one step."
	}
	if len(q.Steps) > maxAutomationSteps {
		errs["steps"] = "Use at most " + strconv.Itoa(maxAutomationSteps) + " steps."
		return errs, nil
	}
	users, err := s.store.ListUsers(ctx)
	if err != nil {
		return nil, err
	}
	staff := map[int64]bool{}
	for _, u := range users {
		staff[u.ID] = true
	}
	assigns := 0
	for i := range q.Steps {
		st := &q.Steps[i]
		key := "steps." + strconv.Itoa(i) + "."
		// Keep only the fields this step type uses.
		clean := store.AutomationStep{Type: st.Type}
		switch st.Type {
		case "assign":
			assigns++
			seen := map[int64]bool{}
			for _, id := range st.StaffIDs {
				if !seen[id] {
					seen[id] = true
					clean.StaffIDs = append(clean.StaffIDs, id)
				}
				if !staff[id] {
					errs[key+"staffIds"] = "Choose staff from the list."
				}
			}
			if len(clean.StaffIDs) == 0 || len(clean.StaffIDs) > maxAssignStaff {
				errs[key+"staffIds"] = "Choose 1 to " + strconv.Itoa(maxAssignStaff) + " staff."
			}
			if assigns > 1 {
				errs[key+"type"] = "Give it to staff only once."
			}
		case "task":
			clean.Title = strings.TrimSpace(st.Title)
			clean.Kind, clean.Priority = cmpOr(st.Kind, "todo"), cmpOr(st.Priority, "normal")
			clean.DueDays, clean.AssigneeID = st.DueDays, st.AssigneeID
			if l := utf8.RuneCountInString(clean.Title); l == 0 || l > 200 {
				errs[key+"title"] = "Give the task a title (up to 200 characters)."
			} else if bad := unknownPlaceholder(clean.Title); bad != "" {
				errs[key+"title"] = bad + " isn't a placeholder we can fill in."
			}
			if !slices.Contains(store.TaskKinds, clean.Kind) {
				errs[key+"kind"] = "Choose a type."
			}
			if !slices.Contains(store.TaskPriorities, clean.Priority) {
				errs[key+"priority"] = "Choose a priority."
			}
			if clean.DueDays < 0 || clean.DueDays > maxTaskDueDays {
				errs[key+"dueDays"] = "Due in 0 to " + strconv.Itoa(maxTaskDueDays) + " days."
			}
			if clean.AssigneeID != 0 && !staff[clean.AssigneeID] {
				errs[key+"assigneeId"] = "Choose staff from the list."
			}
		case "message":
			clean.TemplateID = st.TemplateID
			t, err := s.store.GetTemplate(ctx, st.TemplateID)
			switch {
			case errors.Is(err, store.ErrNotFound) || st.TemplateID <= 0:
				errs[key+"templateId"] = "Choose a template."
			case err != nil:
				return nil, err
			case t.Archived:
				errs[key+"templateId"] = "That template is archived. Restore it or choose another."
			}
		default:
			errs[key+"type"] = "Choose what this step does."
		}
		*st = clean
	}
	return errs, nil
}

func cleanList(list []string) []string {
	out := []string{}
	for _, x := range list {
		x = strings.TrimSpace(x)
		if x != "" && !slices.Contains(out, x) {
			out = append(out, x)
		}
	}
	return out
}

// ---------- handlers ----------

func (s *Server) listAutomations(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	list, err := s.store.ListAutomations(ctx)
	if err != nil {
		s.serverError(w, "list automations", err)
		return
	}
	out, err := s.automationOptions(ctx)
	if err != nil {
		s.serverError(w, "automation options", err)
		return
	}
	out["automations"] = list
	writeJSON(w, http.StatusOK, out)
}

// automationOptions are the choices the editor offers.
func (s *Server) automationOptions(ctx context.Context) (map[string]any, error) {
	users, err := s.store.ListUsers(ctx)
	if err != nil {
		return nil, err
	}
	type option struct {
		ID   int64  `json:"id"`
		Name string `json:"name"`
		Note string `json:"note,omitempty"`
	}
	staff := []option{}
	for _, u := range users {
		staff = append(staff, option{u.ID, cmpOr(u.Name, u.Email), u.RoleName})
	}
	forms, err := s.store.ListForms(ctx)
	if err != nil {
		return nil, err
	}
	formOpts := []option{}
	for _, f := range forms {
		formOpts = append(formOpts, option{ID: f.ID, Name: f.Name})
	}
	templates, err := s.store.ListTemplates(ctx, false)
	if err != nil {
		return nil, err
	}
	tmplOpts := []option{}
	for _, t := range templates {
		tmplOpts = append(tmplOpts, option{t.ID, t.Name, t.Channel})
	}
	return map[string]any{
		"staff": staff, "forms": formOpts, "templates": tmplOpts,
		"sources": campaignSources, "stages": store.ApplicationStages, "taskKinds": store.TaskKinds,
		"email": s.emailReady(), "sms": s.smsReady(),
	}, nil
}

func (s *Server) getAutomation(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	ctx := r.Context()
	a, err := s.store.GetAutomation(ctx, id)
	if s.notFoundOr(w, err, "get automation") {
		return
	}
	runs, err := s.store.AutomationRuns(ctx, id, 100)
	if err != nil {
		s.serverError(w, "automation runs", err)
		return
	}
	out, err := s.automationOptions(ctx)
	if err != nil {
		s.serverError(w, "automation options", err)
		return
	}
	out["automation"], out["runs"] = a, runs
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) saveAutomation(w http.ResponseWriter, r *http.Request) {
	var q automationRequest
	if !decodeJSON(w, r, &q) {
		return
	}
	ctx := r.Context()
	a := store.Automation{}
	if r.PathValue("id") != "" {
		id, ok := pathID(w, r)
		if !ok {
			return
		}
		a.ID = id
	}
	errs, err := s.validateAutomation(ctx, &q)
	if err != nil {
		s.serverError(w, "validate automation", err)
		return
	}
	if len(errs) > 0 {
		fieldErrors(w, errs)
		return
	}
	a.Name, a.Trigger, a.Conditions, a.Steps = q.Name, q.Trigger, q.Conditions, q.Steps
	out, err := s.store.SaveAutomation(ctx, a, currentUser(r).ID)
	if s.notFoundOr(w, err, "save automation") {
		return
	}
	status := http.StatusOK
	if a.ID == 0 {
		status = http.StatusCreated
	}
	writeJSON(w, status, out)
}

func (s *Server) setAutomationEnabled(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	var q struct {
		On bool `json:"on"`
	}
	if !decodeJSON(w, r, &q) {
		return
	}
	ctx := r.Context()
	if q.On {
		// The templates may have been archived since the rule was saved.
		a, err := s.store.GetAutomation(ctx, id)
		if s.notFoundOr(w, err, "get automation") {
			return
		}
		req := automationRequest{Name: a.Name, Trigger: a.Trigger, Conditions: a.Conditions, Steps: a.Steps}
		errs, err := s.validateAutomation(ctx, &req)
		if err != nil {
			s.serverError(w, "validate automation", err)
			return
		}
		if len(errs) > 0 {
			writeJSON(w, http.StatusConflict, map[string]any{"error": "Fix this automation before switching it on.", "fields": errs})
			return
		}
	}
	a, err := s.store.SetAutomationEnabled(ctx, id, q.On, currentUser(r).ID)
	if s.notFoundOr(w, err, "switch automation") {
		return
	}
	s.log.Info("automation switched", "id", id, "on", q.On, "by", currentUser(r).ID)
	writeJSON(w, http.StatusOK, a)
}

func (s *Server) deleteAutomation(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	if s.notFoundOr(w, s.store.DeleteAutomation(r.Context(), id), "delete automation") {
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"deleted": true})
}

// previewAutomation counts what the conditions matched in the last 30 days.
func (s *Server) previewAutomation(w http.ResponseWriter, r *http.Request) {
	var q automationRequest
	if !decodeJSON(w, r, &q) {
		return
	}
	if q.Trigger != "new_enquiry" && q.Trigger != "stage" {
		fieldErrors(w, map[string]string{"trigger": "Choose what starts the automation."})
		return
	}
	if q.Trigger == "stage" && len(cleanList(q.Conditions.Stages)) == 0 {
		writeJSON(w, http.StatusOK, map[string]int{"count": 0})
		return
	}
	q.Conditions.Countries, q.Conditions.Sources, q.Conditions.Stages =
		cleanList(q.Conditions.Countries), cleanList(q.Conditions.Sources), cleanList(q.Conditions.Stages)
	n, err := s.store.AutomationWouldRun(r.Context(), q.Trigger, q.Conditions)
	if err != nil {
		s.serverError(w, "preview automation", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]int{"count": n})
}

// ---------- the background job ----------

// RunAutomationJobs handles new matches every 20 seconds until ctx ends.
func (s *Server) RunAutomationJobs(ctx context.Context) {
	t := time.NewTicker(20 * time.Second)
	defer t.Stop()
	for {
		s.automationTick(ctx)
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}

// automationTick runs every enabled rule on what it hasn't handled yet.
func (s *Server) automationTick(ctx context.Context) {
	list, err := s.store.ListAutomations(ctx)
	if err != nil {
		if ctx.Err() == nil {
			s.log.Error("list automations", "err", err)
		}
		return
	}
	for _, a := range list {
		if !a.Enabled {
			continue
		}
		matches, err := s.store.PendingAutomationMatches(ctx, a, automationBatch)
		if err != nil {
			s.log.Error("automation matches", "id", a.ID, "err", err)
			continue
		}
		for _, m := range matches {
			runID, ok, err := s.store.StartAutomationRun(ctx, a.ID, m)
			if err != nil {
				s.log.Error("start automation run", "id", a.ID, "err", err)
				continue
			}
			if !ok {
				continue // handled meanwhile
			}
			steps := s.runAutomation(ctx, a, m)
			status := runStatus(steps)
			if err := s.store.FinishAutomationRun(context.WithoutCancel(ctx), runID, status, steps); err != nil {
				s.log.Error("finish automation run", "run", runID, "err", err)
			}
			s.log.Info("automation ran", "id", a.ID, "run", runID, "status", status)
		}
	}
}

func runStatus(steps []store.RunStep) string {
	failed, done := 0, 0
	for _, st := range steps {
		switch st.Outcome {
		case "failed":
			failed++
		default:
			done++
		}
	}
	switch {
	case failed == 0:
		return "done"
	case done == 0:
		return "failed"
	}
	return "partly"
}

// automationRecord is what a run works on.
type automationRecord struct {
	enquiry store.Enquiry      // the enquiry, or the person's latest for an application
	app     *store.Application // set for the stage trigger
	owner   *int64
}

func (s *Server) loadAutomationRecord(ctx context.Context, m store.AutomationMatch) (automationRecord, error) {
	var rec automationRecord
	if m.ApplicationID > 0 {
		app, err := s.store.GetApplication(ctx, m.ApplicationID)
		if err != nil {
			return rec, err
		}
		rec.app, rec.owner = &app, app.OwnerID
		if list, err := s.store.PersonEnquiries(ctx, app.PersonKey); err == nil && len(list) > 0 {
			rec.enquiry = list[0]
		} else if app.EnquiryID != nil {
			if e, err := s.store.GetEnquiry(ctx, *app.EnquiryID); err == nil {
				rec.enquiry = e
			}
		}
		// Placeholders describe the application, not what they first asked.
		rec.enquiry.Country = cmpOr(app.Country, rec.enquiry.Country)
		rec.enquiry.Course = cmpOr(app.Course, rec.enquiry.Course)
		return rec, nil
	}
	e, err := s.store.GetEnquiry(ctx, m.EnquiryID)
	if err != nil {
		return rec, err
	}
	rec.enquiry = e
	rec.owner, err = s.store.EnquiryOwner(ctx, e.ID)
	return rec, err
}

// runAutomation does a rule's steps for one record and says what each did.
// A failed step doesn't stop the next.
func (s *Server) runAutomation(ctx context.Context, a store.Automation, m store.AutomationMatch) []store.RunStep {
	rec, err := s.loadAutomationRecord(ctx, m)
	if err != nil {
		note := "Couldn't load the record."
		if errors.Is(err, store.ErrNotFound) {
			note = "The record was deleted before the automation ran."
		} else {
			s.log.Error("automation record", "id", a.ID, "err", err)
		}
		return []store.RunStep{{Type: "load", Outcome: "failed", Note: note}}
	}
	out := make([]store.RunStep, 0, len(a.Steps))
	for _, st := range a.Steps {
		var r store.RunStep
		switch st.Type {
		case "assign":
			r = s.stepAssign(ctx, a, st, &rec)
		case "task":
			r = s.stepTask(ctx, st, &rec)
		case "message":
			r = s.stepMessage(ctx, a, st, &rec)
		default:
			r = store.RunStep{Outcome: "failed", Note: "Unknown step."}
		}
		r.Type = st.Type
		out = append(out, r)
	}
	return out
}

func (s *Server) staffName(ctx context.Context, id int64) string {
	if _, name, err := s.store.StaffEmail(ctx, id); err == nil && name != "" {
		return name
	}
	return "staff #" + strconv.FormatInt(id, 10)
}

func (s *Server) stepAssign(ctx context.Context, a store.Automation, st store.AutomationStep, rec *automationRecord) store.RunStep {
	if rec.owner != nil {
		return store.RunStep{Outcome: "skipped", Note: "Already looked after by " + s.staffName(ctx, *rec.owner) + "."}
	}
	if len(st.StaffIDs) == 0 {
		return store.RunStep{Outcome: "failed", Note: "No staff chosen."}
	}
	pick := st.StaffIDs[0]
	if len(st.StaffIDs) > 1 {
		n, err := s.store.NextAutomationTurn(ctx, a.ID)
		if err != nil {
			s.log.Error("automation turn", "id", a.ID, "err", err)
			return store.RunStep{Outcome: "failed", Note: "Couldn't work out whose turn it is."}
		}
		pick = st.StaffIDs[n%len(st.StaffIDs)]
	}
	var err error
	given := false
	if rec.app != nil {
		given, err = s.store.AssignApplication(ctx, rec.app.ID, pick)
	} else {
		var n int
		n, err = s.store.AssignEnquiry(ctx, rec.enquiry.ID, pick)
		given = n > 0
	}
	var fe *store.FieldError
	switch {
	case errors.As(err, &fe):
		return store.RunStep{Outcome: "failed", Note: fe.Msg}
	case err != nil:
		s.log.Error("automation assign", "id", a.ID, "err", err)
		return store.RunStep{Outcome: "failed", Note: "Couldn't save the owner."}
	case !given && rec.app != nil:
		return store.RunStep{Outcome: "skipped", Note: "Someone took it on meanwhile."}
	case !given:
		return store.RunStep{Outcome: "skipped", Note: "There's no open interest to give (the enquiry didn't say what they want)."}
	}
	rec.owner = &pick
	return store.RunStep{Outcome: "done", Note: "Given to " + s.staffName(ctx, pick) + "."}
}

func (s *Server) stepTask(ctx context.Context, st store.AutomationStep, rec *automationRecord) store.RunStep {
	assignee := rec.owner
	if st.AssigneeID > 0 {
		assignee = &st.AssigneeID
	}
	vals := s.automationValues(ctx, rec)
	dueDay := nepalDate(time.Now()).AddDate(0, 0, st.DueDays)
	due := dueDay.Format("2006-01-02")
	t := store.Task{Title: trimTo(renderMessage(st.Title, vals), 200), Kind: st.Kind, Priority: st.Priority,
		AssigneeID: assignee, DueOn: &due, Details: "Added by an automation."}
	link := store.TaskLink{EnquiryID: rec.enquiry.ID}
	if rec.app != nil {
		link = store.TaskLink{ApplicationID: rec.app.ID}
	}
	if err := s.store.CreateTask(ctx, &t, link, 0); err != nil {
		var fe *store.FieldError
		if errors.As(err, &fe) {
			return store.RunStep{Outcome: "failed", Note: fe.Msg}
		}
		s.log.Error("automation task", "err", err)
		return store.RunStep{Outcome: "failed", Note: "Couldn't save the task."}
	}
	who := "nobody yet (no owner)"
	if assignee != nil {
		who = s.staffName(ctx, *assignee)
	}
	return store.RunStep{Outcome: "done", Note: fmt.Sprintf("“%s” for %s, due %s.", t.Title, who, dueDay.Format("2 Jan 2006"))}
}

// automationSender is who a message comes from: the owner, else the office.
func (s *Server) automationSender(ctx context.Context, rec *automationRecord) store.User {
	if rec.owner != nil {
		if u, err := s.store.GetUser(ctx, *rec.owner); err == nil {
			return u
		}
	}
	return store.User{Name: s.officeValues(ctx)["office"]}
}

func (s *Server) automationValues(ctx context.Context, rec *automationRecord) map[string]string {
	return s.messageValues(ctx, rec.enquiry, s.automationSender(ctx, rec))
}

func (s *Server) stepMessage(ctx context.Context, a store.Automation, st store.AutomationStep, rec *automationRecord) store.RunStep {
	if rec.enquiry.ID == 0 {
		return store.RunStep{Outcome: "failed", Note: "No contact details for this person."}
	}
	t, err := s.store.GetTemplate(ctx, st.TemplateID)
	if err != nil {
		return store.RunStep{Outcome: "failed", Note: "The template no longer exists."}
	}
	if t.Archived {
		return store.RunStep{Outcome: "failed", Note: "The template “" + t.Name + "” is archived."}
	}
	sender := s.automationSender(ctx, rec)
	req := messageRequest{EnquiryID: rec.enquiry.ID, Channel: t.Channel, TemplateID: t.ID, Subject: t.Subject, Body: t.Body}
	c, errs := s.compose(ctx, rec.enquiry, sender, &req)
	for _, k := range []string{"to", "channel", "subject", "body"} {
		if errs[k] != "" {
			return store.RunStep{Outcome: "failed", Note: errs[k]}
		}
	}
	if dup, err := s.store.TemplateSentSince(ctx, t.ID, c.To, time.Now().Add(-duplicateWindow)); err != nil {
		s.log.Error("automation duplicate check", "err", err)
	} else if dup {
		return store.RunStep{Outcome: "skipped", Note: "“" + t.Name + "” already went to " + c.To + " in the last 24 hours."}
	}
	status := "queued"
	if c.Ready {
		status = "sending"
	}
	msg, err := s.store.CreateMessage(ctx, store.Message{
		EnquiryID: &rec.enquiry.ID, Channel: t.Channel, To: c.To, Subject: c.Subject, Body: c.Body,
		TemplateID: &t.ID, Status: status, Segments: c.Segments, AutomationID: &a.ID,
	})
	if err != nil {
		s.log.Error("automation message", "err", err)
		return store.RunStep{Outcome: "failed", Note: "Couldn't save the message."}
	}
	if !c.Ready {
		channel := "Email"
		if t.Channel == "sms" {
			channel = "SMS"
		}
		return store.RunStep{Outcome: "done", Note: "“" + t.Name + "” is waiting: " + channel + " isn't set up yet."}
	}
	msg.ReplyTo = sender.Email
	msg = s.sendMessage(ctx, msg)
	if msg.Status != "sent" {
		return store.RunStep{Outcome: "failed", Note: "“" + t.Name + "” to " + c.To + " didn't send: " + cmpOr(msg.Error, msg.Status) + "."}
	}
	return store.RunStep{Outcome: "done", Note: "“" + t.Name + "” sent to " + c.To + "."}
}
