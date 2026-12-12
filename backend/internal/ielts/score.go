package ielts

import (
	"math"
	"strconv"
	"strings"
	"unicode"

	"golang.org/x/text/runes"
	"golang.org/x/text/transform"
	"golang.org/x/text/unicode/norm"
)

// Normalize makes answers comparable the way an examiner would: case,
// accents, extra spaces and surrounding punctuation don't matter.
func Normalize(s string) string {
	t := transform.Chain(norm.NFD, runes.Remove(runes.In(unicode.Mn)), norm.NFC)
	out, _, err := transform.String(t, s)
	if err != nil {
		out = s
	}
	out = strings.ToLower(strings.Join(strings.Fields(out), " "))
	out = strings.Trim(out, ".,;:!?\"'()")
	out = strings.ReplaceAll(out, "’", "'")
	// "1,000" and "1000" are the same number.
	if strings.ContainsAny(out, ",") && strings.Trim(strings.ReplaceAll(out, ",", ""), "0123456789") == "" {
		out = strings.ReplaceAll(out, ",", "")
	}
	return out
}

// Result is how one question was answered.
type Result struct {
	N       int      `json:"n"`
	Answer  string   `json:"answer"`
	Correct []string `json:"correct"`
	Status  string   `json:"status"` // correct | wrong | blank
}

// Mark checks a student's answers (question number → answer) for a section.
// In "multi" groups each correct letter chosen anywhere in the group scores
// one question, as in the real test.
func Mark(s *Section, answers map[string]string) []Result {
	var out []Result
	for _, g := range s.Groups {
		if g.Type == GroupMulti {
			out = append(out, markMulti(s, g, answers)...)
			continue
		}
		for n := g.From; n <= g.To; n++ {
			key := strconv.Itoa(n)
			r := Result{N: n, Answer: strings.TrimSpace(answers[key]), Correct: s.Answers[key], Status: "wrong"}
			if r.Answer == "" {
				r.Status = "blank"
			} else {
				for _, c := range r.Correct {
					if Normalize(c) == Normalize(r.Answer) {
						r.Status = "correct"
					}
				}
			}
			out = append(out, r)
		}
	}
	return out
}

func markMulti(s *Section, g Group, answers map[string]string) []Result {
	correct := map[string]bool{}
	var all []string
	for n := g.From; n <= g.To; n++ {
		for _, a := range s.Answers[strconv.Itoa(n)] {
			if !correct[strings.ToUpper(a)] {
				all = append(all, strings.ToUpper(a))
			}
			correct[strings.ToUpper(a)] = true
		}
	}
	used := map[string]bool{}
	var out []Result
	for n := g.From; n <= g.To; n++ {
		a := strings.ToUpper(strings.TrimSpace(answers[strconv.Itoa(n)]))
		r := Result{N: n, Answer: a, Correct: all, Status: "wrong"}
		switch {
		case a == "":
			r.Status = "blank"
		case correct[a] && !used[a]:
			r.Status = "correct"
			used[a] = true
		}
		out = append(out, r)
	}
	return out
}

// Count tallies results.
func Count(rs []Result) (correct, wrong, blank int) {
	for _, r := range rs {
		switch r.Status {
		case "correct":
			correct++
		case "wrong":
			wrong++
		default:
			blank++
		}
	}
	return
}

// Raw-score to band tables. These follow the conversions IELTS has published
// for practice material; real tests vary a little from version to version.
var (
	listeningBands = []struct {
		min  int
		band float64
	}{
		{39, 9}, {37, 8.5}, {35, 8}, {32, 7.5}, {30, 7}, {26, 6.5}, {23, 6}, {18, 5.5}, {16, 5}, {13, 4.5}, {10, 4}, {8, 3.5}, {6, 3}, {4, 2.5}, {2, 2}, {1, 1}, {0, 0},
	}
	academicReadingBands = []struct {
		min  int
		band float64
	}{
		{39, 9}, {37, 8.5}, {35, 8}, {33, 7.5}, {30, 7}, {27, 6.5}, {23, 6}, {19, 5.5}, {15, 5}, {13, 4.5}, {10, 4}, {8, 3.5}, {6, 3}, {4, 2.5}, {2, 2}, {1, 1}, {0, 0},
	}
	generalReadingBands = []struct {
		min  int
		band float64
	}{
		{40, 9}, {39, 8.5}, {37, 8}, {36, 7.5}, {34, 7}, {32, 6.5}, {30, 6}, {27, 5.5}, {23, 5}, {19, 4.5}, {15, 4}, {12, 3.5}, {9, 3}, {6, 2.5}, {3, 2}, {1, 1}, {0, 0},
	}
)

// Band converts a raw score out of 40 to a band. kind is "academic" or "general".
func Band(skill, kind string, raw int) float64 {
	table := listeningBands
	if skill == "reading" {
		table = academicReadingBands
		if kind == "general" {
			table = generalReadingBands
		}
	}
	for _, row := range table {
		if raw >= row.min {
			return row.band
		}
	}
	return 0
}

// RoundBand rounds an average to a band the IELTS way: x.25 goes up to x.5
// and x.75 up to the next whole band.
func RoundBand(v float64) float64 {
	whole := math.Floor(v)
	switch frac := v - whole; {
	case frac < 0.25-1e-9:
		return whole
	case frac < 0.75-1e-9:
		return whole + 0.5
	default:
		return whole + 1
	}
}

// WritingBand combines the two tasks; Task 2 counts twice as much as Task 1.
func WritingBand(task1, task2 float64) float64 {
	return RoundBand((task1 + 2*task2) / 3)
}

// Overall is the mean of the four skill bands.
func Overall(l, r, w, s float64) float64 {
	return RoundBand((l + r + w + s) / 4)
}

// ClampBand keeps a band between 0 and 9 in steps of 0.5.
func ClampBand(v float64) float64 {
	v = math.Round(v*2) / 2
	return math.Max(0, math.Min(9, v))
}
