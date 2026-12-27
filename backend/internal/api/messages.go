package api

import (
	"context"
	"errors"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/rraj78502/Kansas/backend/internal/notify"
	"github.com/rraj78502/Kansas/backend/internal/store"
)

// Email and SMS to a student from their record, with templates.

var placeholderRe = regexp.MustCompile(`\{\{\s*([A-Za-z_]+)\s*\}\}`)

// Placeholders a template may use, in the order the editor lists them.
var messagePlaceholders = []struct{ Key, Label string }{
	{"first_name", "Student's first name"},
	{"full_name", "Student's full name"},
	{"country", "Country they asked about"},
	{"course", "Course they asked about"},
	{"staff_name", "Your name"},
	{"staff_email", "Your email"},
	{"office", "Company name"},
	{"office_short", "Short company name"},
	{"office_phone", "Office phone"},
	{"office_email", "Office email"},
	{"office_address", "Office address"},
}

const (
	maxSMSSegments = 6
	sendsPerHour   = 100
)

// unknownPlaceholder returns the first {{name}} in text that isn't supported.
func unknownPlaceholder(text string) string {
	for _, m := range placeholderRe.FindAllStringSubmatch(text, -1) {
		ok := false
		for _, p := range messagePlaceholders {
			if p.Key == strings.ToLower(m[1]) {
				ok = true
			}
		}
		if !ok {
			return m[0]
		}
	}
	return ""
}

func renderMessage(text string, vals map[string]string) string {
	return placeholderRe.ReplaceAllStringFunc(text, func(m string) string {
		return vals[strings.ToLower(placeholderRe.FindStringSubmatch(m)[1])]
	})
}

func (s *Server) messageValues(ctx context.Context, e store.Enquiry, u store.User) map[string]string {
	v := s.officeValues(ctx)
	v["first_name"], v["full_name"], v["country"], v["course"] = firstName(e.Name), e.Name, e.Country, e.Course
	v["staff_name"], v["staff_email"] = u.Name, u.Email
	return v
}

// officeValues are the company placeholders, from the website settings.
func (s *Server) officeValues(ctx context.Context) map[string]string {
	v := map[string]string{"office": "Kansas", "office_short": "Kansas"}
	if settings, _, err := s.store.GetSettings(ctx); err == nil {
		c := settings.Company
		v["office"], v["office_phone"], v["office_email"], v["office_address"] = cmpOr(c.Name, "Kansas"), c.Phone, c.Email, c.Address
		v["office_short"] = cmpOr(c.ShortName, v["office"])
	}
	return v
}

// GSM 03.38: the basic set costs one character, the extension set two.
// Anything else (Devanagari, emoji, curly quotes) makes the whole SMS Unicode.
const gsmBasic = "@£$¥èéùìòÇ\nØø\rÅåΔ_ΦΓΛΩΠΨΣΘΞÆæßÉ !\"#¤%&'()*+,-./0123456789:;<=>?¡ABCDEFGHIJKLMNOPQRSTUVWXYZÄÖÑÜ§¿abcdefghijklmnopqrstuvwxyzäöñüà"
const gsmExt = "^{}\\[~]|€\f"

// smsSegments returns how many SMS parts text needs, and whether it is Unicode.
func smsSegments(text string) (segments int, unicode bool, units int) {
	for _, r := range text {
		switch {
		case strings.ContainsRune(gsmBasic, r):
			units++
		case strings.ContainsRune(gsmExt, r):
			units += 2
		default:
			unicode = true
		}
	}
	if unicode {
		units = utf8.RuneCountInString(text)
		if units <= 70 {
			return 1, true, units
		}
		return (units + 66) / 67, true, units
	}
	if units <= 160 {
		return 1, false, units
	}
	return (units + 152) / 153, false, units
}

// nepalMobile turns "+977 984-1000000" into "9841000000"; "" if it isn't a Nepali mobile.
func nepalMobile(phone string) string {
	if m := nepalMobileRe.FindStringSubmatch(phoneJunkRe.ReplaceAllString(strings.TrimSpace(phone), "")); m != nil {
		return m[1]
	}
	return ""
}

func (s *Server) emailReady() bool { return s.mailer != nil && s.mailer.Configured() }
func (s *Server) smsReady() bool   { return s.cfg.SMS != nil && s.cfg.SMS.Configured() }
func (s *Server) channelReady(ch string) bool {
	if ch == "sms" {
		return s.smsReady()
	}
	return s.emailReady()
}

// ---------- templates ----------

type templateRequest struct {
	Name     string `json:"name"`
	Channel  string `json:"channel"`
	Subject  string `json:"subject"`
	Body     string `json:"body"`
	Archived bool   `json:"archived"`
}

func (t *templateRequest) validate() map[string]string {
	errs := map[string]string{}
	t.Name, t.Subject, t.Body = strings.TrimSpace(t.Name), strings.TrimSpace(t.Subject), strings.TrimSpace(t.Body)
	if l := utf8.RuneCountInString(t.Name); l < 2 || l > 80 {
		errs["name"] = "Give the template a name (2–80 characters)."
	}
	if t.Channel != "email" && t.Channel != "sms" {
		errs["channel"] = "Choose email or SMS."
	}
	if t.Channel == "email" && (t.Subject == "" || utf8.RuneCountInString(t.Subject) > 200) {
		errs["subject"] = "An email needs a subject (up to 200 characters)."
	}
	if t.Channel == "sms" {
		t.Subject = ""
		if n, _, _ := smsSegments(t.Body); n > maxSMSSegments {
			errs["body"] = "Too long for an SMS: keep it to " + strconv.Itoa(maxSMSSegments) + " parts."
		}
	}
	if t.Body == "" || utf8.RuneCountInString(t.Body) > 10000 {
		errs["body"] = "Write the message (up to 10,000 characters)."
	}
	if bad := unknownPlaceholder(t.Subject); bad != "" {
		errs["subject"] = bad + " isn't a placeholder we can fill in."
	}
	if bad := unknownPlaceholder(t.Body); bad != "" {
		errs["body"] = bad + " isn't a placeholder we can fill in."
	}
	return errs
}

func (s *Server) listTemplates(w http.ResponseWriter, r *http.Request) {
	list, err := s.store.ListTemplates(r.Context(), r.URL.Query().Get("archived") == "1")
	if err != nil {
		s.serverError(w, "list templates", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"templates": list, "placeholders": messagePlaceholders, "email": s.emailReady(), "sms": s.smsReady()})
}

func (s *Server) saveTemplate(w http.ResponseWriter, r *http.Request) {
	var req templateRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	if errs := req.validate(); len(errs) > 0 {
		fieldErrors(w, errs)
		return
	}
	t := store.MessageTemplate{Name: req.Name, Channel: req.Channel, Subject: req.Subject, Body: req.Body, Archived: req.Archived}
	if r.PathValue("id") != "" {
		id, ok := pathID(w, r)
		if !ok {
			return
		}
		t.ID = id
	}
	out, err := s.store.SaveTemplate(r.Context(), t, currentUser(r).ID)
	var fe *store.FieldError
	if errors.As(err, &fe) {
		fieldErrors(w, map[string]string{fe.Field: fe.Msg})
		return
	}
	if s.notFoundOr(w, err, "save template") {
		return
	}
	status := http.StatusOK
	if t.ID == 0 {
		status = http.StatusCreated
	}
	writeJSON(w, status, out)
}

// ---------- composing and sending ----------

type messageRequest struct {
	EnquiryID  int64  `json:"enquiryId"`
	Channel    string `json:"channel"`
	TemplateID int64  `json:"templateId"`
	Subject    string `json:"subject"`
	Body       string `json:"body"`
}

type composed struct {
	To       string `json:"to"`
	Subject  string `json:"subject"`
	Body     string `json:"body"`
	Segments int    `json:"segments"`
	Unicode  bool   `json:"unicode"`
	Units    int    `json:"units"`
	Ready    bool   `json:"ready"` // the channel is set up, so it sends now
}

// compose checks a message and fills in its placeholders for one enquiry.
func (s *Server) compose(ctx context.Context, e store.Enquiry, u store.User, req *messageRequest) (composed, map[string]string) {
	errs := map[string]string{}
	var c composed
	req.Subject, req.Body = strings.TrimSpace(req.Subject), strings.TrimSpace(req.Body)
	switch req.Channel {
	case "email":
		c.To = strings.TrimSpace(e.Email)
		if c.To == "" || !validEmail(c.To) {
			errs["to"] = "This student has no valid email address. Add one to the enquiry first."
		}
		if req.Subject == "" || utf8.RuneCountInString(req.Subject) > 200 {
			errs["subject"] = "Write a subject (up to 200 characters)."
		}
	case "sms":
		req.Subject = ""
		if c.To = nepalMobile(e.Phone); c.To == "" {
			errs["to"] = "SMS can only go to a Nepali mobile number (starting 96, 97 or 98)."
		}
	default:
		errs["channel"] = "Choose email or SMS."
		return c, errs
	}
	if req.Body == "" || utf8.RuneCountInString(req.Body) > 10000 {
		errs["body"] = "Write the message."
	}
	if bad := unknownPlaceholder(req.Subject); bad != "" {
		errs["subject"] = bad + " isn't a placeholder we can fill in."
	}
	if bad := unknownPlaceholder(req.Body); bad != "" {
		errs["body"] = bad + " isn't a placeholder we can fill in."
	}
	vals := s.messageValues(ctx, e, u)
	c.Subject, c.Body = renderMessage(req.Subject, vals), renderMessage(req.Body, vals)
	if req.Channel == "sms" {
		c.Segments, c.Unicode, c.Units = smsSegments(c.Body)
		if c.Segments > maxSMSSegments && errs["body"] == "" {
			errs["body"] = "Too long for an SMS: it would be " + strconv.Itoa(c.Segments) + " parts. Keep it to " + strconv.Itoa(maxSMSSegments) + "."
		}
	}
	c.Ready = s.channelReady(req.Channel)
	return c, errs
}

func (s *Server) previewMessage(w http.ResponseWriter, r *http.Request) {
	var req messageRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	e, err := s.store.GetEnquiry(r.Context(), req.EnquiryID)
	if s.notFoundOr(w, err, "preview message") {
		return
	}
	c, errs := s.compose(r.Context(), e, currentUser(r), &req)
	writeJSON(w, http.StatusOK, map[string]any{"message": c, "problems": errs})
}

func (s *Server) sendEnquiryMessage(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	var req messageRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	ctx := r.Context()
	u := currentUser(r)
	e, err := s.store.GetEnquiry(ctx, id)
	if s.notFoundOr(w, err, "send message") {
		return
	}
	c, errs := s.compose(ctx, e, u, &req)
	var tmplID *int64
	if req.TemplateID > 0 {
		if t, err := s.store.GetTemplate(ctx, req.TemplateID); err != nil || t.Channel != req.Channel {
			errs["templateId"] = "That template doesn't exist for this channel."
		} else {
			tmplID = &t.ID
		}
	}
	if len(errs) > 0 {
		fieldErrors(w, errs)
		return
	}
	if n, err := s.store.MessagesSentSince(ctx, u.ID, time.Now().Add(-time.Hour)); err != nil {
		s.serverError(w, "count messages", err)
		return
	} else if n >= sendsPerHour {
		writeJSON(w, http.StatusTooManyRequests, map[string]string{"error": "You've sent " + strconv.Itoa(sendsPerHour) + " messages in the last hour. Please wait a little."})
		return
	}
	status := "queued"
	if c.Ready {
		status = "sending"
	}
	m, err := s.store.CreateMessage(ctx, store.Message{
		EnquiryID: &e.ID, Channel: req.Channel, To: c.To, Subject: c.Subject, Body: c.Body,
		TemplateID: tmplID, Status: status, Segments: c.Segments, SentBy: &u.ID,
	})
	if err != nil {
		s.serverError(w, "create message", err)
		return
	}
	if c.Ready {
		m.ReplyTo = u.Email
		m = s.sendMessage(ctx, m)
	}
	writeJSON(w, http.StatusCreated, m)
}

// sendMessage delivers a message already marked sending, records the result
// and returns the message as stored.
func (s *Server) sendMessage(ctx context.Context, m store.Message) store.Message {
	sctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 30*time.Second)
	defer cancel()
	var err error
	switch {
	case !s.channelReady(m.Channel):
		err = errors.New(m.Channel + " is not set up")
	case m.Channel == "sms":
		err = s.cfg.SMS.Send(sctx, m.To, m.Body)
	default:
		err = s.mailer.Send(sctx, notify.Message{To: []string{m.To}, ReplyTo: m.ReplyTo, Subject: m.Subject, Body: m.Body})
	}
	msg := ""
	if err != nil {
		msg = err.Error()
		if len(msg) > 300 {
			msg = msg[:300]
		}
		s.log.Warn("message not sent", "id", m.ID, "channel", m.Channel, "err", msg)
	}
	if err := s.store.FinishMessage(sctx, m.ID, msg); err != nil {
		s.log.Error("finish message", "id", m.ID, "err", err)
	}
	if out, err := s.store.GetMessage(sctx, m.ID); err == nil {
		return out
	}
	return m
}

// flushQueuedMessages sends messages written before email or SMS was set up.
// Runs at start-up (the settings come from the environment) and every 6 hours.
func (s *Server) flushQueuedMessages(ctx context.Context) {
	for _, ch := range []string{"email", "sms"} {
		if !s.channelReady(ch) {
			continue
		}
		for {
			list, expired, err := s.store.ClaimQueuedMessages(ctx, ch, 20)
			if err != nil {
				s.log.Error("claim queued messages", "err", err)
				break
			}
			if expired > 0 {
				s.log.Info("expired old queued messages", "channel", ch, "rows", expired)
			}
			for _, m := range list {
				s.sendMessage(ctx, m)
			}
			if len(list) < 20 {
				break
			}
		}
	}
}

func (s *Server) listMessages(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	pg, size, offset := page(r)
	enq, _ := strconv.ParseInt(q.Get("enquiry"), 10, 64)
	f := store.MessageFilter{EnquiryID: enq, Q: trimTo(q.Get("q"), 100), Limit: size, Offset: offset}
	switch st := q.Get("status"); st {
	case "queued", "sending", "sent", "failed", "cancelled", "expired":
		f.Status = st
	}
	if ch := q.Get("channel"); ch == "email" || ch == "sms" {
		f.Channel = ch
	}
	items, total, err := s.store.ListMessages(r.Context(), f)
	if err != nil {
		s.serverError(w, "list messages", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items, "total": total, "page": pg, "pageSize": size, "email": s.emailReady(), "sms": s.smsReady()})
}

// messageAction cancels a queued message or retries a failed one.
func (s *Server) messageAction(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	var from, to string
	switch r.PathValue("action") {
	case "cancel":
		from, to = "queued", "cancelled"
	case "retry":
		from, to = "failed", "sending"
		if m, err := s.store.GetMessage(r.Context(), id); err == nil && !s.channelReady(m.Channel) {
			to = "queued"
		}
	default:
		http.NotFound(w, r)
		return
	}
	m, err := s.store.MoveMessage(r.Context(), id, from, to)
	if errors.Is(err, store.ErrConflict) {
		writeJSON(w, http.StatusConflict, map[string]string{"error": "This message has already moved on. Refresh to see where it is."})
		return
	}
	if s.notFoundOr(w, err, "message action") {
		return
	}
	if to == "sending" {
		u := currentUser(r)
		m.ReplyTo = u.Email
		m = s.sendMessage(r.Context(), m)
	}
	writeJSON(w, http.StatusOK, m)
}
