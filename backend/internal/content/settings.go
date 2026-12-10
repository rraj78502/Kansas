// Package content defines the editable website settings and their defaults.
package content

import (
	"fmt"
	"net/url"
	"regexp"
	"strings"
	"unicode/utf8"
)

// Settings is everything about the company that admins can edit. It is
// stored as one JSON document; fields missing from the stored copy take
// their default values.
type Settings struct {
	Company       Company       `json:"company"`
	Social        Social        `json:"social"`
	Payments      []string      `json:"payments"`
	Home          Home          `json:"home"`
	About         About         `json:"about"`
	Notifications Notifications `json:"notifications"`
	WhatsApp      WhatsApp      `json:"whatsapp"`
}

// WhatsApp is the floating chat button.
type WhatsApp struct {
	// Number in international form, digits only after normalising, e.g.
	// 9779812345678. Empty hides the button.
	Number  string `json:"number"`
	Message string `json:"message"` // pre-filled chat text
}

// Stat is one number in the homepage counter row, e.g. 500+ Students Counselled.
type Stat struct {
	Value  int    `json:"value"`
	Suffix string `json:"suffix"`
	Label  string `json:"label"`
}

type Company struct {
	Name          string `json:"name"`
	LegalName     string `json:"legalName"`
	ShortName     string `json:"shortName"`
	Tagline       string `json:"tagline"`
	Email         string `json:"email"`
	Phone         string `json:"phone"`
	Address       string `json:"address"`
	MapQuery      string `json:"mapQuery"`
	OfficeHours   string `json:"officeHours"`
	CopyrightYear int    `json:"copyrightYear"`
	// OpeningHours is the machine-readable version of OfficeHours, for search
	// engines. Empty means not given.
	OpeningHours []OpeningHours `json:"openingHours"`
}

// OpeningHours is one set of days with the same hours, e.g. Su–Fr 10:00–17:00.
type OpeningHours struct {
	Days   []string `json:"days"`   // two-letter: Mo Tu We Th Fr Sa Su
	Opens  string   `json:"opens"`  // HH:MM, 24-hour
	Closes string   `json:"closes"` // HH:MM, 24-hour
}

var (
	weekdays  = map[string]bool{"Mo": true, "Tu": true, "We": true, "Th": true, "Fr": true, "Sa": true, "Su": true}
	waJunkRe  = regexp.MustCompile(`[\s\-+().]`)
	waNepalRe = regexp.MustCompile(`^977(9[678]\d{8}|1\d{7}|[2-8]\d{7,8})$`)
	waIntlRe  = regexp.MustCompile(`^[1-9]\d{7,14}$`)
	clockRe   = regexp.MustCompile(`^([01]\d|2[0-3]):[0-5]\d$`)
)

type Social struct {
	Facebook  string `json:"facebook"`
	Messenger string `json:"messenger"`
	WhatsApp  string `json:"whatsapp"`
	Viber     string `json:"viber"`
	LinkedIn  string `json:"linkedin"`
	Instagram string `json:"instagram"`
	TikTok    string `json:"tiktok"`
	YouTube   string `json:"youtube"`
}

type Home struct {
	HeroEyebrow     string `json:"heroEyebrow"`
	HeroTitle       string `json:"heroTitle"`
	HeroHighlight   string `json:"heroHighlight"`
	HeroLead        string `json:"heroLead"`
	YearsExperience int    `json:"yearsExperience"`
	Agents          int    `json:"agents"`
	Stats           []Stat `json:"stats"`
}

type About struct {
	Headline    string   `json:"headline"`
	Subheading  string   `json:"subheading"`
	Description string   `json:"description"`
	Highlights  []string `json:"highlights"`
}

type Notifications struct {
	// Comma-separated addresses that receive an email for each new enquiry.
	EnquiryEmails string `json:"enquiryEmails"`
}

// PaymentOptions are the payment methods the site can show.
var PaymentOptions = []string{"Fonepay", "eSewa", "Khalti"}

// Defaults are the values the site launched with.
func Defaults() Settings {
	return Settings{
		Company: Company{
			Name:          "Kansas National and International Study Consulting Service",
			LegalName:     "Kansas National and International Study Consulting Service Pvt. Ltd.",
			ShortName:     "Kansas Study Consulting",
			Tagline:       "Guiding Nepali students to study abroad with honest advice and end-to-end visa support.",
			Email:         "info.kansasconsulting@gmail.com",
			Address:       "Lokanthali, Bhaktapur, Nepal",
			MapQuery:      "Lokanthali, Bhaktapur, Nepal",
			CopyrightYear: 2024,
			OpeningHours:  []OpeningHours{},
		},
		Payments:      []string{"Fonepay", "eSewa", "Khalti"},
		Notifications: Notifications{EnquiryEmails: "info.kansasconsulting@gmail.com"},
		WhatsApp: WhatsApp{
			Number:  "9779769327855",
			Message: "Hi, I'm interested in studying abroad. Can I get free counselling?",
		},
		Home: Home{
			HeroEyebrow:     "Study abroad consultancy · Bhaktapur",
			HeroTitle:       "Your future,",
			HeroHighlight:   "anywhere in the world",
			HeroLead:        "Honest counselling, the right university and complete visa support for students heading to the UK, USA, Australia, Canada and India.",
			YearsExperience: 25,
			Agents:          200,
			Stats: []Stat{
				{500, "+", "Students Counselled"},
				{150, "+", "Visas Granted"},
				{5, "", "Study Destinations"},
				{25, "+", "Partner Universities"},
			},
		},
		About: About{
			Headline:    "WE MAKE A DIFFERENCE",
			Subheading:  "Study abroad counselling in Lokanthali, Bhaktapur",
			Description: "We help Nepali students choose the right country, course and university, prepare their documents and funds, and get ready for the visa interview, with honest advice at every step.",
			Highlights: []string{
				"25+ Years of experience in visa and immigration services",
				"Free, honest counselling for every student",
				"Support from application to arrival",
			},
		},
	}
}

var (
	emailRe = regexp.MustCompile(`^[^\s@]+@[^\s@]+\.[^\s@]+$`)
	phoneRe = regexp.MustCompile(`^\+?[0-9][0-9\s-]{5,20}$`)
)

func ValidEmail(s string) bool { return len(s) <= 254 && emailRe.MatchString(s) }

// Normalise trims every text field.
func (s *Settings) Normalise() {
	for _, f := range []*string{
		&s.Company.Name, &s.Company.LegalName, &s.Company.ShortName, &s.Company.Tagline, &s.Company.Email,
		&s.Company.Phone, &s.Company.Address, &s.Company.MapQuery, &s.Company.OfficeHours,
		&s.Social.Facebook, &s.Social.Messenger, &s.Social.WhatsApp, &s.Social.Viber, &s.Social.LinkedIn, &s.Social.Instagram, &s.Social.TikTok, &s.Social.YouTube, &s.WhatsApp.Message,
		&s.Home.HeroEyebrow, &s.Home.HeroTitle, &s.Home.HeroHighlight, &s.Home.HeroLead,
		&s.About.Headline, &s.About.Subheading, &s.About.Description, &s.Notifications.EnquiryEmails,
	} {
		*f = strings.TrimSpace(*f)
	}
	s.Company.Email = strings.ToLower(s.Company.Email)
	s.WhatsApp.Number = waJunkRe.ReplaceAllString(s.WhatsApp.Number, "")
	if s.Home.Stats == nil {
		s.Home.Stats = []Stat{}
	}
	for i := range s.Home.Stats {
		s.Home.Stats[i].Label = strings.TrimSpace(s.Home.Stats[i].Label)
		s.Home.Stats[i].Suffix = strings.TrimSpace(s.Home.Stats[i].Suffix)
	}
	if s.Company.OpeningHours == nil {
		s.Company.OpeningHours = []OpeningHours{}
	}
	for i := range s.Company.OpeningHours {
		h := &s.Company.OpeningHours[i]
		h.Opens, h.Closes = strings.TrimSpace(h.Opens), strings.TrimSpace(h.Closes)
	}
	var hl []string
	for _, h := range s.About.Highlights {
		if h = strings.TrimSpace(h); h != "" {
			hl = append(hl, h)
		}
	}
	s.About.Highlights = hl
}

// Validate returns field errors keyed by a dotted path such as "company.email".
func (s *Settings) Validate() map[string]string {
	errs := map[string]string{}
	text := func(key, v string, min, max int) {
		if n := utf8.RuneCountInString(v); n < min || n > max {
			if min > 0 && n < min {
				errs[key] = "This field is required."
			} else {
				errs[key] = "This is too long."
			}
		}
	}
	text("company.name", s.Company.Name, 2, 150)
	text("company.legalName", s.Company.LegalName, 2, 200)
	text("company.shortName", s.Company.ShortName, 2, 60)
	text("company.tagline", s.Company.Tagline, 0, 300)
	text("company.address", s.Company.Address, 2, 200)
	text("company.mapQuery", s.Company.MapQuery, 0, 200)
	text("company.officeHours", s.Company.OfficeHours, 0, 120)
	if !ValidEmail(s.Company.Email) {
		errs["company.email"] = "Enter a valid email address."
	}
	if s.Company.Phone != "" && !phoneRe.MatchString(s.Company.Phone) {
		errs["company.phone"] = "Enter a phone number using digits, spaces or dashes."
	}
	if n := s.WhatsApp.Number; n != "" && !ValidWhatsApp(n) {
		errs["whatsapp.number"] = "Enter the full number with country code, e.g. 977 98XXXXXXXX."
	}
	text("whatsapp.message", s.WhatsApp.Message, 0, 300)
	if len(s.Home.Stats) > 6 {
		errs["home.stats"] = "Use at most 6 numbers."
	}
	for i, st := range s.Home.Stats {
		key := fmt.Sprintf("home.stats.%d", i)
		switch {
		case st.Label == "" || utf8.RuneCountInString(st.Label) > 40:
			errs[key] = "Give each number a label of up to 40 characters."
		case st.Value < 0 || st.Value > 10000000:
			errs[key] = "Enter a number between 0 and 10,000,000."
		case utf8.RuneCountInString(st.Suffix) > 3:
			errs[key] = "Keep the suffix short, e.g. + or %."
		}
	}
	if len(s.Company.OpeningHours) > 7 {
		errs["company.openingHours"] = "Use at most 7 rows."
	}
	for i, h := range s.Company.OpeningHours {
		key := fmt.Sprintf("company.openingHours.%d", i)
		seen := map[string]bool{}
		ok := len(h.Days) > 0
		for _, d := range h.Days {
			ok = ok && weekdays[d] && !seen[d]
			seen[d] = true
		}
		if !ok {
			errs[key] = "Choose at least one day."
		} else if !clockRe.MatchString(h.Opens) || !clockRe.MatchString(h.Closes) || h.Closes <= h.Opens {
			errs[key] = "Enter opening and closing times such as 10:00 and 17:00."
		}
	}
	if y := s.Company.CopyrightYear; y < 1990 || y > 2100 {
		errs["company.copyrightYear"] = "Enter a year such as 2024."
	}

	for key, v := range map[string]string{
		"social.facebook": s.Social.Facebook, "social.messenger": s.Social.Messenger, "social.whatsapp": s.Social.WhatsApp,
		"social.viber": s.Social.Viber, "social.linkedin": s.Social.LinkedIn, "social.instagram": s.Social.Instagram,
		"social.tiktok": s.Social.TikTok, "social.youtube": s.Social.YouTube,
	} {
		if v == "" {
			continue
		}
		if !validLink(v) {
			errs[key] = "Enter a full link starting with https://"
		}
	}

	seen := map[string]bool{}
	for _, p := range s.Payments {
		if !contains(PaymentOptions, p) || seen[p] {
			errs["payments"] = "Unknown payment method."
		}
		seen[p] = true
	}

	text("home.heroEyebrow", s.Home.HeroEyebrow, 0, 80)
	text("home.heroTitle", s.Home.HeroTitle, 2, 80)
	text("home.heroHighlight", s.Home.HeroHighlight, 0, 80)
	text("home.heroLead", s.Home.HeroLead, 0, 400)
	if s.Home.YearsExperience < 0 || s.Home.YearsExperience > 200 {
		errs["home.yearsExperience"] = "Enter a number between 0 and 200."
	}
	if s.Home.Agents < 0 || s.Home.Agents > 100000 {
		errs["home.agents"] = "Enter a number between 0 and 100000."
	}

	text("about.headline", s.About.Headline, 2, 120)
	text("about.subheading", s.About.Subheading, 0, 200)
	text("about.description", s.About.Description, 0, 2000)
	if len(s.About.Highlights) > 8 {
		errs["about.highlights"] = "Use at most 8 highlights."
	}
	for _, h := range s.About.Highlights {
		if utf8.RuneCountInString(h) > 150 {
			errs["about.highlights"] = "Each highlight must be under 150 characters."
		}
	}

	if r := s.Notifications.EnquiryEmails; r != "" {
		list := SplitEmails(r)
		if len(list) > 10 {
			errs["notifications.enquiryEmails"] = "Use at most 10 addresses."
		}
		for _, e := range list {
			if !ValidEmail(e) {
				errs["notifications.enquiryEmails"] = "\"" + e + "\" is not a valid email address."
				break
			}
		}
	}
	return errs
}

// SplitEmails splits a comma/semicolon/space separated list of addresses.
func SplitEmails(s string) []string {
	var out []string
	for _, p := range strings.FieldsFunc(s, func(r rune) bool { return r == ',' || r == ';' || r == ' ' || r == '\n' }) {
		if p = strings.ToLower(strings.TrimSpace(p)); p != "" {
			out = append(out, p)
		}
	}
	return out
}

func validLink(v string) bool {
	if len(v) > 500 {
		return false
	}
	u, err := url.Parse(v)
	return err == nil && (u.Scheme == "https" || u.Scheme == "http" || u.Scheme == "viber") && (u.Host != "" || u.Scheme == "viber")
}

func contains(list []string, v string) bool {
	for _, x := range list {
		if x == v {
			return true
		}
	}
	return false
}

// Countries students can be shown under, keyed by the flag code the site uses.
var Countries = map[string]string{
	"gb": "United Kingdom", "us": "USA", "au": "Australia", "in": "India", "ca": "Canada",
}

// ValidWhatsApp checks a digits-only international number. Nepali numbers
// must be complete: 977 + a 10-digit mobile (98/97/96…) or a landline.
func ValidWhatsApp(n string) bool {
	if strings.HasPrefix(n, "977") {
		return waNepalRe.MatchString(n)
	}
	return waIntlRe.MatchString(n)
}
