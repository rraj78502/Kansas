package api

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"math"
	"net/http"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/rraj78502/Kansas/backend/internal/store"
)

// Quotations: cost estimates for a lead, shared by a private link.
// See docs/plans/quotations.md.

const (
	quoteValidDays = 30
	maxQuoteItems  = 30
	maxQuoteAmount = 1e10
)

var (
	currencyRe   = regexp.MustCompile(`^[A-Z]{3}$`)
	quoteTokenRe = regexp.MustCompile(`^[A-Za-z0-9_-]{40,50}$`)
)

func nepalToday() string { return time.Now().In(nepal).Format("2006-01-02") }

func newQuoteToken() (string, error) {
	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(buf), nil
}

// cleanItems trims and checks quote or template lines. Amounts may be blank.
func cleanItems(items []store.QuoteItem, errs map[string]string) []store.QuoteItem {
	if len(items) > maxQuoteItems {
		errs["items"] = fmt.Sprintf("Keep it to %d lines or fewer.", maxQuoteItems)
		return items
	}
	out := make([]store.QuoteItem, 0, len(items))
	for n, it := range items {
		it.Label, it.PaidTo, it.Note = trimTo(it.Label, 120), trimTo(it.PaidTo, 80), trimTo(it.Note, 200)
		it.Currency = strings.ToUpper(strings.TrimSpace(it.Currency))
		if it.Currency == "" {
			it.Currency = "NPR"
		}
		key := "items." + strconv.Itoa(n)
		switch {
		case !slices.Contains(store.QuoteItemKinds, it.Kind):
			errs[key] = "Choose what kind of line this is."
		case it.Label == "":
			errs[key] = "Give this line a name."
		case !currencyRe.MatchString(it.Currency):
			errs[key] = "Choose a currency."
		case it.Amount != nil && (*it.Amount < 0 || *it.Amount > maxQuoteAmount || math.IsNaN(*it.Amount)):
			errs[key] = "Enter an amount of 0 or more."
		}
		if it.Kind != "third_party" {
			it.PaidTo = ""
		}
		if it.Kind == "discount" {
			it.Optional = false
		}
		if it.ServiceID != nil && *it.ServiceID <= 0 {
			it.ServiceID = nil
		}
		it.ServiceName = ""
		out = append(out, it)
	}
	return out
}

// quoteTotals adds up the lines in NPR. It returns the rates used and the
// currencies that have no rate, and the totals rounded to the nearest 100.
func quoteTotals(items []store.QuoteItem, rates map[string]float64) (total, optional int64, used map[string]float64, missing []string) {
	used = map[string]float64{}
	var t, o float64
	for _, it := range items {
		if it.Amount == nil {
			continue
		}
		rate := 1.0
		if it.Currency != "NPR" {
			r, ok := rates[it.Currency]
			if !ok || r <= 0 {
				if !slices.Contains(missing, it.Currency) {
					missing = append(missing, it.Currency)
				}
				continue
			}
			rate, used[it.Currency] = r, r
		}
		v := *it.Amount * rate
		switch {
		case it.Kind == "discount":
			t -= v
		case it.Optional:
			o += v
		default:
			t += v
		}
	}
	round := func(v float64) int64 { return int64(math.Round(v/100) * 100) }
	return max(round(t), 0), round(o), used, missing
}

func (s *Server) rateMap(r *http.Request) (map[string]float64, []store.ExchangeRate, error) {
	list, err := s.store.ListRates(r.Context())
	if err != nil {
		return nil, nil, err
	}
	m := map[string]float64{}
	for _, x := range list {
		if x.NPRPerUnit != nil {
			m[x.Currency] = *x.NPRPerUnit
		}
	}
	return m, list, nil
}

// ---------- Exchange rates ----------

func (s *Server) listRates(w http.ResponseWriter, r *http.Request) {
	items, err := s.store.ListRates(r.Context())
	if err != nil {
		s.serverError(w, "list rates", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (s *Server) saveRates(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Rates map[string]*float64 `json:"rates"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	errs := map[string]string{}
	if len(req.Rates) > 20 {
		errs["rates"] = "Too many currencies."
	}
	for cur, v := range req.Rates {
		if !currencyRe.MatchString(cur) || cur == "NPR" {
			errs[cur] = "Use a three-letter currency code."
		} else if v != nil && (*v <= 0 || *v > 100000 || math.IsNaN(*v)) {
			errs[cur] = "Enter how many rupees one unit is worth."
		}
	}
	if len(errs) > 0 {
		fieldErrors(w, errs)
		return
	}
	if err := s.store.SetRates(r.Context(), req.Rates, currentUser(r).ID); err != nil {
		s.serverError(w, "save rates", err)
		return
	}
	s.listRates(w, r)
}

// ---------- Templates ----------

func (s *Server) listQuoteTemplates(w http.ResponseWriter, r *http.Request) {
	items, err := s.store.ListQuoteTemplates(r.Context(), r.URL.Query().Get("active") == "1")
	if err != nil {
		s.serverError(w, "list quote templates", err)
		return
	}
	services, err := s.store.ListServices(r.Context(), false)
	if err != nil {
		s.serverError(w, "list services", err)
		return
	}
	for n := range items {
		linkServices(items[n].Items, services)
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

// linkServices turns the service names in seeded template lines into ids, so
// editing a template keeps the link to the service (and its price).
func linkServices(items []store.QuoteItem, services []store.Service) {
	for n, it := range items {
		if it.ServiceID == nil && it.ServiceName != "" {
			for _, sv := range services {
				if strings.EqualFold(sv.Name, it.ServiceName) {
					id := sv.ID
					items[n].ServiceID = &id
					break
				}
			}
		}
		items[n].ServiceName = ""
	}
}

func (s *Server) saveQuoteTemplate(w http.ResponseWriter, r *http.Request) {
	var t store.QuoteTemplate
	if !decodeJSONMax(w, r, &t, 64<<10) {
		return
	}
	t.ID = 0
	if r.Method == http.MethodPut {
		id, ok := pathID(w, r)
		if !ok {
			return
		}
		t.ID = id
	}
	errs := map[string]string{}
	t.Name, t.Country, t.StudyLevel = trimTo(t.Name, 80), trimTo(t.Country, 60), trimTo(t.StudyLevel, 60)
	t.Intro, t.Terms = trimTo(t.Intro, 1000), trimTo(t.Terms, 2000)
	if len([]rune(t.Name)) < 2 {
		errs["name"] = "Give the template a name."
	}
	if t.ServiceID != nil && *t.ServiceID <= 0 {
		t.ServiceID = nil
	}
	t.Items = cleanItems(t.Items, errs)
	if len(t.Items) == 0 && errs["items"] == "" {
		errs["items"] = "Add at least one line."
	}
	if len(errs) > 0 {
		fieldErrors(w, errs)
		return
	}
	err := s.store.SaveQuoteTemplate(r.Context(), &t, currentUser(r).ID)
	if errors.Is(err, store.ErrConflict) {
		fieldErrors(w, map[string]string{"name": "A template with this name already exists."})
		return
	}
	if isFKViolation(err) {
		fieldErrors(w, map[string]string{"serviceId": "Choose a service from the list."})
		return
	}
	if s.notFoundOr(w, err, "save quote template") {
		return
	}
	t, err = s.store.GetQuoteTemplate(r.Context(), t.ID)
	if s.notFoundOr(w, err, "get quote template") {
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"template": t})
}

func (s *Server) deleteQuoteTemplate(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	err := s.store.DeleteQuoteTemplate(r.Context(), id)
	if errors.Is(err, store.ErrConflict) {
		writeJSON(w, http.StatusConflict, map[string]string{"error": "Quotes were made from this template. Switch it off instead."})
		return
	}
	if s.notFoundOr(w, err, "delete quote template") {
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

// ---------- Quotations (admin) ----------

type quoteRequest struct {
	Title      string            `json:"title"`
	University string            `json:"university"`
	Intake     string            `json:"intake"`
	Intro      string            `json:"intro"`
	Terms      string            `json:"terms"`
	ValidUntil string            `json:"validUntil"`
	Items      []store.QuoteItem `json:"items"`
}

func (req quoteRequest) apply(q *store.Quotation) map[string]string {
	errs := map[string]string{}
	q.Title, q.University = trimTo(req.Title, 120), trimTo(req.University, 120)
	q.Intro, q.Terms = trimTo(req.Intro, 1000), trimTo(req.Terms, 2000)
	if len([]rune(q.Title)) < 2 {
		errs["title"] = "Give this option a title."
	}
	switch {
	case req.Intake == "":
		q.Intake = nil
	case monthRe.MatchString(req.Intake):
		q.Intake = &req.Intake
	default:
		errs["intake"] = "Choose a month."
	}
	switch {
	case req.ValidUntil == "":
		q.ValidUntil = nil
	case dayRe.MatchString(req.ValidUntil):
		q.ValidUntil = &req.ValidUntil
	default:
		errs["validUntil"] = "Choose a date."
	}
	q.Items = cleanItems(req.Items, errs)
	return errs
}

func (s *Server) listQuotations(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	f := store.QuotationFilter{Query: strings.TrimSpace(q.Get("q")), View: q.Get("view"), Me: currentUser(r).ID}
	if st := q.Get("status"); st == "open" || slices.Contains(store.QuoteStatuses, st) {
		f.Status = st
	}
	pageNum, size, offset := page(r)
	f.Limit, f.Offset = size, offset
	items, total, err := s.store.ListQuotations(r.Context(), f)
	if err != nil {
		s.serverError(w, "list quotations", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items, "total": total, "page": pageNum, "pageSize": size})
}

func (s *Server) exportQuotations(w http.ResponseWriter, r *http.Request) {
	f := store.QuotationFilter{Query: strings.TrimSpace(r.URL.Query().Get("q")), View: r.URL.Query().Get("view"), Me: currentUser(r).ID, Limit: 5000}
	if st := r.URL.Query().Get("status"); st == "open" || slices.Contains(store.QuoteStatuses, st) {
		f.Status = st
	}
	items, _, err := s.store.ListQuotations(r.Context(), f)
	if err != nil {
		s.serverError(w, "export quotations", err)
		return
	}
	cw := startCSV(w, "quotations")
	cw.Write([]string{"ID", "Person", "Phone", "Email", "Title", "Service", "Country", "University", "Intake", "Status", "Total NPR", //nolint:errcheck
		"Budget NPR", "Sent", "Views", "Reply", "Reply note", "Created by"})
	num := func(p *int64) string {
		if p == nil {
			return ""
		}
		return strconv.FormatInt(*p, 10)
	}
	for _, q := range items {
		var name, phone, email, sent string
		if q.Person != nil {
			name, phone, email = q.Person.Name, q.Person.Phone, q.Person.Email
		}
		if q.SentAt != nil {
			sent = nepalTime(*q.SentAt)
		}
		cw.Write(safeRow(strconv.FormatInt(q.ID, 10), name, phone, email, q.Title, q.ServiceName, q.Country, q.University, deref(q.Intake), //nolint:errcheck
			q.Status, num(q.TotalNPR), num(q.BudgetNPR), sent, strconv.Itoa(q.ViewCount), q.Response, q.ResponseNote, q.CreatedByName))
	}
	cw.Flush()
}

func deref(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}

func (s *Server) quoteStats(w http.ResponseWriter, r *http.Request) {
	st, err := s.store.QuoteStats(r.Context(), currentUser(r).ID)
	if err != nil {
		s.serverError(w, "quote stats", err)
		return
	}
	writeJSON(w, http.StatusOK, st)
}

// createQuotation starts a draft for an interest (or an enquiry), from a template when one is given.
func (s *Server) createQuotation(w http.ResponseWriter, r *http.Request) {
	var req struct {
		InterestID int64 `json:"interestId"`
		EnquiryID  int64 `json:"enquiryId"`
		TemplateID int64 `json:"templateId"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	ctx := r.Context()
	q := store.Quotation{Items: []store.QuoteItem{}}
	var in *store.Interest
	switch {
	case req.InterestID > 0:
		i, err := s.store.GetInterest(ctx, req.InterestID)
		if s.notFoundOr(w, err, "get interest") {
			return
		}
		in = &i
		q.InterestID, q.EnquiryID, q.PersonKey = &i.ID, i.EnquiryID, i.PersonKey
		q.University, q.Intake = i.University, i.Intake
	case req.EnquiryID > 0:
		e, err := s.store.GetEnquiry(ctx, req.EnquiryID)
		if s.notFoundOr(w, err, "get enquiry") {
			return
		}
		q.EnquiryID, q.PersonKey = &e.ID, e.PersonKey
	default:
		fieldErrors(w, map[string]string{"interestId": "Choose who the quote is for."})
		return
	}
	if q.PersonKey == "" {
		writeJSON(w, http.StatusConflict, map[string]string{"error": "This enquiry has no email or phone, so a quote can't be shared."})
		return
	}
	services, err := s.store.ListServices(ctx, false)
	if err != nil {
		s.serverError(w, "list services", err)
		return
	}
	byID := map[int64]store.Service{}
	for _, sv := range services {
		byID[sv.ID] = sv
	}
	if req.TemplateID > 0 {
		t, err := s.store.GetQuoteTemplate(ctx, req.TemplateID)
		if errors.Is(err, store.ErrNotFound) {
			fieldErrors(w, map[string]string{"templateId": "Choose a template from the list."})
			return
		}
		if err != nil {
			s.serverError(w, "get quote template", err)
			return
		}
		q.TemplateID, q.Intro, q.Terms = &t.ID, t.Intro, t.Terms
		linkServices(t.Items, services)
		q.Items = append(q.Items, t.Items...)
	} else if in != nil {
		sid := in.ServiceID
		q.Items = append(q.Items, store.QuoteItem{Kind: "kansas", Label: in.ServiceName + " service", Currency: "NPR", ServiceID: &sid})
	}
	// Kansas lines take the service's price when the template leaves it blank.
	for n, it := range q.Items {
		if it.Kind == "kansas" && it.Amount == nil && it.ServiceID != nil {
			if sv, ok := byID[*it.ServiceID]; ok && sv.FeeNPR != nil {
				v := float64(*sv.FeeNPR)
				q.Items[n].Amount = &v
			}
		}
	}
	existing, err := s.store.QuotationsByPerson(ctx, q.PersonKey)
	if err != nil {
		s.serverError(w, "person quotations", err)
		return
	}
	q.Title = "Option " + string(rune('A'+min(len(existing), 25)))
	if in != nil {
		q.Title += ": " + strings.Join(nonEmpty(in.ServiceName, in.Country, in.StudyLevel), " · ") // the university shows under the title
	}
	q.Title = trimTo(q.Title, 120)
	valid := time.Now().In(nepal).AddDate(0, 0, quoteValidDays).Format("2006-01-02")
	q.ValidUntil = &valid
	if err := s.store.CreateQuotation(ctx, &q, currentUser(r).ID); err != nil {
		s.serverError(w, "create quotation", err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"quotation": map[string]int64{"id": q.ID}})
}

func nonEmpty(v ...string) []string {
	out := []string{}
	for _, x := range v {
		if x = strings.TrimSpace(x); x != "" {
			out = append(out, x)
		}
	}
	return out
}

func (s *Server) getQuotation(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	q, err := s.store.GetQuotation(r.Context(), id)
	if s.notFoundOr(w, err, "get quotation") {
		return
	}
	s.writeQuoteDetail(w, r, q)
}

func (s *Server) writeQuoteDetail(w http.ResponseWriter, r *http.Request, q store.Quotation) {
	ctx := r.Context()
	events, err := s.store.QuotationEvents(ctx, q.ID)
	if err != nil {
		s.serverError(w, "quotation events", err)
		return
	}
	_, rates, err := s.rateMap(r)
	if err != nil {
		s.serverError(w, "list rates", err)
		return
	}
	var person *store.PersonRef
	if enq, err := s.store.PersonEnquiries(ctx, q.PersonKey); err != nil {
		s.serverError(w, "person enquiries", err)
		return
	} else if len(enq) > 0 {
		person = &store.PersonRef{EnquiryID: enq[0].ID, Name: enq[0].Name, Phone: enq[0].Phone, Email: enq[0].Email}
	}
	writeJSON(w, http.StatusOK, map[string]any{"quotation": q, "events": events, "rates": rates, "person": person})
}

func (s *Server) updateQuotation(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	var req quoteRequest
	if !decodeJSONMax(w, r, &req, 64<<10) {
		return
	}
	q := store.Quotation{ID: id}
	if errs := req.apply(&q); len(errs) > 0 {
		fieldErrors(w, errs)
		return
	}
	err := s.store.UpdateQuotation(r.Context(), &q)
	if errors.Is(err, store.ErrConflict) {
		writeJSON(w, http.StatusConflict, map[string]string{"error": "This quote has been sent, so it can't be changed. Revise it instead."})
		return
	}
	if isFKViolation(err) {
		fieldErrors(w, map[string]string{"items": "One of the lines names a service that no longer exists."})
		return
	}
	if s.notFoundOr(w, err, "update quotation") {
		return
	}
	q, err = s.store.GetQuotation(r.Context(), id)
	if s.notFoundOr(w, err, "get quotation") {
		return
	}
	s.writeQuoteDetail(w, r, q)
}

func (s *Server) deleteQuotation(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	err := s.store.DeleteQuotation(r.Context(), id)
	if errors.Is(err, store.ErrConflict) {
		writeJSON(w, http.StatusConflict, map[string]string{"error": "Only drafts can be deleted. Withdraw a sent quote instead."})
		return
	}
	if s.notFoundOr(w, err, "delete quotation") {
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) sendQuotation(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	ctx := r.Context()
	q, err := s.store.GetQuotation(ctx, id)
	if s.notFoundOr(w, err, "get quotation") {
		return
	}
	if q.Status != "draft" {
		writeJSON(w, http.StatusConflict, map[string]string{"error": "This quote has already been sent."})
		return
	}
	errs := map[string]string{}
	if len(q.Items) == 0 {
		errs["items"] = "Add at least one line."
	}
	for n, it := range q.Items {
		if it.Amount == nil {
			errs["items."+strconv.Itoa(n)] = "Enter an amount before sending."
		}
	}
	today := nepalToday()
	if q.ValidUntil == nil || *q.ValidUntil < today {
		errs["validUntil"] = "Choose a valid-until date from today onwards."
	}
	rates, _, err := s.rateMap(r)
	if err != nil {
		s.serverError(w, "list rates", err)
		return
	}
	total, optional, used, missing := quoteTotals(q.Items, rates)
	if len(missing) > 0 {
		errs["rates"] = "Set the exchange rate for " + strings.Join(missing, ", ") + " first (Exchange rates page)."
	}
	if len(errs) > 0 {
		fieldErrors(w, errs)
		return
	}
	token, err := newQuoteToken()
	if err != nil {
		s.serverError(w, "quote token", err)
		return
	}
	sent, err := s.store.SendQuotation(ctx, id, store.QuoteSend{Token: token, ValidUntil: *q.ValidUntil, Rates: used, RatesOn: today,
		TotalNPR: total, OptionalNPR: optional}, currentUser(r).ID)
	if errors.Is(err, store.ErrConflict) {
		writeJSON(w, http.StatusConflict, map[string]string{"error": "This quote has already been sent."})
		return
	}
	if s.notFoundOr(w, err, "send quotation") {
		return
	}
	s.writeQuoteDetail(w, r, sent)
}

func (s *Server) reviseQuotation(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	q, err := s.store.ReviseQuotation(r.Context(), id, currentUser(r).ID)
	if errors.Is(err, store.ErrConflict) {
		writeJSON(w, http.StatusConflict, map[string]string{"error": "Only a sent quote can be revised."})
		return
	}
	if s.notFoundOr(w, err, "revise quotation") {
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"quotation": map[string]int64{"id": q.ID}})
}

func (s *Server) revokeQuotation(w http.ResponseWriter, r *http.Request) {
	s.quoteAction(w, r, "revoke quotation", "This quote can't be withdrawn.", s.store.RevokeQuotation)
}

func (s *Server) handledQuotation(w http.ResponseWriter, r *http.Request) {
	s.quoteAction(w, r, "quote reply handled", "There is no reply waiting on this quote.", s.store.MarkQuoteReplyHandled)
}

func (s *Server) quoteAction(w http.ResponseWriter, r *http.Request, op, conflict string, fn func(ctx context.Context, id, by int64) error) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	err := fn(r.Context(), id, currentUser(r).ID)
	if errors.Is(err, store.ErrConflict) {
		writeJSON(w, http.StatusConflict, map[string]string{"error": conflict})
		return
	}
	if s.notFoundOr(w, err, op) {
		return
	}
	q, err := s.store.GetQuotation(r.Context(), id)
	if s.notFoundOr(w, err, "get quotation") {
		return
	}
	s.writeQuoteDetail(w, r, q)
}

// ---------- The shared link ----------

type publicQuoteItem struct {
	Kind     string  `json:"kind"`
	Label    string  `json:"label"`
	PaidTo   string  `json:"paidTo"`
	Note     string  `json:"note"`
	Currency string  `json:"currency"`
	Amount   float64 `json:"amount"`
	NPR      int64   `json:"npr"`
	Optional bool    `json:"optional"`
}

type publicQuote struct {
	Token       string             `json:"token"`
	Title       string             `json:"title"`
	University  string             `json:"university"`
	Intake      *string            `json:"intake"`
	Intro       string             `json:"intro"`
	Terms       string             `json:"terms"`
	Status      string             `json:"status"` // open, accepted, declined, expired, withdrawn
	ValidUntil  *string            `json:"validUntil"`
	RatesOn     *string            `json:"ratesOn"`
	Rates       map[string]float64 `json:"rates"`
	Items       []publicQuoteItem  `json:"items"`
	TotalNPR    *int64             `json:"totalNpr"`
	OptionalNPR *int64             `json:"optionalNpr"`
	Response    string             `json:"response"`
	SentAt      *time.Time         `json:"sentAt"`
}

func firstName(name string) string {
	f := strings.Fields(name)
	if len(f) == 0 {
		return ""
	}
	return f[0]
}

// toPublic keeps only what the lead may see. Expired and withdrawn quotes show no prices.
func toPublic(q store.Quotation) publicQuote {
	p := publicQuote{Token: q.Token, Title: q.Title, University: q.University, Intake: q.Intake, Status: "open",
		ValidUntil: q.ValidUntil, Response: q.Response, SentAt: q.SentAt, Items: []publicQuoteItem{}}
	switch {
	case q.Status == "revoked":
		p.Status = "withdrawn"
	case q.Status == "expired" || (q.ValidUntil != nil && *q.ValidUntil < nepalToday()):
		p.Status = "expired"
	case q.Status == "accepted" || q.Status == "declined":
		p.Status = q.Status
	}
	if p.Status == "withdrawn" || p.Status == "expired" {
		p.Response = ""
		return p
	}
	p.Intro, p.Terms, p.RatesOn, p.Rates = q.Intro, q.Terms, q.RatesOn, q.Rates
	p.TotalNPR, p.OptionalNPR = q.TotalNPR, q.OptionalNPR
	for _, it := range q.Items {
		x := publicQuoteItem{Kind: it.Kind, Label: it.Label, PaidTo: it.PaidTo, Note: it.Note, Currency: it.Currency, Optional: it.Optional}
		if it.Amount != nil {
			x.Amount = *it.Amount
			rate := 1.0
			if it.Currency != "NPR" {
				rate = q.Rates[it.Currency]
			}
			x.NPR = int64(math.Round(*it.Amount * rate))
		}
		p.Items = append(p.Items, x)
	}
	return p
}

func quoteHeaders(w http.ResponseWriter) {
	w.Header().Set("X-Robots-Tag", "noindex, nofollow")
	w.Header().Set("Referrer-Policy", "no-referrer")
}

func (s *Server) publicQuote(w http.ResponseWriter, r *http.Request) {
	quoteHeaders(w)
	ctx := r.Context()
	token := r.PathValue("token")
	if !quoteTokenRe.MatchString(token) {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "This quote link isn't valid."})
		return
	}
	q, err := s.store.QuotationByToken(ctx, token)
	if errors.Is(err, store.ErrNotFound) {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "This quote link isn't valid."})
		return
	}
	if err != nil {
		s.serverError(w, "quote by token", err)
		return
	}
	out, err := s.quotePage(r, q, false)
	if err != nil {
		s.serverError(w, "quote page", err)
		return
	}
	if st := out["quote"].(publicQuote).Status; st != "withdrawn" && st != "expired" {
		if err := s.store.RecordQuoteView(ctx, q.ID); err != nil {
			s.log.Error("record quote view", "err", err)
		}
	}
	writeJSON(w, http.StatusOK, out)
}

// previewQuotation shows staff exactly what the lead sees (drafts included,
// totals at today's rates) without counting a view.
func (s *Server) previewQuotation(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	q, err := s.store.GetQuotation(r.Context(), id)
	if s.notFoundOr(w, err, "get quotation") {
		return
	}
	if q.Status == "draft" {
		rates, _, err := s.rateMap(r)
		if err != nil {
			s.serverError(w, "list rates", err)
			return
		}
		total, optional, used, _ := quoteTotals(q.Items, rates)
		today := nepalToday()
		q.Rates, q.RatesOn, q.TotalNPR, q.OptionalNPR = used, &today, &total, &optional
		q.Status = "sent"
		if q.SentByName == "" {
			q.SentByName = currentUser(r).Name
		}
	}
	out, err := s.quotePage(r, q, true)
	if err != nil {
		s.serverError(w, "quote page", err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

// quotePage is what the quote link shows: the quote, the person's other open
// options, their first name and how to contact us.
func (s *Server) quotePage(r *http.Request, q store.Quotation, preview bool) (map[string]any, error) {
	ctx := r.Context()
	main := toPublic(q)
	others := []publicQuote{}
	if main.Status != "withdrawn" {
		list, err := s.store.OpenQuotesForPerson(ctx, q.PersonKey, q.ID)
		if err != nil {
			return nil, err
		}
		for _, o := range list {
			if o.Token != q.Token || q.Token == "" {
				others = append(others, toPublic(o))
			}
		}
	}
	var name string
	if enq, err := s.store.PersonEnquiries(ctx, q.PersonKey); err != nil {
		return nil, err
	} else if len(enq) > 0 {
		name = firstName(enq[0].Name)
	}
	contact := map[string]string{}
	if st, _, err := s.store.GetSettings(ctx); err == nil {
		contact["whatsapp"], contact["whatsappLink"], contact["phone"] = st.WhatsApp.Number, st.Social.WhatsApp, st.Company.Phone
	}
	return map[string]any{"quote": main, "others": others, "firstName": name,
		"counsellor": firstName(cmpOr(q.SentByName, q.CreatedByName)), "contact": contact, "preview": preview}, nil
}

func (s *Server) respondQuote(w http.ResponseWriter, r *http.Request) {
	quoteHeaders(w)
	token := r.PathValue("token")
	if !quoteTokenRe.MatchString(token) {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "This quote link isn't valid."})
		return
	}
	var req struct {
		Response string `json:"response"`
		Note     string `json:"note"`
		Website  string `json:"website"` // honeypot
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	if req.Website != "" {
		writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
		return
	}
	if !slices.Contains([]string{"accepted", "declined", "question"}, req.Response) {
		fieldErrors(w, map[string]string{"response": "Choose an answer."})
		return
	}
	req.Note = trimTo(req.Note, 1000)
	if req.Response == "question" && req.Note == "" {
		fieldErrors(w, map[string]string{"note": "Type your question."})
		return
	}
	if !s.quoteReplyLimiter.allow(token, time.Now()) {
		writeJSON(w, http.StatusTooManyRequests, map[string]string{"error": "You've already replied a few times. We'll be in touch soon."})
		return
	}
	q, err := s.store.QuotationByToken(r.Context(), token)
	if errors.Is(err, store.ErrNotFound) {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "This quote link isn't valid."})
		return
	}
	if err != nil {
		s.serverError(w, "quote by token", err)
		return
	}
	err = s.store.RespondQuotation(r.Context(), q.ID, req.Response, req.Note)
	if errors.Is(err, store.ErrConflict) {
		writeJSON(w, http.StatusConflict, map[string]string{"error": "This quote can no longer be answered. Please contact us for an updated one."})
		return
	}
	if err != nil {
		s.serverError(w, "respond quote", err)
		return
	}
	s.log.Info("quote reply", "quotation", q.ID, "response", req.Response)
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

// studentQuotes lists the signed-in student's live quotes, as the lead would see them.
func (s *Server) studentQuotes(w http.ResponseWriter, r *http.Request) {
	a := currentStudent(r)
	key, err := s.store.PersonKeyFor(r.Context(), a.Email, "")
	if err != nil {
		s.serverError(w, "student person key", err)
		return
	}
	out := []publicQuote{}
	if key != "" {
		list, err := s.store.QuotationsByPerson(r.Context(), key)
		if err != nil {
			s.serverError(w, "student quotes", err)
			return
		}
		for _, q := range list {
			if q.Status == "draft" || q.Status == "revoked" {
				continue
			}
			if p := toPublic(q); p.Status != "expired" {
				out = append(out, p)
			}
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": out})
}
