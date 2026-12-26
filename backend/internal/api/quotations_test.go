package api

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"

	"github.com/rraj78502/Kansas/backend/internal/store"
)

func TestQuoteTotals(t *testing.T) {
	f := func(v float64) *float64 { return &v }
	items := []store.QuoteItem{
		{Kind: "kansas", Currency: "NPR", Amount: f(50000)},
		{Kind: "third_party", Currency: "GBP", Amount: f(16500)},
		{Kind: "third_party", Currency: "GBP", Amount: f(100), Optional: true},
		{Kind: "third_party", Currency: "NPR", Amount: f(90000), Optional: true},
		{Kind: "discount", Currency: "NPR", Amount: f(5049)},
		{Kind: "third_party", Currency: "AUD", Amount: f(10)},
		{Kind: "third_party", Currency: "NPR", Amount: nil},
	}
	total, optional, used, missing := quoteTotals(items, map[string]float64{"GBP": 171.25, "USD": 140})
	// 50000 + 16500*171.25 - 5049 = 2,870,576.5 -> 2,870,600
	if total != 2870600 || optional != 107100 {
		t.Errorf("totals = %d, %d", total, optional)
	}
	if len(used) != 1 || used["GBP"] != 171.25 {
		t.Errorf("rates used = %v", used)
	}
	if len(missing) != 1 || missing[0] != "AUD" {
		t.Errorf("missing = %v", missing)
	}
	// A discount larger than everything does not go below zero.
	if total, _, _, _ := quoteTotals([]store.QuoteItem{{Kind: "discount", Currency: "NPR", Amount: f(10)}}, nil); total != 0 {
		t.Errorf("negative total = %d", total)
	}
}

func TestQuotations(t *testing.T) {
	st := testDB(t)
	ctx := context.Background()
	hash, _ := HashPassword("correct horse battery")
	if _, err := st.CreateUser(ctx, "admin@kansas.test", "Asha Admin", hash, adminRoleID(t, st), false); err != nil {
		t.Fatal(err)
	}
	for _, role := range []string{"Receptionist", "Counsellor"} {
		r, err := st.GetRoleByName(ctx, role)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := st.CreateUser(ctx, strings.ToLower(role)+"@kansas.test", "Ramesh "+role, hash, r.ID, false); err != nil {
			t.Fatal(err)
		}
	}
	srv := httptest.NewServer(New(st, Config{UploadDir: t.TempDir(), Mailer: &fakeMailer{}, PublicURL: "https://kansas.test"},
		slog.New(slog.NewTextHandler(io.Discard, nil))).Handler())
	defer srv.Close()
	login := func(email string) *client {
		jar, _ := cookiejar.New(nil)
		c := &client{t: t, base: srv.URL, http: &http.Client{Jar: jar}}
		if email != "" {
			if code, _ := c.call("POST", "/api/admin/auth/login", `{"email":"`+email+`","password":"correct horse battery"}`); code != 200 {
				t.Fatalf("login %s: %d", email, code)
			}
		}
		return c
	}
	pub, ac, rc, cc := login(""), login("admin@kansas.test"), login("receptionist@kansas.test"), login("counsellor@kansas.test")

	// A lead with an interest and a budget.
	if code, out := pub.call("POST", "/api/enquiries", `{"name":"Sita Rai","email":"sita@example.com","phone":"9841000000",
		"country":"UK","course":"IT","visaType":"Student Visa","source":"contact"}`); code != 201 {
		t.Fatalf("contact: %d %v", code, out)
	}
	_, list := ac.call("GET", "/api/admin/interests", "")
	interest := list["items"].([]any)[0].(map[string]any)
	iid := strconv.Itoa(int(interest["id"].(float64)))
	if code, out := ac.call("PATCH", "/api/admin/interests/"+iid, `{"budgetNpr":3000000,"university":"University of Leeds"}`); code != 200 {
		t.Fatalf("budget: %d %v", code, out)
	}

	// Permissions: receptionists can't quote; counsellors can read rates and templates but not change them.
	if code, _ := rc.call("GET", "/api/admin/quotations", ""); code != 403 {
		t.Fatalf("receptionist list: %d", code)
	}
	if code, _ := cc.call("GET", "/api/admin/quote-templates", ""); code != 200 {
		t.Fatalf("counsellor templates: %d", code)
	}
	if code, _ := cc.call("PUT", "/api/admin/exchange-rates", `{"rates":{"GBP":170}}`); code != 403 {
		t.Fatalf("counsellor rates: %d", code)
	}

	// The Student Visa service gets a price; starter templates exist, switched off.
	_, svc := ac.call("GET", "/api/admin/services", "")
	visa := svc["items"].([]any)[0].(map[string]any)
	if code, out := ac.call("PUT", "/api/admin/services/"+strconv.Itoa(int(visa["id"].(float64))),
		`{"name":"Student Visa","category":"visa","description":"","public":true,"active":true,"sort":1,"feeNpr":50000}`); code != 200 {
		t.Fatalf("service fee: %d %v", code, out)
	}
	_, tpls := cc.call("GET", "/api/admin/quote-templates", "")
	var ukID string
	for _, x := range tpls["items"].([]any) {
		if m := x.(map[string]any); m["name"] == "UK Master's" {
			ukID = strconv.Itoa(int(m["id"].(float64)))
		}
	}
	if ukID == "" || len(tpls["items"].([]any)) != 4 {
		t.Fatalf("templates: %v", tpls)
	}

	// A counsellor starts a quote from the template: the service fee and the interest's university are filled in.
	code, out := cc.call("POST", "/api/admin/quotations", `{"interestId":`+iid+`,"templateId":`+ukID+`}`)
	if code != 201 {
		t.Fatalf("create: %d %v", code, out)
	}
	qid := strconv.Itoa(int(out["quotation"].(map[string]any)["id"].(float64)))
	_, out = cc.call("GET", "/api/admin/quotations/"+qid, "")
	q := out["quotation"].(map[string]any)
	items := q["items"].([]any)
	if q["status"] != "draft" || q["university"] != "University of Leeds" || !strings.HasPrefix(q["title"].(string), "Option A: Student Visa") ||
		items[0].(map[string]any)["amount"] != 50000.0 || items[1].(map[string]any)["amount"] != nil {
		t.Fatalf("draft: %v", q)
	}

	// Sending needs every amount and every exchange rate.
	if code, out := cc.call("POST", "/api/admin/quotations/"+qid+"/send", `{}`); code != 400 || out["fields"].(map[string]any)["items.1"] == nil {
		t.Fatalf("send blank: %d %v", code, out)
	}
	draft := `{"title":"Option A: Leeds","university":"University of Leeds","intake":"2027-09","intro":"Hi","terms":"Estimates",
		"validUntil":"2099-01-31","items":[
		{"kind":"kansas","label":"Student Visa service","currency":"NPR","amount":50000},
		{"kind":"third_party","label":"Tuition","paidTo":"University","currency":"GBP","amount":16500},
		{"kind":"third_party","label":"Flight","paidTo":"Airline","currency":"NPR","amount":90000,"optional":true},
		{"kind":"discount","label":"Seminar discount","paidTo":"ignored","currency":"NPR","amount":5000}]}`
	if code, out := cc.call("PUT", "/api/admin/quotations/"+qid, draft); code != 200 {
		t.Fatalf("update: %d %v", code, out)
	}
	if code, out := cc.call("POST", "/api/admin/quotations/"+qid+"/send", `{}`); code != 400 || out["fields"].(map[string]any)["rates"] == nil {
		t.Fatalf("send without rate: %d %v", code, out)
	}
	if code, out := ac.call("PUT", "/api/admin/exchange-rates", `{"rates":{"GBP":170}}`); code != 200 {
		t.Fatalf("rates: %d %v", code, out)
	}
	code, out = cc.call("POST", "/api/admin/quotations/"+qid+"/send", `{}`)
	if code != 200 {
		t.Fatalf("send: %d %v", code, out)
	}
	q = out["quotation"].(map[string]any)
	token := q["token"].(string)
	// 50000 + 16500*170 - 5000 = 2,850,000
	if q["status"] != "sent" || q["totalNpr"] != 2850000.0 || q["optionalNpr"] != 90000.0 || len(token) != 43 {
		t.Fatalf("sent: %v", q)
	}
	if code, _ := cc.call("PUT", "/api/admin/quotations/"+qid, draft); code != 409 {
		t.Fatalf("edit after send: %d", code)
	}
	if in := mustInterest(t, st, int64(interest["id"].(float64))); in.Status != "quoted" {
		t.Fatalf("interest after send: %s", in.Status)
	}
	// Changing the rate later doesn't change a sent quote.
	ac.call("PUT", "/api/admin/exchange-rates", `{"rates":{"GBP":200}}`)

	// The lead's view: no private fields, the counsellor's first name, and it counts the view.
	code, out = pub.call("GET", "/api/quotes/"+token, "")
	if code != 200 {
		t.Fatalf("public: %d %v", code, out)
	}
	pq := out["quote"].(map[string]any)
	if out["firstName"] != "Sita" || out["counsellor"] != "Ramesh" || pq["totalNpr"] != 2850000.0 || pq["status"] != "open" {
		t.Fatalf("public quote: %v", out)
	}
	raw := pub.raw("GET", "/api/quotes/"+token)
	for _, secret := range []string{"sita@example.com", "9841000000", "3000000", "budget", "personKey", "responseNote", "createdBy"} {
		if strings.Contains(raw, secret) {
			t.Errorf("public quote leaks %q", secret)
		}
	}
	if tpq := pq["items"].([]any)[1].(map[string]any); tpq["npr"] != 2805000.0 {
		t.Errorf("tuition in NPR: %v", tpq)
	}
	// Staff preview the quote without counting a view.
	if code, out := cc.call("GET", "/api/admin/quotations/"+qid+"/preview", ""); code != 200 || out["preview"] != true ||
		out["quote"].(map[string]any)["totalNpr"] != 2850000.0 {
		t.Fatalf("preview: %d %v", code, out)
	}
	_, out = cc.call("GET", "/api/admin/quotations/"+qid, "")
	if q = out["quotation"].(map[string]any); q["status"] != "viewed" || q["viewCount"] != 2.0 {
		t.Fatalf("views: %v", q)
	}
	if code, _ := pub.call("GET", "/api/quotes/not-a-real-token-but-long-enough-to-match-xxxx", ""); code != 404 {
		t.Fatalf("bad token: %d", code)
	}

	// A second option: the lead sees both.
	code, out = cc.call("POST", "/api/admin/quotations", `{"interestId":`+iid+`}`)
	q2 := strconv.Itoa(int(out["quotation"].(map[string]any)["id"].(float64)))
	cc.call("PUT", "/api/admin/quotations/"+q2, `{"title":"Option B: cheaper","validUntil":"2099-01-31","items":[
		{"kind":"kansas","label":"Student Visa service","currency":"NPR","amount":40000}]}`)
	if code, out := cc.call("GET", "/api/admin/quotations/"+q2+"/preview", ""); code != 200 ||
		out["quote"].(map[string]any)["totalNpr"] != 40000.0 || len(out["others"].([]any)) != 1 {
		t.Fatalf("draft preview: %d %v", code, out)
	}
	if code, out := cc.call("POST", "/api/admin/quotations/"+q2+"/send", `{}`); code != 200 {
		t.Fatalf("send B: %d %v", code, out)
	}
	_, out = pub.call("GET", "/api/quotes/"+token, "")
	if others := out["others"].([]any); len(others) != 1 || others[0].(map[string]any)["title"] != "Option B: cheaper" {
		t.Fatalf("others: %v", out["others"])
	}

	// The lead accepts: a follow-up for today, and a reply waiting on the dashboard.
	if code, _ := pub.call("POST", "/api/quotes/"+token+"/respond", `{"response":"question"}`); code != 400 {
		t.Fatalf("empty question: %d", code)
	}
	if code, out := pub.call("POST", "/api/quotes/"+token+"/respond", `{"response":"accepted","note":"Let's go"}`); code != 200 {
		t.Fatalf("accept: %d %v", code, out)
	}
	if in := mustInterest(t, st, int64(interest["id"].(float64))); in.NextFollowUp == nil || *in.NextFollowUp != nepalToday() {
		t.Fatalf("follow-up after accept: %v", in.NextFollowUp)
	}
	_, stats := cc.call("GET", "/api/admin/quotations/stats", "")
	if stats["replies"] != 1.0 || stats["myReplies"] != 1.0 || stats["sent30"] != 2.0 {
		t.Fatalf("stats: %v", stats)
	}
	if _, out := cc.call("GET", "/api/admin/quotations?view=replies", ""); out["total"] != 1.0 {
		t.Fatalf("replies view: %v", out)
	}
	if code, _ := cc.call("POST", "/api/admin/quotations/"+qid+"/handled", `{}`); code != 200 {
		t.Fatalf("handled: %d", code)
	}

	// Revise: a new draft under the same link; once sent, the link shows it and the old one is superseded.
	code, out = cc.call("POST", "/api/admin/quotations/"+qid+"/revise", `{}`)
	if code != 201 {
		t.Fatalf("revise: %d %v", code, out)
	}
	rid := strconv.Itoa(int(out["quotation"].(map[string]any)["id"].(float64)))
	if rq, _ := st.GetQuotation(ctx, mustID(t, rid)); rq.ValidUntil == nil || *rq.ValidUntil <= nepalToday() {
		t.Fatalf("revision valid until: %v", rq.ValidUntil)
	}
	_, out = pub.call("GET", "/api/quotes/"+token, "")
	if out["quote"].(map[string]any)["title"] != "Option A: Leeds" {
		t.Fatalf("link shows draft: %v", out["quote"])
	}
	cc.call("PUT", "/api/admin/quotations/"+rid, strings.Replace(draft, "Option A: Leeds", "Option A: Leeds (updated)", 1))
	code, out = cc.call("POST", "/api/admin/quotations/"+rid+"/send", `{}`)
	if code != 200 || out["quotation"].(map[string]any)["token"] != token || out["quotation"].(map[string]any)["revision"] != 2.0 {
		t.Fatalf("send revision: %d %v", code, out)
	}
	_, out = pub.call("GET", "/api/quotes/"+token, "")
	if pq := out["quote"].(map[string]any); pq["title"] != "Option A: Leeds (updated)" || pq["totalNpr"] != 3345000.0 {
		t.Fatalf("revised link: %v", pq)
	}
	if old, _ := st.GetQuotation(ctx, mustID(t, qid)); old.Status != "superseded" {
		t.Fatalf("old revision: %s", old.Status)
	}

	// Withdrawn: the link shows no prices.
	if code, _ := cc.call("POST", "/api/admin/quotations/"+rid+"/revoke", `{}`); code != 200 {
		t.Fatalf("revoke: %d", code)
	}
	_, out = pub.call("GET", "/api/quotes/"+token, "")
	if pq := out["quote"].(map[string]any); pq["status"] != "withdrawn" || pq["totalNpr"] != nil || len(pq["items"].([]any)) != 0 {
		t.Fatalf("withdrawn: %v", pq)
	}
	if code, _ := pub.call("POST", "/api/quotes/"+token+"/respond", `{"response":"accepted"}`); code != 409 {
		t.Fatalf("reply to withdrawn: %d", code)
	}

	// The person view lists the quotes (current revisions only); deleting the person removes them.
	_, person := cc.call("GET", "/api/admin/enquiries/"+strconv.Itoa(int(interest["enquiryId"].(float64)))+"/person", "")
	if qs := person["quotations"].([]any); len(qs) != 2 {
		t.Fatalf("person quotes: %v", qs)
	}
	if code, _ := ac.call("DELETE", "/api/admin/enquiries/"+strconv.Itoa(int(interest["enquiryId"].(float64)))+"/person", ""); code != 200 {
		t.Fatalf("delete person: %d", code)
	}
	if _, err := st.GetQuotation(ctx, mustID(t, q2)); err != store.ErrNotFound {
		t.Fatalf("quote after delete person: %v", err)
	}

	// Drafts can be deleted; templates in use can't.
	if code, _ := ac.call("DELETE", "/api/admin/quote-templates/"+ukID, ""); code != 200 {
		t.Fatalf("delete unused template (quotes went with the person): %d", code)
	}
}

func mustID(t *testing.T, s string) int64 {
	t.Helper()
	n, err := strconv.ParseInt(s, 10, 64)
	if err != nil {
		t.Fatal(err)
	}
	return n
}

// raw returns a response body as text.
func (c *client) raw(method, path string) string {
	c.t.Helper()
	req, _ := http.NewRequest(method, c.base+path, nil)
	res, err := c.http.Do(req)
	if err != nil {
		c.t.Fatal(err)
	}
	defer res.Body.Close()
	b, _ := io.ReadAll(res.Body)
	return string(b)
}
