package store

import "testing"

func TestNextDue(t *testing.T) {
	for _, c := range [][3]string{
		{"2027-01-31", "monthly", "2027-02-28"},
		{"2028-01-31", "monthly", "2028-02-29"},
		{"2027-03-15", "monthly", "2027-04-15"},
		{"2027-12-31", "daily", "2028-01-01"},
		{"2027-02-25", "weekly", "2027-03-04"},
	} {
		if got, _ := nextDue(c[0], c[1]); got != c[2] {
			t.Errorf("nextDue(%s, %s) = %s, want %s", c[0], c[1], got, c[2])
		}
	}
}
