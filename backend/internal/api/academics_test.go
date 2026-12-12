package api

import (
	"testing"
	"time"

	"github.com/rraj78502/Kansas/backend/internal/store"
)

func TestValidateAcademics(t *testing.T) {
	now := time.Date(2026, 12, 11, 0, 0, 0, 0, time.UTC)
	f := func(v float64) *float64 { return &v }
	i := func(v int) *int { return &v }
	cases := []struct {
		name string
		in   store.Academics
		want []string
	}{
		{"empty is fine", store.Academics{SEE: &store.Qualification{}}, nil},
		{"bad board", store.Academics{SEE: &store.Qualification{Status: "completed", Board: "tu"}}, []string{"see.board"}},
		{"BS year", store.Academics{Plus2: &store.Qualification{Status: "completed", EndYear: i(2080)}}, []string{"plus2.endYear"}},
		{"years reversed", store.Academics{Bachelor: &store.Qualification{Status: "completed", StartYear: i(2022), EndYear: i(2020)}}, []string{"bachelor.endYear"}},
		{"completed in future", store.Academics{Bachelor: &store.Qualification{Status: "completed", EndYear: i(2028)}}, []string{"bachelor.endYear"}},
		{"studying in future", store.Academics{Bachelor: &store.Qualification{Status: "studying", EndYear: i(2028)}}, nil},
		{"percent", store.Academics{Master: &store.Qualification{Status: "completed", Percent: f(101), Years: i(9)}}, []string{"master.percent", "master.years"}},
		{"ielts step", store.Academics{EnglishTests: []store.EnglishTest{{Test: "ielts", Status: "taken", Overall: f(6.5), Writing: f(5.75)}}}, []string{"englishTests.0.writing"}},
		{"toefl section", store.Academics{EnglishTests: []store.EnglishTest{{Test: "toefl", Status: "taken", Overall: f(95), Reading: f(31)}}}, []string{"englishTests.0.reading"}},
		{"taken in future", store.Academics{EnglishTests: []store.EnglishTest{{Test: "pte", Status: "taken", Date: "2027-01-01", Overall: f(60)}}}, []string{"englishTests.0.date"}},
		{"other needs name", store.Academics{EnglishTests: []store.EnglishTest{{Test: "other", Status: "booked"}}}, []string{"englishTests.0.name"}},
		{"unknown test", store.Academics{EnglishTests: []store.EnglishTest{{Test: "cambridge", Status: "taken"}}}, []string{"englishTests.0.test"}},
	}
	for _, c := range cases {
		got := validateAcademics(&c.in, now)
		if len(got) != len(c.want) {
			t.Errorf("%s: got %v, want keys %v", c.name, got, c.want)
			continue
		}
		for _, k := range c.want {
			if got[k] == "" {
				t.Errorf("%s: missing %s in %v", c.name, k, got)
			}
		}
	}
	a := store.Academics{SEE: &store.Qualification{}}
	validateAcademics(&a, now)
	if a.SEE != nil {
		t.Error("an empty level should be dropped")
	}
}
