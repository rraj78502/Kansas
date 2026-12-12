package ielts

import (
	"testing"
)

func sampleReading() Section {
	return Section{
		Title:      "Bees",
		Paragraphs: []Paragraph{{Label: "A", Text: "Bees visit around 5,000 flowers a day."}, {Label: "B", Text: "Honey keeps for years."}},
		Groups: []Group{
			{Type: GroupGap, From: 1, To: 2, Instructions: "ONE WORD", Template: "Bees visit [[1]] flowers.\n| Item | Note |\n| honey | lasts [[2]] |"},
			{Type: GroupTFNG, From: 3, To: 3, Items: []Item{{N: 3, Text: "Bees sleep."}}},
			{Type: GroupMulti, From: 4, To: 5, Prompt: "Which TWO?", Options: []Option{{"A", "a"}, {"B", "b"}, {"C", "c"}}},
			{Type: GroupMatch, From: 6, To: 6, Items: []Item{{N: 6, Text: "Paragraph A"}}, Options: []Option{{"i", "Flowers"}, {"ii", "Honey"}}},
		},
		Answers: map[string][]string{"1": {"5000", "five thousand"}, "2": {"years"}, "3": {"NOT GIVEN"}, "4": {"A"}, "5": {"C"}, "6": {"i"}},
		Guide:   map[string]GuideRef{"1": {Para: 0, Quote: "around 5,000 flowers"}},
	}
}

func TestValidate(t *testing.T) {
	s := sampleReading()
	if errs := s.Validate("reading", 1); len(errs) != 0 {
		t.Fatalf("valid section: %v", errs)
	}
	bad := sampleReading()
	bad.Groups[0].Template = "no blanks"
	bad.Answers["3"] = []string{"YES"}
	bad.Guide["2"] = GuideRef{Para: 1, Quote: "not in text"}
	bad.Answers["9"] = []string{"x"}
	errs := bad.Validate("reading", 1)
	for _, k := range []string{"groups.0.template", "answers.3", "guide.2", "answers"} {
		if errs[k] == "" {
			t.Errorf("missing %s in %v", k, errs)
		}
	}
	if errs := (&Section{}).Validate("writing", 1); errs["writing"] == "" {
		t.Errorf("writing without task: %v", errs)
	}
	if errs := (&Section{Speaking: &SpeakingPart{}}).Validate("speaking", 2); errs["speaking.cue"] == "" {
		t.Errorf("part 2 without cue: %v", errs)
	}
	if errs := (&Section{}).Validate("reading", 4); errs["part"] == "" {
		t.Errorf("reading part 4: %v", errs)
	}
}

func TestMark(t *testing.T) {
	s := sampleReading()
	rs := Mark(&s, map[string]string{"1": " 5,000 ", "2": "Years.", "3": "false", "4": "C", "5": "C", "6": "I"})
	want := map[int]string{1: "correct", 2: "correct", 3: "wrong", 4: "correct", 5: "wrong", 6: "correct"}
	for _, r := range rs {
		if r.Status != want[r.N] {
			t.Errorf("q%d: got %s want %s (%q)", r.N, r.Status, want[r.N], r.Answer)
		}
	}
	c, w, b := Count(Mark(&s, map[string]string{"1": "café"}))
	if c != 0 || w != 1 || b != 5 {
		t.Errorf("count: %d %d %d", c, w, b)
	}
	if Normalize("Café ") != "cafe" || Normalize("1,000") != "1000" || Normalize("St. Paul's") != "st. paul's" {
		t.Errorf("normalize: %q %q %q", Normalize("Café "), Normalize("1,000"), Normalize("St. Paul's"))
	}
}

func TestBands(t *testing.T) {
	cases := []struct {
		skill, kind string
		raw         int
		want        float64
	}{{"listening", "academic", 40, 9}, {"listening", "academic", 30, 7}, {"listening", "academic", 29, 6.5}, {"reading", "academic", 23, 6},
		{"reading", "general", 34, 7}, {"reading", "general", 33, 6.5}, {"reading", "academic", 0, 0}}
	for _, c := range cases {
		if got := Band(c.skill, c.kind, c.raw); got != c.want {
			t.Errorf("%s %s %d: %v want %v", c.skill, c.kind, c.raw, got, c.want)
		}
	}
	for in, want := range map[float64]float64{6.125: 6, 6.25: 6.5, 6.625: 6.5, 6.75: 7, 7: 7} {
		if got := RoundBand(in); got != want {
			t.Errorf("round %v: %v want %v", in, got, want)
		}
	}
	if got := WritingBand(6, 7); got != 6.5 { // 6.67 → 6.5
		t.Errorf("writing band %v", got)
	}
	if got := Overall(6.5, 6.5, 5, 7); got != 6.5 { // 6.25 → 6.5
		t.Errorf("overall %v", got)
	}
}
