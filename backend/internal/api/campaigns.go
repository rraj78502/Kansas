package api

import (
	"context"
	"errors"
	"net/http"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/rraj78502/Kansas/backend/internal/notify"
	"github.com/rraj78502/Kansas/backend/internal/store"
)

// Campaigns: one email or SMS to a chosen group, sent in the background a
// batch at a time, with an unsubscribe link and a do-not-contact list.

const (
	maxCampaignRecipients = 5000
	emailBatch            = 15 // per 30 seconds: 30 a minute
	smsBatch              = 30
)

var (
	campaignSources = []string{"contact", "visa", "visa-check", "popup", "form", "walk-in"}
	unsubTokenRe    = regexp.MustCompile(`^[A-Za-z0-9_-]{20,64}$`)
)

type campaignRequest struct {
	Name     string                 `json:"name"`
	Channel  string                 `json:"channel"`
	Audience store.CampaignAudience `json:"audience"`
	Subject  string                 `json:"subject"`
	Body     string                 `json:"body"`
}

// validate checks what a draft may hold; content is checked fully on sending.
func (c *campaignRequest) validate() map[string]string {
	errs := map[string]string{}
	c.Name, c.Subject, c.Body = strings.TrimSpace(c.Name), strings.TrimSpace(c.Subject), strings.TrimSpace(c.Body)
	if l := utf8.RuneCountInString(c.Name); l < 2 || l > 120 {
		errs["name"] = "Give the campaign a name (2–120 characters)."
	}
	if c.Channel != "email" && c.Channel != "sms" {
		errs["channel"] = "Choose email or SMS."
	}
	a := &c.Audience
	a.Country = trimTo(strings.TrimSpace(a.Country), 60)
	switch a.Kind {
	case "subscribers":
		*a = store.CampaignAudience{Kind: "subscribers"}
		if c.Channel == "sms" {
			errs["audience"] = "Newsletter subscribers only gave an email address."
		}
	case "enquiries":
		for _, st := range a.Statuses {
			if !slices.Contains(store.EnquiryStatuses, st) {
				errs["audience"] = "Unknown enquiry status."
			}
		}
		for _, src := range a.Sources {
			if !slices.Contains(campaignSources, src) {
				errs["audience"] = "Unknown source."
			}
		}
		for _, d := range []string{a.From, a.To} {
			if d != "" && !dayRe.MatchString(d) {
				errs["audience"] = "Dates must be YYYY-MM-DD."
			}
		}
		if a.From != "" && a.To != "" && a.From > a.To {
			errs["audience"] = "The start date is after the end date."
		}
	default:
		errs["audience"] = "Choose who it goes to."
	}
	if utf8.RuneCountInString(c.Subject) > 200 {
		errs["subject"] = "Keep the subject to 200 characters."
	}
	if utf8.RuneCountInString(c.Body) > 10000 {
		errs["body"] = "Keep the message to 10,000 characters."
	}
	if bad := unknownPlaceholder(c.Subject); bad != "" {
		errs["subject"] = bad + " isn't a placeholder we can fill in."
	}
	if bad := unknownPlaceholder(c.Body); bad != "" {
		errs["body"] = bad + " isn't a placeholder we can fill in."
	}
	return errs
}

type audienceStats struct {
	Count      int  `json:"count"`
	Matched    int  `json:"matched"`
	NoAddress  int  `json:"noAddress"`
	OptedOut   int  `json:"optedOut"`
	Duplicates int  `json:"duplicates"`
	TooMany    bool `json:"tooMany"`
}

// recipients works out who a campaign would reach now.
func (s *Server) recipients(ctx context.Context, channel string, a store.CampaignAudience) ([]store.Recipient, audienceStats, error) {
	var st audienceStats
	people, err := s.store.AudiencePeople(ctx, a, 20000)
	if err != nil {
		return nil, st, err
	}
	optOut, err := s.store.OptOutSet(ctx)
	if err != nil {
		return nil, st, err
	}
	seen := map[string]bool{}
	out := []store.Recipient{}
	st.Matched = len(people)
	for _, p := range people {
		addr := campaignAddress(channel, p.Email, p.Phone)
		switch {
		case addr == "":
			st.NoAddress++
		case optOut[addr]:
			st.OptedOut++
		case seen[addr]:
			st.Duplicates++
		default:
			seen[addr] = true
			out = append(out, store.Recipient{EnquiryID: p.EnquiryID, Name: p.Name, Country: p.Country, Course: p.Course, Address: addr, Status: "queued"})
		}
	}
	st.Count = len(out)
	st.TooMany = st.Count > maxCampaignRecipients
	return out, st, nil
}

// campaignAddress is the normalised address a campaign uses: lower-case email
// or a 10-digit Nepali mobile; "" if there isn't a usable one.
func campaignAddress(channel, email, phone string) string {
	if channel == "sms" {
		return nepalMobile(phone)
	}
	e := strings.ToLower(strings.TrimSpace(email))
	if e == "" || !validEmail(e) {
		return ""
	}
	return e
}

func (s *Server) campaignValues(office map[string]string, r store.Recipient, staffName, staffEmail string) map[string]string {
	v := make(map[string]string, len(office)+6)
	for k, x := range office {
		v[k] = x
	}
	v["first_name"], v["full_name"], v["country"], v["course"] = firstName(r.Name), r.Name, r.Country, r.Course
	v["staff_name"], v["staff_email"] = staffName, staffEmail
	return v
}

func (s *Server) unsubscribeURL(token string) string {
	return strings.TrimRight(s.cfg.PublicURL, "/") + "/unsubscribe/" + token
}

func (s *Server) emailFooter(office map[string]string, token string) string {
	return "\n\n--\nYou are receiving this because you were in touch with " + office["office"] +
		". To stop these emails: " + s.unsubscribeURL(token)
}

// ---------- handlers ----------

func (s *Server) campaignOptions(w http.ResponseWriter, r *http.Request) {
	services, err := s.store.ListServices(r.Context(), true)
	if err != nil {
		s.serverError(w, "list services", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"statuses": store.EnquiryStatuses, "sources": campaignSources, "services": services,
		"placeholders": messagePlaceholders, "email": s.emailReady(), "sms": s.smsReady(), "max": maxCampaignRecipients,
	})
}

func (s *Server) listCampaigns(w http.ResponseWriter, r *http.Request) {
	list, err := s.store.ListCampaigns(r.Context())
	if err != nil {
		s.serverError(w, "list campaigns", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"campaigns": list, "email": s.emailReady(), "sms": s.smsReady()})
}

func (s *Server) getCampaign(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	c, err := s.store.GetCampaign(r.Context(), id)
	if s.notFoundOr(w, err, "get campaign") {
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"campaign": c, "ready": s.channelReady(c.Channel)})
}

func (s *Server) saveCampaign(w http.ResponseWriter, r *http.Request) {
	var req campaignRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	if errs := req.validate(); len(errs) > 0 {
		fieldErrors(w, errs)
		return
	}
	c := store.Campaign{Name: req.Name, Channel: req.Channel, Audience: req.Audience, Subject: req.Subject, Body: req.Body}
	if r.PathValue("id") != "" {
		id, ok := pathID(w, r)
		if !ok {
			return
		}
		c.ID = id
	}
	out, err := s.store.SaveCampaign(r.Context(), c, currentUser(r).ID)
	if errors.Is(err, store.ErrConflict) {
		writeJSON(w, http.StatusConflict, map[string]string{"error": "This campaign has already been sent, so it can't be changed."})
		return
	}
	if s.notFoundOr(w, err, "save campaign") {
		return
	}
	status := http.StatusOK
	if c.ID == 0 {
		status = http.StatusCreated
	}
	writeJSON(w, status, out)
}

func (s *Server) deleteCampaign(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	err := s.store.DeleteDraftCampaign(r.Context(), id)
	if errors.Is(err, store.ErrConflict) {
		writeJSON(w, http.StatusConflict, map[string]string{"error": "Only a draft can be deleted. Cancel it instead."})
		return
	}
	if s.notFoundOr(w, err, "delete campaign") {
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// campaignAudience counts who a draft would reach and previews the message
// for the first of them.
func (s *Server) campaignAudience(w http.ResponseWriter, r *http.Request) {
	var req campaignRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	req.Name = "preview"
	if errs := req.validate(); errs["audience"] != "" || errs["channel"] != "" {
		fieldErrors(w, errs)
		return
	}
	list, st, err := s.recipients(r.Context(), req.Channel, req.Audience)
	if err != nil {
		s.serverError(w, "campaign audience", err)
		return
	}
	sample := []map[string]string{}
	for _, x := range list[:min(5, len(list))] {
		sample = append(sample, map[string]string{"name": x.Name, "address": x.Address})
	}
	first := store.Recipient{Name: "Sita Rai", Country: "Australia", Course: "Bachelor of Nursing"}
	if len(list) > 0 {
		first = list[0]
	}
	u := currentUser(r)
	office := s.officeValues(r.Context())
	vals := s.campaignValues(office, first, u.Name, u.Email)
	c := composed{To: first.Address, Subject: renderMessage(req.Subject, vals), Body: renderMessage(req.Body, vals)}
	if req.Channel == "sms" {
		c.Segments, c.Unicode, c.Units = smsSegments(c.Body)
	} else if c.Body != "" {
		c.Body += s.emailFooter(office, "…")
	}
	c.Ready = s.channelReady(req.Channel)
	writeJSON(w, http.StatusOK, map[string]any{"stats": st, "sample": sample, "preview": c})
}

// checkContent makes sure a campaign is complete enough to send.
func checkContent(c store.Campaign) map[string]string {
	errs := map[string]string{}
	if c.Channel == "email" && strings.TrimSpace(c.Subject) == "" {
		errs["subject"] = "Write a subject."
	}
	if strings.TrimSpace(c.Body) == "" {
		errs["body"] = "Write the message."
	}
	return errs
}

func (s *Server) testCampaign(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	ctx := r.Context()
	c, err := s.store.GetCampaign(ctx, id)
	if s.notFoundOr(w, err, "test campaign") {
		return
	}
	if c.Channel != "email" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "Test sends are for email campaigns. Check an SMS with the preview."})
		return
	}
	if errs := checkContent(c); len(errs) > 0 {
		fieldErrors(w, errs)
		return
	}
	if !s.emailReady() {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "Email isn't set up on the server yet, so a test can't be sent."})
		return
	}
	u := currentUser(r)
	office := s.officeValues(ctx)
	vals := s.campaignValues(office, store.Recipient{Name: u.Name}, u.Name, u.Email)
	err = s.mailer.Send(ctx, notify.Message{To: []string{u.Email}, Subject: "[Test] " + renderMessage(c.Subject, vals),
		Body: renderMessage(c.Body, vals) + s.emailFooter(office, "test-link-does-nothing")})
	if err != nil {
		s.log.Warn("campaign test", "err", err)
		writeJSON(w, http.StatusBadGateway, map[string]string{"error": "The email server refused the test. Check the email settings."})
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"sentTo": u.Email})
}

func (s *Server) sendCampaign(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	var req struct {
		Count int `json:"count"` // how many people the sender agreed to
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	ctx := r.Context()
	c, err := s.store.GetCampaign(ctx, id)
	if s.notFoundOr(w, err, "send campaign") {
		return
	}
	if c.Status != "draft" {
		writeJSON(w, http.StatusConflict, map[string]string{"error": "This campaign has already been sent."})
		return
	}
	if errs := checkContent(c); len(errs) > 0 {
		fieldErrors(w, errs)
		return
	}
	list, st, err := s.recipients(ctx, c.Channel, c.Audience)
	if err != nil {
		s.serverError(w, "campaign recipients", err)
		return
	}
	switch {
	case st.Count == 0:
		fieldErrors(w, map[string]string{"audience": "Nobody to send to: no one matches, or nobody has a usable address."})
		return
	case st.TooMany:
		fieldErrors(w, map[string]string{"audience": "That is " + strconv.Itoa(st.Count) + " people. Narrow it to " + strconv.Itoa(maxCampaignRecipients) + " or fewer."})
		return
	case req.Count != st.Count:
		writeJSON(w, http.StatusConflict, map[string]any{"error": "The audience is now " + strconv.Itoa(st.Count) + " people. Check it and confirm again.", "count": st.Count})
		return
	}
	if c.Channel == "sms" {
		office := s.officeValues(ctx)
		for _, x := range list {
			if n, _, _ := smsSegments(renderMessage(c.Body, s.campaignValues(office, x, "", ""))); n > maxSMSSegments {
				fieldErrors(w, map[string]string{"body": "Too long for an SMS for some people (more than " + strconv.Itoa(maxSMSSegments) + " parts)."})
				return
			}
		}
	}
	for i := range list {
		if list[i].Token, err = randomKey(24); err != nil {
			s.serverError(w, "campaign token", err)
			return
		}
	}
	out, err := s.store.StartCampaign(ctx, id, currentUser(r).ID, list)
	if errors.Is(err, store.ErrConflict) {
		writeJSON(w, http.StatusConflict, map[string]string{"error": "This campaign has already been sent."})
		return
	}
	if err != nil {
		s.serverError(w, "start campaign", err)
		return
	}
	s.log.Info("campaign started", "id", id, "channel", c.Channel, "recipients", len(list), "by", currentUser(r).ID)
	writeJSON(w, http.StatusOK, map[string]any{"campaign": out, "ready": s.channelReady(c.Channel)})
}

func (s *Server) campaignAction(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	var from []string
	var to string
	switch r.PathValue("action") {
	case "pause":
		from, to = []string{"sending"}, "paused"
	case "resume":
		from, to = []string{"paused"}, "sending"
	case "cancel":
		from, to = []string{"sending", "paused"}, "cancelled"
	default:
		http.NotFound(w, r)
		return
	}
	c, err := s.store.MoveCampaign(r.Context(), id, from, to)
	if errors.Is(err, store.ErrConflict) {
		writeJSON(w, http.StatusConflict, map[string]string{"error": "The campaign is " + c.Status + " now, so that can't be done."})
		return
	}
	if s.notFoundOr(w, err, "campaign action") {
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"campaign": c, "ready": s.channelReady(c.Channel)})
}

func (s *Server) listCampaignRecipients(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	pg, size, offset := page(r)
	status := r.URL.Query().Get("status")
	if !slices.Contains([]string{"", "queued", "sending", "sent", "failed", "skipped", "cancelled", "unsubscribed"}, status) {
		status = ""
	}
	items, total, err := s.store.ListRecipients(r.Context(), id, status, size, offset)
	if err != nil {
		s.serverError(w, "list recipients", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items, "total": total, "page": pg, "pageSize": size})
}

// ---------- do-not-contact list ----------

func (s *Server) listOptOuts(w http.ResponseWriter, r *http.Request) {
	pg, size, offset := page(r)
	items, total, err := s.store.ListOptOuts(r.Context(), trimTo(r.URL.Query().Get("q"), 100), size, offset)
	if err != nil {
		s.serverError(w, "list opt-outs", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items, "total": total, "page": pg, "pageSize": size})
}

func (s *Server) addOptOut(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Address string `json:"address"`
		Note    string `json:"note"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	channel, addr := "email", campaignAddress("email", req.Address, "")
	if !strings.Contains(req.Address, "@") {
		channel, addr = "sms", campaignAddress("sms", "", req.Address)
	}
	if addr == "" {
		fieldErrors(w, map[string]string{"address": "Enter an email address or a Nepali mobile number."})
		return
	}
	err := s.store.AddOptOut(r.Context(), addr, channel, trimTo(strings.TrimSpace(req.Note), 200), currentUser(r).ID)
	if errors.Is(err, store.ErrConflict) {
		fieldErrors(w, map[string]string{"address": "Already on the list."})
		return
	}
	if err != nil {
		s.serverError(w, "add opt-out", err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]string{"address": addr, "channel": channel})
}

func (s *Server) deleteOptOut(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	if s.notFoundOr(w, s.store.DeleteOptOut(r.Context(), id), "delete opt-out") {
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// ---------- public unsubscribe ----------

// maskAddress shows enough of an address to recognise it: ra***@gmail.com, 98****1234.
func maskAddress(a string) string {
	if at := strings.IndexByte(a, '@'); at > 0 {
		keep := min(2, at)
		return a[:keep] + strings.Repeat("*", max(3, at-keep)) + a[at:]
	}
	if len(a) == 10 {
		return a[:2] + "****" + a[6:]
	}
	return "***"
}

func (s *Server) unsubscribeInfo(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	token := r.PathValue("token")
	if !unsubTokenRe.MatchString(token) {
		http.NotFound(w, r)
		return
	}
	rec, channel, done, err := s.store.RecipientByToken(r.Context(), token)
	if s.notFoundOr(w, err, "unsubscribe info") {
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"address": maskAddress(rec.Address), "channel": channel, "done": done})
}

func (s *Server) unsubscribe(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	token := r.PathValue("token")
	if !unsubTokenRe.MatchString(token) {
		http.NotFound(w, r)
		return
	}
	if s.notFoundOr(w, s.store.Unsubscribe(r.Context(), token), "unsubscribe") {
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"done": true})
}

// ---------- background sending ----------

// RunCampaignJobs sends running campaigns a batch every 30 seconds until ctx ends.
func (s *Server) RunCampaignJobs(ctx context.Context) {
	if n, err := s.store.FailInterruptedRecipients(ctx); err != nil {
		s.log.Error("fail interrupted recipients", "err", err)
	} else if n > 0 {
		s.log.Warn("campaign sends interrupted by restart", "rows", n)
	}
	t := time.NewTicker(30 * time.Second)
	defer t.Stop()
	for {
		s.campaignTick(ctx)
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}

// campaignTick sends one batch per channel that is set up.
func (s *Server) campaignTick(ctx context.Context) {
	var office map[string]string
	var optOut map[string]bool
	staff := map[int64][2]string{}
	for _, ch := range []string{"email", "sms"} {
		if !s.channelReady(ch) {
			continue
		}
		batch := emailBatch
		if ch == "sms" {
			batch = smsBatch
		}
		list, err := s.store.ClaimRecipients(ctx, ch, batch)
		if err != nil {
			s.log.Error("claim campaign recipients", "err", err)
			continue
		}
		if len(list) == 0 {
			continue
		}
		if office == nil {
			office = s.officeValues(ctx)
			if optOut, err = s.store.OptOutSet(ctx); err != nil {
				s.log.Error("opt-outs", "err", err)
				optOut = map[string]bool{}
			}
		}
		for _, rc := range list {
			if optOut[rc.Address] {
				s.finishRecipient(ctx, rc.ID, "skipped", "On the do-not-contact list.")
				continue
			}
			var sender [2]string
			if rc.SentBy != nil {
				if v, ok := staff[*rc.SentBy]; ok {
					sender = v
				} else {
					email, name, _ := s.store.StaffEmail(ctx, *rc.SentBy)
					sender = [2]string{name, email}
					staff[*rc.SentBy] = sender
				}
			}
			vals := s.campaignValues(office, rc.Recipient, sender[0], sender[1])
			body := renderMessage(rc.Body, vals)
			sctx, cancel := context.WithTimeout(ctx, 30*time.Second)
			if ch == "sms" {
				err = s.cfg.SMS.Send(sctx, rc.Address, body)
			} else {
				err = s.mailer.Send(sctx, notify.Message{To: []string{rc.Address}, ReplyTo: sender[1],
					Subject: renderMessage(rc.Subject, vals), Body: body + s.emailFooter(office, rc.Token),
					ListUnsubscribe: s.unsubscribeURL(rc.Token)})
			}
			cancel()
			if err != nil {
				msg := err.Error()
				if len(msg) > 300 {
					msg = msg[:300]
				}
				s.finishRecipient(ctx, rc.ID, "failed", msg)
			} else {
				s.finishRecipient(ctx, rc.ID, "sent", "")
			}
		}
	}
	if err := s.store.FinishCampaigns(ctx); err != nil {
		s.log.Error("finish campaigns", "err", err)
	}
}

func (s *Server) finishRecipient(ctx context.Context, id int64, status, msg string) {
	if err := s.store.FinishRecipient(context.WithoutCancel(ctx), id, status, msg); err != nil {
		s.log.Error("finish recipient", "id", id, "err", err)
	}
}
