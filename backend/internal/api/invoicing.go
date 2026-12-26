package api

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/rraj78502/Kansas/backend/internal/notify"
	"github.com/rraj78502/Kansas/backend/internal/store"
)

// Partners and invoicing. See docs/plans/partners-invoicing.md.

// InvoicingSettings are printed on every invoice; edited by managers.
type InvoicingSettings struct {
	Prefix      string `json:"prefix"`      // e.g. KSC → KSC-2027-0001
	TaxNumber   string `json:"taxNumber"`   // PAN / VAT number as registered
	BankDetails string `json:"bankDetails"` // printed under the totals
	Footer      string `json:"footer"`
	DueDays     int    `json:"dueDays"` // default payment term
}

func (s *Server) invoicingSettings(ctx context.Context) InvoicingSettings {
	v := InvoicingSettings{Prefix: "KSC", DueDays: 30}
	if _, err := s.store.GetJSONSetting(ctx, "invoicing", &v); err != nil {
		s.log.Error("load invoicing settings", "err", err)
	}
	return v
}

func (s *Server) getInvoicingSettings(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	settings, _, err := s.store.GetSettings(ctx)
	if err != nil {
		s.serverError(w, "get settings", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"invoicing": s.invoicingSettings(ctx), "company": settings.Company})
}

var prefixRe = regexp.MustCompile(`^[A-Z0-9]{1,8}$`)

func (s *Server) saveInvoicingSettings(w http.ResponseWriter, r *http.Request) {
	var v InvoicingSettings
	if !decodeJSON(w, r, &v) {
		return
	}
	v.Prefix = strings.ToUpper(strings.TrimSpace(v.Prefix))
	v.TaxNumber, v.BankDetails, v.Footer = trimTo(v.TaxNumber, 40), trimTo(v.BankDetails, 1000), trimTo(v.Footer, 1000)
	errs := map[string]string{}
	if !prefixRe.MatchString(v.Prefix) {
		errs["prefix"] = "1 to 8 capital letters or digits."
	}
	if v.DueDays < 0 || v.DueDays > 365 {
		errs["dueDays"] = "Between 0 and 365 days."
	}
	if len(errs) > 0 {
		fieldErrors(w, errs)
		return
	}
	if err := s.store.SaveJSONSetting(r.Context(), "invoicing", v, currentUser(r).ID); err != nil {
		s.serverError(w, "save invoicing settings", err)
		return
	}
	s.getInvoicingSettings(w, r)
}

func canSeeMoney(r *http.Request) bool {
	u := currentUser(r)
	return u.Can("invoices.manage") || u.Can("partners.manage")
}

// ---------- Partners ----------

func (s *Server) listPartners(w http.ResponseWriter, r *http.Request) {
	list, err := s.store.ListPartners(r.Context(), r.URL.Query().Get("q"), r.URL.Query().Get("all") == "1")
	if err != nil {
		s.serverError(w, "list partners", err)
		return
	}
	if !canSeeMoney(r) {
		for i := range list {
			list[i].Outstanding = nil
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": list, "kinds": store.PartnerKinds, "stages": store.CommissionStages})
}

func (s *Server) getPartner(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	pt, err := s.store.GetPartner(r.Context(), id)
	if s.notFoundOr(w, err, "get partner") {
		return
	}
	out := map[string]any{"partner": pt, "kinds": store.PartnerKinds, "stages": store.CommissionStages}
	if canSeeMoney(r) {
		inv, _, err := s.store.ListInvoices(r.Context(), store.InvoiceFilter{PartnerID: id, Limit: 100})
		if err != nil {
			s.serverError(w, "partner invoices", err)
			return
		}
		out["invoices"] = inv
	} else {
		pt.Commissions, pt.Outstanding = nil, nil
		out["partner"] = pt
	}
	writeJSON(w, http.StatusOK, out)
}

func validWebsite(u string) bool {
	if u == "" {
		return true
	}
	p, err := url.Parse(u)
	return err == nil && (p.Scheme == "https" || p.Scheme == "http") && p.Host != ""
}

func (s *Server) savePartner(w http.ResponseWriter, r *http.Request) {
	var pt store.Partner
	if !decodeJSON(w, r, &pt) {
		return
	}
	if r.Method == http.MethodPut {
		id, ok := pathID(w, r)
		if !ok {
			return
		}
		pt.ID = id
	} else {
		pt.ID = 0
	}
	pt.Name, pt.Country, pt.City, pt.Website = trimTo(pt.Name, 150), trimTo(pt.Country, 60), trimTo(pt.City, 60), trimTo(pt.Website, 300)
	pt.BillingAddress, pt.Notes = trimTo(pt.BillingAddress, 600), trimTo(pt.Notes, 4000)
	errs := map[string]string{}
	if len([]rune(pt.Name)) < 2 {
		errs["name"] = "Enter the partner's name."
	}
	if !slices.Contains(store.PartnerKinds, pt.Kind) {
		errs["kind"] = "Choose a kind."
	}
	if !validWebsite(pt.Website) {
		errs["website"] = "Use a full address starting with https://."
	}
	if !validDay(pt.AgreementStart) {
		errs["agreementStart"] = "Use a valid date."
	}
	if !validDay(pt.AgreementEnd) {
		errs["agreementEnd"] = "Use a valid date."
	} else if pt.AgreementStart != nil && pt.AgreementEnd != nil && *pt.AgreementStart != "" && *pt.AgreementEnd != "" && *pt.AgreementEnd < *pt.AgreementStart {
		errs["agreementEnd"] = "The agreement ends before it starts."
	}
	if len(pt.Contacts) > 20 {
		errs["contacts"] = "At most 20 contacts."
	}
	clean := []store.PartnerContact{}
	for i, c := range pt.Contacts {
		c.Name, c.Role, c.Email, c.Phone = trimTo(c.Name, 100), trimTo(c.Role, 100), trimTo(c.Email, 254), trimTo(c.Phone, 40)
		if c.Name == "" && c.Email == "" && c.Phone == "" {
			continue
		}
		if c.Name == "" {
			errs[fmt.Sprintf("contacts.%d", i)] = "Each contact needs a name."
		} else if c.Email != "" && !validEmail(c.Email) {
			errs[fmt.Sprintf("contacts.%d", i)] = "Check the email address of " + c.Name + "."
		}
		clean = append(clean, c)
	}
	pt.Contacts = clean
	if len(errs) > 0 {
		fieldErrors(w, errs)
		return
	}
	if err := s.store.SavePartner(r.Context(), &pt); err != nil {
		if errors.Is(err, store.ErrConflict) {
			fieldErrors(w, map[string]string{"name": "A partner with this name already exists."})
			return
		}
		if s.notFoundOr(w, err, "save partner") {
			return
		}
	}
	out, err := s.store.GetPartner(r.Context(), pt.ID)
	if s.notFoundOr(w, err, "get partner") {
		return
	}
	writeJSON(w, map[bool]int{true: http.StatusCreated, false: http.StatusOK}[r.Method == http.MethodPost], out)
}

func (s *Server) savePartnerCommission(w http.ResponseWriter, r *http.Request) {
	pid, ok := pathID(w, r)
	if !ok {
		return
	}
	var c store.PartnerCommission
	if !decodeJSON(w, r, &c) {
		return
	}
	c.PartnerID, c.ID = pid, 0
	if r.Method == http.MethodPut {
		cid, err := strconv.ParseInt(r.PathValue("cid"), 10, 64)
		if err != nil {
			http.NotFound(w, r)
			return
		}
		c.ID = cid
	}
	c.Label, c.Notes, c.Currency = trimTo(c.Label, 120), trimTo(c.Notes, 1000), strings.ToUpper(strings.TrimSpace(c.Currency))
	errs := map[string]string{}
	if c.Label == "" {
		errs["label"] = "Name this commission, e.g. “Undergraduate, first year”."
	}
	if c.Basis != "gross" && c.Basis != "net" {
		errs["basis"] = "Choose gross or net."
	}
	switch c.Kind {
	case "percent":
		if c.Rate <= 0 || c.Rate > 100 {
			errs["rate"] = "A percentage between 0 and 100."
		}
		c.Currency = ""
	case "fixed":
		if c.Rate <= 0 || c.Rate > 10_000_000 {
			errs["rate"] = "Enter the amount."
		}
		if !currencyRe.MatchString(c.Currency) {
			errs["currency"] = "Three-letter currency, e.g. GBP."
		}
	default:
		errs["kind"] = "Choose percent or fixed amount."
	}
	if !slices.Contains(store.CommissionStages, c.TriggerStage) {
		errs["triggerStage"] = "Choose when it can be claimed."
	}
	if c.ServiceID != nil && *c.ServiceID == 0 {
		c.ServiceID = nil
	}
	if len(errs) > 0 {
		fieldErrors(w, errs)
		return
	}
	c.Rate = store.Round2(c.Rate)
	err := s.store.SavePartnerCommission(r.Context(), &c)
	var fe *store.FieldError
	if errors.As(err, &fe) {
		fieldErrors(w, map[string]string{fe.Field: fe.Msg})
		return
	}
	if s.notFoundOr(w, err, "save commission") {
		return
	}
	writeJSON(w, http.StatusOK, c)
}

func (s *Server) deletePartnerCommission(w http.ResponseWriter, r *http.Request) {
	pid, ok := pathID(w, r)
	if !ok {
		return
	}
	cid, err := strconv.ParseInt(r.PathValue("cid"), 10, 64)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	if s.notFoundOr(w, s.store.DeletePartnerCommission(r.Context(), pid, cid), "delete commission") {
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// ---------- Application money ----------

func (s *Server) applicationMoney(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	m, err := s.store.ApplicationMoney(r.Context(), id)
	if s.notFoundOr(w, err, "application money") {
		return
	}
	money := canSeeMoney(r)
	if !money {
		m.Commissions, m.Invoices = nil, nil
	}
	writeJSON(w, http.StatusOK, map[string]any{"money": m, "canInvoice": currentUser(r).Can("invoices.manage"), "seeCommission": money})
}

func (s *Server) updateApplicationMoney(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	var req struct {
		PartnerID       *int64   `json:"partnerId"`
		TuitionFee      *float64 `json:"tuitionFee"`
		ClearFee        bool     `json:"clearFee"`
		TuitionCurrency *string  `json:"tuitionCurrency"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	errs := map[string]string{}
	if req.TuitionFee != nil && (*req.TuitionFee < 0 || *req.TuitionFee > 10_000_000) {
		errs["tuitionFee"] = "Enter the yearly tuition fee."
	}
	if req.TuitionCurrency != nil {
		c := strings.ToUpper(strings.TrimSpace(*req.TuitionCurrency))
		req.TuitionCurrency = &c
		if c != "" && !currencyRe.MatchString(c) {
			errs["tuitionCurrency"] = "Three-letter currency, e.g. GBP."
		}
	}
	if len(errs) > 0 {
		fieldErrors(w, errs)
		return
	}
	err := s.store.UpdateApplicationMoney(r.Context(), id, store.AppMoneyUpdate{PartnerID: req.PartnerID, TuitionFee: req.TuitionFee, ClearFee: req.ClearFee,
		TuitionCurrency: req.TuitionCurrency}, currentUser(r).ID)
	var fe *store.FieldError
	if errors.As(err, &fe) {
		fieldErrors(w, map[string]string{fe.Field: fe.Msg})
		return
	}
	if s.notFoundOr(w, err, "update application money") {
		return
	}
	s.applicationMoney(w, r)
}

func (s *Server) addInvoiceSchedule(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	var sc store.InvoiceSchedule
	if !decodeJSON(w, r, &sc) {
		return
	}
	sc.ApplicationID = id
	sc.Description, sc.Currency = trimTo(sc.Description, 200), strings.ToUpper(strings.TrimSpace(sc.Currency))
	errs := map[string]string{}
	if sc.Description == "" {
		errs["description"] = "What is this payment for?"
	}
	if sc.Amount <= 0 || sc.Amount > 100_000_000 {
		errs["amount"] = "Enter the amount."
	}
	if !currencyRe.MatchString(sc.Currency) {
		errs["currency"] = "Three-letter currency, e.g. NPR."
	}
	if sc.DueStage != "" && !slices.Contains(store.StagePath, sc.DueStage) {
		errs["dueStage"] = "Choose a stage."
	}
	if !validDay(sc.DueOn) {
		errs["dueOn"] = "Use a valid date."
	}
	if sc.DueStage == "" && (sc.DueOn == nil || *sc.DueOn == "") {
		errs["dueStage"] = "Choose a stage or a date."
	}
	if len(errs) > 0 {
		fieldErrors(w, errs)
		return
	}
	sc.Amount = store.Round2(sc.Amount)
	if s.notFoundOr(w, s.store.AddInvoiceSchedule(r.Context(), &sc, currentUser(r).ID), "add schedule") {
		return
	}
	writeJSON(w, http.StatusCreated, sc)
}

func (s *Server) deleteInvoiceSchedule(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	sid, err := strconv.ParseInt(r.PathValue("sid"), 10, 64)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	if err := s.store.DeleteInvoiceSchedule(r.Context(), id, sid); err != nil {
		if errors.Is(err, store.ErrConflict) {
			writeJSON(w, http.StatusConflict, map[string]string{"error": "This payment is already invoiced, or doesn't exist."})
			return
		}
		s.serverError(w, "delete schedule", err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// ---------- Invoices ----------

func (s *Server) listInvoices(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	pageNum, size, offset := page(r)
	f := store.InvoiceFilter{Status: q.Get("status"), Kind: q.Get("kind"), Query: q.Get("q"), Limit: size, Offset: offset}
	f.PartnerID, _ = strconv.ParseInt(q.Get("partner"), 10, 64)
	items, total, err := s.store.ListInvoices(r.Context(), f)
	if err != nil {
		s.serverError(w, "list invoices", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items, "total": total, "page": pageNum, "pageSize": size})
}

func (s *Server) invoiceStats(w http.ResponseWriter, r *http.Request) {
	st, err := s.store.InvoiceStats(r.Context())
	if err != nil {
		s.serverError(w, "invoice stats", err)
		return
	}
	due, err := s.store.InvoicesDue(r.Context())
	if err != nil {
		s.serverError(w, "invoices due", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"stats": st, "due": due})
}

func (s *Server) getInvoice(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	ctx := r.Context()
	inv, err := s.store.GetInvoice(ctx, id)
	if s.notFoundOr(w, err, "get invoice") {
		return
	}
	events, err := s.store.InvoiceEvents(ctx, id)
	if err != nil {
		s.serverError(w, "invoice events", err)
		return
	}
	settings, _, err := s.store.GetSettings(ctx)
	if err != nil {
		s.serverError(w, "get settings", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"invoice": inv, "events": events, "invoicing": s.invoicingSettings(ctx), "company": settings.Company,
		"canEmail": s.mailer != nil && s.mailer.Configured()})
}

type invoiceRequest struct {
	Kind          string              `json:"kind"`
	PartnerID     *int64              `json:"partnerId"`
	ApplicationID *int64              `json:"applicationId"`
	EnquiryID     *int64              `json:"enquiryId"`
	CommissionID  *int64              `json:"commissionId"`
	ScheduleIDs   []int64             `json:"scheduleIds"`
	BillTo        string              `json:"billTo"`
	Currency      string              `json:"currency"`
	DueDate       *string             `json:"dueDate"`
	TaxLabel      string              `json:"taxLabel"`
	TaxPercent    float64             `json:"taxPercent"`
	Discount      float64             `json:"discount"`
	Notes         string              `json:"notes"`
	InternalNote  string              `json:"internalNote"`
	Items         []store.InvoiceItem `json:"items"`
}

func (s *Server) invoiceFromRequest(ctx context.Context, req invoiceRequest) (store.Invoice, map[string]string, error) {
	errs := map[string]string{}
	inv := store.Invoice{Kind: req.Kind, PartnerID: req.PartnerID, ApplicationID: req.ApplicationID, CommissionID: req.CommissionID,
		BillTo: trimTo(req.BillTo, 600), Currency: strings.ToUpper(strings.TrimSpace(req.Currency)), DueDate: req.DueDate,
		TaxLabel: trimTo(req.TaxLabel, 30), TaxPercent: store.Round2(req.TaxPercent), Discount: req.Discount,
		Notes: trimTo(req.Notes, 2000), InternalNote: trimTo(req.InternalNote, 2000)}
	for _, p := range []**int64{&inv.PartnerID, &inv.ApplicationID, &inv.CommissionID} {
		if *p != nil && **p == 0 {
			*p = nil
		}
	}
	switch inv.Kind {
	case "commission":
		if inv.PartnerID == nil {
			errs["partnerId"] = "Choose the partner to invoice."
		}
	case "client":
		inv.PartnerID, inv.CommissionID = nil, nil
		if req.EnquiryID != nil && *req.EnquiryID > 0 && inv.ApplicationID == nil {
			key, _, err := s.store.PersonKeyForEnquiry(ctx, *req.EnquiryID)
			if errors.Is(err, store.ErrNotFound) {
				errs["enquiryId"] = "Unknown student."
			} else if err != nil {
				return inv, nil, err
			}
			inv.PersonKey = key
		}
		if inv.ApplicationID == nil && inv.PersonKey == "" {
			errs["applicationId"] = "Choose the student (from an application or enquiry)."
		}
	default:
		errs["kind"] = "Choose commission or client invoice."
	}
	if !currencyRe.MatchString(inv.Currency) {
		errs["currency"] = "Three-letter currency, e.g. NPR."
	}
	if !validDay(inv.DueDate) {
		errs["dueDate"] = "Use a valid date."
	}
	if inv.TaxPercent < 0 || inv.TaxPercent > 50 {
		errs["taxPercent"] = "Between 0 and 50."
	}
	if inv.TaxPercent > 0 && inv.TaxLabel == "" {
		errs["taxLabel"] = "Name the tax, e.g. VAT."
	}
	if inv.Discount < 0 {
		errs["discount"] = "A discount can't be negative."
	}
	if len(req.Items) > 30 {
		errs["items"] = "At most 30 lines."
	}
	for k, it := range req.Items {
		it.Description = trimTo(it.Description, 300)
		if it.Description == "" && it.UnitAmount == 0 {
			continue
		}
		if it.Quantity == 0 {
			it.Quantity = 1
		}
		if it.Description == "" || it.Quantity <= 0 || it.Quantity > 10000 || it.UnitAmount < 0 || it.UnitAmount > 100_000_000 {
			errs[fmt.Sprintf("items.%d", k)] = "Each line needs a description, a quantity and an amount."
		}
		inv.Items = append(inv.Items, it)
	}
	if len(inv.Items) == 0 && errs["items"] == "" {
		errs["items"] = "Add at least one line."
	}
	return inv, errs, nil
}

func (s *Server) saveInvoiceErr(w http.ResponseWriter, err error) bool {
	var fe *store.FieldError
	switch {
	case err == nil:
		return false
	case errors.As(err, &fe):
		fieldErrors(w, map[string]string{fe.Field: fe.Msg})
	case errors.Is(err, store.ErrConflict):
		writeJSON(w, http.StatusConflict, map[string]string{"error": "Only drafts can be changed. Void it and make a new one instead."})
	default:
		return s.notFoundOr(w, err, "save invoice")
	}
	return true
}

func (s *Server) createInvoice(w http.ResponseWriter, r *http.Request) {
	var req invoiceRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	inv, errs, err := s.invoiceFromRequest(r.Context(), req)
	if err != nil {
		s.serverError(w, "invoice", err)
		return
	}
	if len(errs) > 0 {
		fieldErrors(w, errs)
		return
	}
	if s.saveInvoiceErr(w, s.store.SaveDraftInvoice(r.Context(), &inv, req.ScheduleIDs, currentUser(r).ID)) {
		return
	}
	out, err := s.store.GetInvoice(r.Context(), inv.ID)
	if s.notFoundOr(w, err, "get invoice") {
		return
	}
	writeJSON(w, http.StatusCreated, out)
}

func (s *Server) updateInvoice(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	var req invoiceRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	inv, errs, err := s.invoiceFromRequest(r.Context(), req)
	if err != nil {
		s.serverError(w, "invoice", err)
		return
	}
	if len(errs) > 0 {
		fieldErrors(w, errs)
		return
	}
	inv.ID = id
	if old, err := s.store.GetInvoice(r.Context(), id); err == nil && inv.PersonKey == "" && inv.ApplicationID == nil {
		inv.PersonKey = old.PersonKey
	}
	if s.saveInvoiceErr(w, s.store.SaveDraftInvoice(r.Context(), &inv, req.ScheduleIDs, currentUser(r).ID)) {
		return
	}
	s.getInvoice(w, r)
}

func (s *Server) deleteInvoice(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	if err := s.store.DeleteDraftInvoice(r.Context(), id); err != nil {
		if errors.Is(err, store.ErrConflict) {
			writeJSON(w, http.StatusConflict, map[string]string{"error": "Only drafts can be deleted. Void an issued invoice instead."})
			return
		}
		s.serverError(w, "delete invoice", err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// draftFromDue makes a prefilled draft from a "ready to invoice" line.
func (s *Server) draftFromDue(w http.ResponseWriter, r *http.Request) {
	var req struct {
		ApplicationID int64  `json:"applicationId"`
		CommissionID  *int64 `json:"commissionId"`
		ScheduleID    *int64 `json:"scheduleId"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	ctx := r.Context()
	due, err := s.store.InvoicesDue(ctx)
	if err != nil {
		s.serverError(w, "invoices due", err)
		return
	}
	var d *store.DueItem
	for i := range due {
		x := due[i]
		if x.ApplicationID == req.ApplicationID && (req.CommissionID != nil && x.CommissionID != nil && *x.CommissionID == *req.CommissionID ||
			req.ScheduleID != nil && x.ScheduleID != nil && *x.ScheduleID == *req.ScheduleID) {
			d = &x
			break
		}
	}
	if d == nil {
		writeJSON(w, http.StatusConflict, map[string]string{"error": "This is no longer waiting to be invoiced."})
		return
	}
	app, err := s.store.GetApplication(ctx, d.ApplicationID)
	if s.notFoundOr(w, err, "get application") {
		return
	}
	settings := s.invoicingSettings(ctx)
	due30 := time.Now().In(nepal).AddDate(0, 0, settings.DueDays).Format("2006-01-02")
	inv := store.Invoice{Currency: d.Currency, DueDate: &due30, ApplicationID: &d.ApplicationID}
	amount := 0.0
	if d.Amount != nil {
		amount = *d.Amount
	}
	if inv.Currency == "" {
		inv.Currency = "NPR"
	}
	if d.Kind == "commission" {
		pt, err := s.store.GetPartner(ctx, *d.PartnerID)
		if s.notFoundOr(w, err, "get partner") {
			return
		}
		inv.Kind, inv.PartnerID, inv.CommissionID = "commission", d.PartnerID, d.CommissionID
		inv.BillTo = strings.TrimSpace(pt.BillingAddress)
		if !strings.HasPrefix(strings.ToLower(inv.BillTo), strings.ToLower(pt.Name)) {
			inv.BillTo = strings.TrimSpace(pt.Name + "\n" + inv.BillTo)
		}
		desc := fmt.Sprintf("Commission: %s, %s", d.PersonName, d.Description)
		if app.Course != "" {
			desc += ", " + app.Course
		}
		if app.Intake != nil {
			desc += ", intake " + *app.Intake
		}
		inv.Items = []store.InvoiceItem{{Description: desc, Quantity: 1, UnitAmount: amount}}
		if d.Amount == nil {
			inv.InternalNote = "The tuition fee isn't entered on the application, so the commission amount is empty."
		}
	} else {
		inv.Kind, inv.BillTo = "client", d.PersonName
		inv.Items = []store.InvoiceItem{{Description: d.Description, Quantity: 1, UnitAmount: amount}}
	}
	var schedules []int64
	if d.ScheduleID != nil {
		schedules = []int64{*d.ScheduleID}
	}
	if s.saveInvoiceErr(w, s.store.SaveDraftInvoice(ctx, &inv, schedules, currentUser(r).ID)) {
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"id": inv.ID})
}

func (s *Server) issueInvoice(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	var req struct {
		IssueDate string `json:"issueDate"`
		DueDate   string `json:"dueDate"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	if req.IssueDate == "" {
		req.IssueDate = nepalDay(time.Now())
	}
	errs := map[string]string{}
	if !dayRe.MatchString(req.IssueDate) {
		errs["issueDate"] = "Use a valid date."
	}
	if req.DueDate != "" && (!dayRe.MatchString(req.DueDate) || req.DueDate < req.IssueDate) {
		errs["dueDate"] = "The due date must be on or after the issue date."
	}
	if len(errs) > 0 {
		fieldErrors(w, errs)
		return
	}
	_, err := s.store.IssueInvoice(r.Context(), id, s.invoicingSettings(r.Context()).Prefix, req.IssueDate, req.DueDate, currentUser(r).ID)
	if errors.Is(err, store.ErrConflict) {
		writeJSON(w, http.StatusConflict, map[string]string{"error": "This invoice is already issued."})
		return
	}
	if s.saveInvoiceErr(w, err) {
		return
	}
	s.getInvoice(w, r)
}

func (s *Server) addInvoicePayment(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	var p store.InvoicePayment
	if !decodeJSON(w, r, &p) {
		return
	}
	p.Reference, p.Amount = trimTo(p.Reference, 120), store.Round2(p.Amount)
	errs := map[string]string{}
	if p.Amount <= 0 {
		errs["amount"] = "Enter the amount received."
	}
	if !dayRe.MatchString(p.PaidOn) || p.PaidOn > nepalDay(time.Now()) {
		errs["paidOn"] = "When was it received?"
	}
	if !slices.Contains(store.PaymentMethods, p.Method) {
		errs["method"] = "Choose how it was paid."
	}
	if len(errs) > 0 {
		fieldErrors(w, errs)
		return
	}
	err := s.store.AddInvoicePayment(r.Context(), id, &p, currentUser(r).ID)
	if errors.Is(err, store.ErrConflict) {
		writeJSON(w, http.StatusConflict, map[string]string{"error": "Payments go on issued invoices that aren't paid or void."})
		return
	}
	if s.saveInvoiceErr(w, err) {
		return
	}
	s.getInvoice(w, r)
}

func (s *Server) deleteInvoicePayment(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	pid, err := strconv.ParseInt(r.PathValue("pid"), 10, 64)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	if s.notFoundOr(w, s.store.DeleteInvoicePayment(r.Context(), id, pid, currentUser(r).ID), "delete payment") {
		return
	}
	s.getInvoice(w, r)
}

func (s *Server) voidInvoice(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	var req struct {
		Reason string `json:"reason"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	req.Reason = trimTo(req.Reason, 300)
	if len([]rune(req.Reason)) < 5 {
		fieldErrors(w, map[string]string{"reason": "Say why it is cancelled (kept on record)."})
		return
	}
	if err := s.store.VoidInvoice(r.Context(), id, req.Reason, currentUser(r).ID); err != nil {
		if errors.Is(err, store.ErrConflict) {
			writeJSON(w, http.StatusConflict, map[string]string{"error": "Only issued invoices with no payments can be voided. Remove the payments first."})
			return
		}
		s.serverError(w, "void invoice", err)
		return
	}
	s.getInvoice(w, r)
}

func money2(cur string, n float64) string {
	s := strconv.FormatFloat(n, 'f', 2, 64)
	intPart, frac := s[:len(s)-3], s[len(s)-3:]
	neg := strings.HasPrefix(intPart, "-")
	intPart = strings.TrimPrefix(intPart, "-")
	var b strings.Builder
	for i, c := range intPart {
		if i > 0 && (len(intPart)-i)%3 == 0 {
			b.WriteByte(',')
		}
		b.WriteRune(c)
	}
	if neg {
		return cur + " -" + b.String() + frac
	}
	return cur + " " + b.String() + frac
}

// emailInvoice sends the invoice as a plain-text email to the given address,
// or the partner's billing contact / the student's email.
func (s *Server) emailInvoice(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	if s.mailer == nil || !s.mailer.Configured() {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "Email isn't set up yet. Print the invoice or save it as PDF instead."})
		return
	}
	var req struct {
		To string `json:"to"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	ctx := r.Context()
	inv, err := s.store.GetInvoice(ctx, id)
	if s.notFoundOr(w, err, "get invoice") {
		return
	}
	if inv.Number == nil || inv.Status == "void" {
		writeJSON(w, http.StatusConflict, map[string]string{"error": "Issue the invoice before emailing it."})
		return
	}
	to := strings.TrimSpace(req.To)
	if to == "" {
		if inv.Kind == "commission" && inv.PartnerID != nil {
			if pt, err := s.store.GetPartner(ctx, *inv.PartnerID); err == nil {
				for _, c := range pt.Contacts {
					if c.Email != "" && (to == "" || c.IsBilling) {
						to = c.Email
					}
				}
			}
		} else if inv.PersonKey != "" {
			to, _ = s.store.PersonEmail(ctx, inv.PersonKey)
		}
	}
	if !validEmail(to) {
		fieldErrors(w, map[string]string{"to": "Enter the email address to send it to."})
		return
	}
	settings, _, err := s.store.GetSettings(ctx)
	if err != nil {
		s.serverError(w, "get settings", err)
		return
	}
	is := s.invoicingSettings(ctx)
	var b strings.Builder
	fmt.Fprintf(&b, "Invoice %s from %s\n", *inv.Number, settings.Company.Name)
	if is.TaxNumber != "" {
		fmt.Fprintf(&b, "PAN/VAT: %s\n", is.TaxNumber)
	}
	fmt.Fprintf(&b, "\nBill to:\n%s\n\nIssued: %s\nDue: %s\n\n", inv.BillTo, *inv.IssueDate, deref(inv.DueDate))
	for _, it := range inv.Items {
		fmt.Fprintf(&b, "- %s: %s\n", it.Description, money2(inv.Currency, it.Amount))
	}
	if inv.Discount > 0 {
		fmt.Fprintf(&b, "Discount: -%s\n", money2(inv.Currency, inv.Discount))
	}
	if inv.Tax > 0 {
		fmt.Fprintf(&b, "%s (%.2f%%): %s\n", inv.TaxLabel, inv.TaxPercent, money2(inv.Currency, inv.Tax))
	}
	fmt.Fprintf(&b, "\nTotal: %s\n", money2(inv.Currency, inv.Total))
	if inv.Paid > 0 {
		fmt.Fprintf(&b, "Paid: %s\nStill to pay: %s\n", money2(inv.Currency, inv.Paid), money2(inv.Currency, inv.Total-inv.Paid))
	}
	if inv.Notes != "" {
		fmt.Fprintf(&b, "\n%s\n", inv.Notes)
	}
	if is.BankDetails != "" {
		fmt.Fprintf(&b, "\nPayment details:\n%s\n", is.BankDetails)
	}
	fmt.Fprintf(&b, "\n%s\n%s\n%s\n", settings.Company.Name, settings.Company.Address, settings.Company.Email)
	if err := s.mailer.Send(ctx, notify.Message{To: []string{to}, Subject: "Invoice " + *inv.Number + " from " + settings.Company.Name, Body: b.String()}); err != nil {
		s.log.Error("email invoice", "err", err)
		writeJSON(w, http.StatusBadGateway, map[string]string{"error": "The email couldn't be sent. Try again later."})
		return
	}
	if err := s.store.MarkInvoiceEmailed(ctx, id, currentUser(r).ID, to); err != nil {
		s.log.Error("mark invoice emailed", "err", err)
	}
	s.getInvoice(w, r)
}

// invoiceDigest emails Managers, once a day in the morning, overdue invoices and
// what is ready to invoice.
func (s *Server) invoiceDigest(ctx context.Context, now time.Time) {
	if s.mailer == nil || !s.mailer.Configured() {
		return
	}
	if h := now.In(nepal).Hour(); h < 8 || h >= 14 {
		return
	}
	today := now.In(nepal).Format("2006-01-02")
	var last string
	if _, err := s.store.GetJSONSetting(ctx, "invoice_digest_on", &last); err != nil || last == today {
		return
	}
	st, err := s.store.InvoiceStats(ctx)
	if err != nil {
		s.log.Error("invoice digest stats", "err", err)
		return
	}
	due, err := s.store.InvoicesDue(ctx)
	if err != nil {
		s.log.Error("invoice digest due", "err", err)
		return
	}
	if st.OverdueN == 0 && len(due) == 0 {
		return
	}
	to, err := s.store.RefusalRecipients(ctx, 0) // Managers and full admins
	if err != nil || len(to) == 0 {
		return
	}
	var b strings.Builder
	b.WriteString("Good morning,\n\n")
	if st.OverdueN > 0 {
		fmt.Fprintf(&b, "%d invoices are overdue:", st.OverdueN)
		for _, o := range st.Overdue {
			fmt.Fprintf(&b, " %s", money2(o.Currency, o.Amount))
		}
		b.WriteString("\n")
	}
	if len(due) > 0 {
		fmt.Fprintf(&b, "%d commissions or planned payments are ready to invoice.\n", len(due))
	}
	fmt.Fprintf(&b, "\nOpen invoices: %s/admin/invoices\n", strings.TrimRight(s.cfg.PublicURL, "/"))
	if err := s.mailer.Send(ctx, notify.Message{To: to, Subject: "Invoices: overdue and ready to invoice", Body: b.String()}); err != nil {
		s.log.Error("send invoice digest", "err", err)
		return
	}
	if err := s.store.SaveJSONSetting(ctx, "invoice_digest_on", today, 0); err != nil {
		s.log.Error("save invoice digest date", "err", err)
	}
}
