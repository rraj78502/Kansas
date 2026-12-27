package api

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/rraj78502/Kansas/backend/internal/notify"
	"github.com/rraj78502/Kansas/backend/internal/store"
)

const (
	maxReportDays    = 366
	weeklyAfterDays  = 62 // longer ranges chart enquiries per week
	reportDayLayout  = "2006-01-02"
	weeklySettingKey = "weekly_summary_on"
)

var reportSourceLabels = map[string]string{
	"contact": "Contact form", "visa": "Visa enquiry", "visa-check": "Free visa check",
	"popup": "Popup (email + phone)", "form": "Lead form", "walk-in": "Walk-in (office)",
}

func nepalDate(t time.Time) time.Time {
	y, m, d := t.In(nepal).Date()
	return time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
}

func dayString(t time.Time) string { return t.Format(reportDayLayout) }

// reportRange reads from and to (Nepal days, inclusive); the default is the last 30 days.
func reportRange(r *http.Request, now time.Time) (from, to time.Time, msg string) {
	today := nepalDate(now)
	q := r.URL.Query()
	if q.Get("from") == "" && q.Get("to") == "" {
		return today.AddDate(0, 0, -29), today, ""
	}
	from, err1 := time.Parse(reportDayLayout, q.Get("from"))
	to, err2 := time.Parse(reportDayLayout, q.Get("to"))
	switch {
	case err1 != nil || err2 != nil:
		return from, to, "Choose a start and an end date."
	case to.Before(from):
		return from, to, "The end date is before the start date."
	case to.Sub(from).Hours()/24+1 > maxReportDays:
		return from, to, "Choose at most a year."
	case from.After(today):
		return from, to, "The start date is in the future."
	}
	return from, to, ""
}

// previousRange is the same number of days just before from..to.
func previousRange(from, to time.Time) (time.Time, time.Time) {
	days := int(to.Sub(from).Hours()/24) + 1
	return from.AddDate(0, 0, -days), from.AddDate(0, 0, -1)
}

func storeRange(from, to time.Time) store.ReportRange {
	return store.ReportRange{From: dayString(from), To: dayString(to)}
}

func (s *Server) report(w http.ResponseWriter, r *http.Request) {
	from, to, msg := reportRange(r, time.Now())
	if msg != "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": msg})
		return
	}
	money := currentUser(r).Can("invoices.manage")
	weekly := to.Sub(from).Hours()/24+1 > weeklyAfterDays
	rep, err := s.store.Report(r.Context(), storeRange(from, to), weekly, money)
	if err != nil {
		s.serverError(w, "report", err)
		return
	}
	pFrom, pTo := previousRange(from, to)
	prev, err := s.store.ReportHeadline(r.Context(), storeRange(pFrom, pTo), money)
	if err != nil {
		s.serverError(w, "report previous", err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, map[string]any{
		"range": storeRange(from, to), "previous": storeRange(pFrom, pTo),
		"report": rep, "previousHeadline": prev, "weekly": weekly, "money": money,
	})
}

// lastWeek is the most recent complete Sunday-to-Saturday week before now.
func lastWeek(now time.Time) (time.Time, time.Time) {
	today := nepalDate(now)
	to := today.AddDate(0, 0, -(int(today.Weekday()) + 1))
	return to.AddDate(0, 0, -6), to
}

func change(now, before int) string {
	switch {
	case now > before:
		return fmt.Sprintf("up %d from %d", now-before, before)
	case now < before:
		return fmt.Sprintf("down %d from %d", before-now, before)
	}
	return "same as the week before"
}

func amounts(list []store.CurrencyAmount) string {
	if len(list) == 0 {
		return "none"
	}
	parts := make([]string, len(list))
	for i, a := range list {
		parts[i] = money2(a.Currency, a.Amount)
	}
	return strings.Join(parts, "; ")
}

func plural(n int, one, many string) string {
	if n == 1 {
		return "1 " + one
	}
	return fmt.Sprintf("%d %s", n, many)
}

// weeklySummary writes the Sunday email for one reader. Counts only, no student names.
func (s *Server) weeklySummary(ctx context.Context, u store.User, now time.Time) (subject, body string, err error) {
	from, to := lastWeek(now)
	pFrom, pTo := previousRange(from, to)
	money := u.Can("invoices.manage")
	rep, err := s.store.Report(ctx, storeRange(from, to), false, money)
	if err != nil {
		return "", "", err
	}
	prev, err := s.store.ReportHeadline(ctx, storeRange(pFrom, pTo), money)
	if err != nil {
		return "", "", err
	}
	att, err := s.store.ReportAttention(ctx)
	if err != nil {
		return "", "", err
	}
	office := s.officeValues(ctx)["office_short"]
	h := rep.Headline
	var b strings.Builder
	fmt.Fprintf(&b, "Hello %s,\n\n", firstName(cmpOr(u.Name, "there")))
	fmt.Fprintf(&b, "Here is how %s did last week, %s to %s, compared with the week before.\n\n",
		office, from.Format("Mon 2 Jan"), to.Format("Mon 2 Jan 2006"))
	fmt.Fprintf(&b, "Leads (people who enquired): %d (%s)\n", h.Leads, change(h.Leads, prev.Leads))
	fmt.Fprintf(&b, "Applications started: %d (%s)\n", h.Applications, change(h.Applications, prev.Applications))
	fmt.Fprintf(&b, "Visas granted: %d (%s)\n", h.VisasGranted, change(h.VisasGranted, prev.VisasGranted))
	fmt.Fprintf(&b, "Visas refused: %d (%s)\n", h.VisasRefused, change(h.VisasRefused, prev.VisasRefused))
	fmt.Fprintf(&b, "Students departed: %d (%s)\n", h.Departed, change(h.Departed, prev.Departed))
	if money {
		fmt.Fprintf(&b, "Money received: %s (the week before: %s)\n", amounts(h.Received), amounts(prev.Received))
	}
	if len(rep.BySource) > 0 {
		b.WriteString("\nWhere enquiries came from:\n")
		for i, c := range rep.BySource {
			if i == 5 {
				break
			}
			fmt.Fprintf(&b, "- %s: %d\n", cmpOr(reportSourceLabels[c.Label], c.Label), c.Count)
		}
	}
	if len(rep.VisaDecisions) > 0 {
		b.WriteString("\nVisa decisions:\n")
		for _, v := range rep.VisaDecisions {
			fmt.Fprintf(&b, "- %s: %d granted, %d refused\n", v.Country, v.Granted, v.Refused)
		}
	}
	b.WriteString("\nNeeds attention today:\n")
	items := 0
	if att.StaleNew > 0 {
		fmt.Fprintf(&b, "- %s still marked new after 2 days\n", plural(att.StaleNew, "enquiry", "enquiries"))
		items++
	}
	if att.OverdueTasks > 0 {
		fmt.Fprintf(&b, "- %s across the team\n", plural(att.OverdueTasks, "overdue task", "overdue tasks"))
		items++
	}
	if money && att.OverdueInvoices > 0 {
		fmt.Fprintf(&b, "- %s\n", plural(att.OverdueInvoices, "overdue invoice", "overdue invoices"))
		items++
	}
	if items == 0 {
		b.WriteString("- Nothing is overdue.\n")
	}
	base := strings.TrimRight(s.cfg.PublicURL, "/")
	fmt.Fprintf(&b, "\nFull reports: %s/admin/reports?from=%s&to=%s\n", base, dayString(from), dayString(to))
	fmt.Fprintf(&b, "To stop these emails, turn off the weekly summary on My account: %s/admin/account\n", base)
	subject = fmt.Sprintf("Weekly summary: %s, %s to %s", plural(h.Leads, "lead", "leads"), from.Format("2 Jan"), to.Format("2 Jan"))
	return subject, b.String(), nil
}

func (s *Server) previewWeekly(w http.ResponseWriter, r *http.Request) {
	u := currentUser(r)
	subject, body, err := s.weeklySummary(r.Context(), u, time.Now())
	if err != nil {
		s.serverError(w, "weekly preview", err)
		return
	}
	from, to := lastWeek(time.Now())
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, map[string]any{
		"subject": subject, "body": body, "range": storeRange(from, to),
		"emailReady": s.mailer != nil && s.mailer.Configured(), "on": u.WeeklySummary,
	})
}

func (s *Server) sendWeeklyToMe(w http.ResponseWriter, r *http.Request) {
	if s.mailer == nil || !s.mailer.Configured() {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "Email isn't set up on the server yet, so the summary can't be sent."})
		return
	}
	u := currentUser(r)
	if !validEmail(u.Email) {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "Your account has no usable email address."})
		return
	}
	subject, body, err := s.weeklySummary(r.Context(), u, time.Now())
	if err != nil {
		s.serverError(w, "weekly summary", err)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()
	if err := s.mailer.Send(ctx, notify.Message{To: []string{u.Email}, Subject: subject, Body: body}); err != nil {
		s.log.Error("send weekly summary to self", "err", err)
		writeJSON(w, http.StatusBadGateway, map[string]string{"error": "The email server didn't accept the message. Try again later."})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"sentTo": u.Email})
}

func (s *Server) setWeeklySummary(w http.ResponseWriter, r *http.Request) {
	var req struct {
		On bool `json:"on"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	if err := s.store.SetWeeklySummary(r.Context(), currentUser(r).ID, req.On); err != nil {
		s.serverError(w, "set weekly summary", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"on": req.On})
}

// sendWeeklySummaries runs from the 6-hour job: on Sunday morning, Nepal time, once.
func (s *Server) sendWeeklySummaries(ctx context.Context, now time.Time) {
	if s.mailer == nil || !s.mailer.Configured() {
		return
	}
	local := now.In(nepal)
	if local.Weekday() != time.Sunday || local.Hour() < 8 || local.Hour() >= 14 {
		return
	}
	today := local.Format(reportDayLayout)
	var last string
	if _, err := s.store.GetJSONSetting(ctx, weeklySettingKey, &last); err != nil || last == today {
		return
	}
	users, err := s.store.ListUsers(ctx)
	if err != nil {
		s.log.Error("weekly summary users", "err", err)
		return
	}
	// Mark first so a slow or failing mail server never causes repeats.
	if err := s.store.SaveJSONSetting(ctx, weeklySettingKey, today, 0); err != nil {
		s.log.Error("save weekly summary date", "err", err)
		return
	}
	for _, u := range users {
		if !u.WeeklySummary || !u.Can("reports.view") || !validEmail(u.Email) {
			continue
		}
		subject, body, err := s.weeklySummary(ctx, u, now)
		if err != nil {
			s.log.Error("weekly summary", "err", err)
			return
		}
		if err := s.mailer.Send(ctx, notify.Message{To: []string{u.Email}, Subject: subject, Body: body}); err != nil {
			s.log.Error("send weekly summary", "err", err)
		}
	}
}
