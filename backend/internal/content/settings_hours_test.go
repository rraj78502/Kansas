package content

import "testing"

func TestOpeningHoursValidation(t *testing.T) {
	s := Defaults()
	s.Company.OpeningHours = []OpeningHours{{Days: []string{"Su", "Mo", "Tu", "We", "Th", "Fr"}, Opens: "10:00", Closes: "17:00"}}
	if errs := s.Validate(); len(errs) > 0 {
		t.Fatalf("valid hours rejected: %v", errs)
	}
	for _, bad := range []OpeningHours{
		{Days: nil, Opens: "10:00", Closes: "17:00"},
		{Days: []string{"Mon"}, Opens: "10:00", Closes: "17:00"},
		{Days: []string{"Sa", "Sa"}, Opens: "10:00", Closes: "17:00"},
		{Days: []string{"Sa"}, Opens: "10am", Closes: "17:00"},
		{Days: []string{"Sa"}, Opens: "17:00", Closes: "10:00"},
		{Days: []string{"Sa"}, Opens: "10:00", Closes: "24:00"},
	} {
		s.Company.OpeningHours = []OpeningHours{bad}
		if errs := s.Validate(); errs["company.openingHours.0"] == "" {
			t.Errorf("%+v accepted", bad)
		}
	}
}
