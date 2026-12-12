package content

import (
	"net/url"
	"regexp"
	"strings"
)

// Tools holds the figures behind the free visa tools. Staff keep them current
// in the admin panel; each set shows when it was last checked and where.
type Tools struct {
	UK    UKFunds `json:"uk"`
	AU    AUFunds `json:"au"`
	Rates Rates   `json:"rates"`
}

type UKFunds struct {
	LondonMonthly  int    `json:"londonMonthly"`  // GBP per month
	OutsideMonthly int    `json:"outsideMonthly"` // GBP per month
	MaxMonths      int    `json:"maxMonths"`
	HoldDays       int    `json:"holdDays"`
	SourceURL      string `json:"sourceUrl"`
	VerifiedOn     string `json:"verifiedOn"` // YYYY-MM-DD, empty = not yet checked
}

type AUFunds struct {
	Living     int    `json:"living"`  // AUD for 12 months, student
	Partner    int    `json:"partner"` // AUD for 12 months
	Child      int    `json:"child"`   // AUD for 12 months, each child
	SourceURL  string `json:"sourceUrl"`
	VerifiedOn string `json:"verifiedOn"`
}

// Rates converts to Nepali rupees. Zero means "not set" (no NPR shown).
type Rates struct {
	GBP  float64 `json:"gbp"`
	AUD  float64 `json:"aud"`
	AsOf string  `json:"asOf"`
}

// DefaultTools: UK figures checked on GOV.UK on 9 December 2026. The Australian
// figures come from secondary sources and are marked unverified until staff
// confirm them with the Department of Home Affairs.
func DefaultTools() Tools {
	return Tools{
		UK: UKFunds{LondonMonthly: 1570, OutsideMonthly: 1203, MaxMonths: 9, HoldDays: 28,
			SourceURL: "https://www.gov.uk/student-visa/money", VerifiedOn: "2026-12-09"},
		AU: AUFunds{Living: 29710, Partner: 10394, Child: 4449,
			SourceURL: "https://immi.homeaffairs.gov.au/visas/getting-a-visa/visa-listing/student-500"},
	}
}

var dateRe = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}$`)

func validSource(u string) bool {
	if u == "" {
		return true
	}
	p, err := url.Parse(u)
	return err == nil && p.Scheme == "https" && p.Host != ""
}

// Validate returns field errors keyed like "uk.londonMonthly".
func (t *Tools) Validate() map[string]string {
	t.UK.SourceURL, t.AU.SourceURL = strings.TrimSpace(t.UK.SourceURL), strings.TrimSpace(t.AU.SourceURL)
	e := map[string]string{}
	pos := func(key string, v, max int) {
		if v <= 0 || v > max {
			e[key] = "Enter a positive amount."
		}
	}
	pos("uk.londonMonthly", t.UK.LondonMonthly, 100000)
	pos("uk.outsideMonthly", t.UK.OutsideMonthly, 100000)
	if t.UK.MaxMonths < 1 || t.UK.MaxMonths > 24 {
		e["uk.maxMonths"] = "Between 1 and 24."
	}
	if t.UK.HoldDays < 1 || t.UK.HoldDays > 365 {
		e["uk.holdDays"] = "Between 1 and 365."
	}
	pos("au.living", t.AU.Living, 1000000)
	if t.AU.Partner < 0 || t.AU.Child < 0 {
		e["au.partner"] = "Amounts can't be negative."
	}
	for k, v := range map[string]string{"uk.sourceUrl": t.UK.SourceURL, "au.sourceUrl": t.AU.SourceURL} {
		if !validSource(v) {
			e[k] = "Use a full link starting with https://"
		}
	}
	for k, v := range map[string]string{"uk.verifiedOn": t.UK.VerifiedOn, "au.verifiedOn": t.AU.VerifiedOn, "rates.asOf": t.Rates.AsOf} {
		if v != "" && !dateRe.MatchString(v) {
			e[k] = "Use a date like 2026-12-09."
		}
	}
	if t.Rates.GBP < 0 || t.Rates.GBP > 10000 {
		e["rates.gbp"] = "Enter the rupee value of £1."
	}
	if t.Rates.AUD < 0 || t.Rates.AUD > 10000 {
		e["rates.aud"] = "Enter the rupee value of A$1."
	}
	return e
}

// AISettings controls the AI counsellor and interview practice.
type AISettings struct {
	ChatEnabled             bool `json:"chatEnabled"`
	ChatMaxMessages         int  `json:"chatMaxMessages"`     // per conversation
	ChatDailyPerVisitor     int  `json:"chatDailyPerVisitor"` // messages per day
	PracticeEnabled         bool `json:"practiceEnabled"`
	PracticeDailyPerStudent int  `json:"practiceDailyPerStudent"` // scored sessions per day
	DailyCallLimit          int  `json:"dailyCallLimit"`          // all AI calls per day, site-wide
	IELTSEnabled            bool `json:"ieltsEnabled"`            // AI feedback on IELTS writing and speaking
}

func DefaultAISettings() AISettings {
	return AISettings{ChatEnabled: true, ChatMaxMessages: 12, ChatDailyPerVisitor: 30,
		PracticeEnabled: true, PracticeDailyPerStudent: 3, DailyCallLimit: 500, IELTSEnabled: true}
}

func (a AISettings) Validate() map[string]string {
	e := map[string]string{}
	check := func(k string, v, lo, hi int) {
		if v < lo || v > hi {
			e[k] = "Out of range."
		}
	}
	check("chatMaxMessages", a.ChatMaxMessages, 1, 100)
	check("chatDailyPerVisitor", a.ChatDailyPerVisitor, 1, 1000)
	check("practiceDailyPerStudent", a.PracticeDailyPerStudent, 1, 100)
	check("dailyCallLimit", a.DailyCallLimit, 1, 100000)
	return e
}
